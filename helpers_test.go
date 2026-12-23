package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const testKey = "skc_test_key_never_shown"

// fakeAPI is the SkipCap API with tasks whose fate the test sets.
type fakeAPI struct {
	t   *testing.T
	srv *httptest.Server

	mu      sync.Mutex
	submits []map[string]json.RawMessage
	results int
	reports []string
	// submitReply, when set, answers POST /api/submit instead of creating a task.
	submitReply func(w http.ResponseWriter)
	// state of each task: "processing", or a JSON body of /api/result.
	state map[string]string
	// nextState is the state of new tasks.
	nextState string
	// resultReply, when set, answers GET /api/result.
	resultReply func(w http.ResponseWriter, taskID string)
	reportReply func(w http.ResponseWriter)
	// balanceReply, when set, answers GET /api/balance; without it the route is unknown (404).
	balanceReply func(w http.ResponseWriter)
	balances     int
	// submitCalls counts every POST /api/submit, refused ones too.
	submitCalls int
	// byKey: the task of each Idempotency-Key, as the API keeps it.
	byKey map[string]string
	// dropAnswers: submits whose task is created but whose answer is lost.
	dropAnswers int
	// submitDelay holds the answer of a submit after its task is created.
	submitDelay time.Duration
}

func newFakeAPI(t *testing.T) *fakeAPI {
	f := &fakeAPI{t: t, state: map[string]string{}, nextState: "processing", byKey: map[string]string{}}
	f.srv = httptest.NewServer(http.HandlerFunc(f.handle))
	t.Cleanup(f.srv.Close)
	return f
}

func completedBody(taskID, answer string, charged bool) string {
	return fmt.Sprintf(`{"task_id":%q,"status":"completed","answer":%q,"metadata":{"solve_time_ms":1200},"billing":{"charged":%t}}`, taskID, answer, charged)
}

func failedBody(taskID, code string, charged bool) string {
	return fmt.Sprintf(`{"task_id":%q,"status":"failed","error":{"code":"solver_error","message":%q},"billing":{"charged":%t}}`, taskID, code, charged)
}

func apiErrorReply(status int, code string, retryAfter int) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		if retryAfter > 0 {
			w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
		}
		w.Header().Set("X-Request-ID", "req-123")
		w.WriteHeader(status)
		fmt.Fprintf(w, `{"error":{"code":%q,"message":"x"}}`, code)
	}
}

func (f *fakeAPI) handle(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer "+testKey {
		apiErrorReply(401, "invalid_api_key", 0)(w)
		return
	}
	if !strings.HasPrefix(r.Header.Get("User-Agent"), "skipcap-mcp/") {
		f.t.Errorf("User-Agent %q", r.Header.Get("User-Agent"))
	}
	switch r.URL.Path {
	case "/api/submit":
		f.submit(w, r)
	case "/api/result":
		f.result(w, r)
	case "/api/report":
		body, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.reports = append(f.reports, string(body))
		reply := f.reportReply
		f.mu.Unlock()
		if reply != nil {
			reply(w)
			return
		}
		w.Write([]byte(`{"status":"ok"}`))
	case "/api/balance":
		f.mu.Lock()
		f.balances++
		reply := f.balanceReply
		f.mu.Unlock()
		if reply == nil {
			w.WriteHeader(404)
			return
		}
		reply(w)
	default:
		w.WriteHeader(404)
	}
}

func (f *fakeAPI) submit(w http.ResponseWriter, r *http.Request) {
	var body map[string]json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		f.t.Errorf("submit body: %v", err)
	}
	f.mu.Lock()
	f.submitCalls++
	reply := f.submitReply
	if reply != nil {
		f.mu.Unlock()
		reply(w)
		return
	}
	key := r.Header.Get("Idempotency-Key")
	taskID, seen := f.byKey[key]
	if !seen || key == "" {
		f.submits = append(f.submits, body)
		taskID = fmt.Sprintf("task-%d", len(f.submits))
		state := f.nextState
		if state != "processing" {
			state = strings.ReplaceAll(state, "TASK", taskID)
		}
		f.state[taskID] = state
		f.byKey[key] = taskID
	}
	drop := f.dropAnswers > 0
	if drop {
		f.dropAnswers--
	}
	delay := f.submitDelay
	f.mu.Unlock()
	time.Sleep(delay)
	if drop {
		// The task exists, but the connection breaks before the answer.
		conn, _, _ := w.(http.Hijacker).Hijack()
		conn.Close()
		return
	}
	w.WriteHeader(http.StatusAccepted)
	fmt.Fprintf(w, `{"task_id":%q,"status":"processing"}`, taskID)
}

func (f *fakeAPI) result(w http.ResponseWriter, r *http.Request) {
	taskID := r.URL.Query().Get("task_id")
	wait, _ := strconv.Atoi(r.URL.Query().Get("wait"))
	f.mu.Lock()
	f.results++
	reply := f.resultReply
	state, ok := f.state[taskID]
	f.mu.Unlock()
	if reply != nil {
		reply(w, taskID)
		return
	}
	if !ok {
		apiErrorReply(404, "task_not_found", 0)(w)
		return
	}
	if state == "processing" {
		// The API holds a waiting request; a short hold keeps tests fast.
		time.Sleep(min(time.Duration(wait)*time.Second, 200*time.Millisecond))
		fmt.Fprintf(w, `{"task_id":%q,"status":"processing"}`, taskID)
		return
	}
	w.Write([]byte(state))
}

func (f *fakeAPI) setState(taskID, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.state[taskID] = body
}

func (f *fakeAPI) submitCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.submits)
}

func (f *fakeAPI) lastSubmit() map[string]json.RawMessage {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.submits[len(f.submits)-1]
}

type testClient struct {
	t       *testing.T
	session *mcp.ClientSession
}

func testConfig(api *fakeAPI) config {
	cfg := config{apiKey: testKey, maxTasks: 100, window: 1500 * time.Millisecond, baseURL: "http://127.0.0.1:1"}
	if api != nil {
		cfg.baseURL = api.srv.URL
	}
	return cfg
}

func connect(t *testing.T, cfg config, opts *mcp.ClientOptions) *testClient {
	t.Helper()
	srv, err := newServer(cfg, newAPIClient("skipcap-mcp/test"))
	if err != nil {
		t.Fatal(err)
	}
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	ctx := context.Background()
	if _, err := srv.Connect(ctx, serverTransport, nil); err != nil {
		t.Fatal(err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, opts)
	cs, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return &testClient{t: t, session: cs}
}

type callResult struct {
	text       string
	isError    bool
	structured map[string]json.RawMessage
}

func (c *testClient) call(name, arguments string) callResult {
	c.t.Helper()
	return c.callWith(callParams(name, arguments))
}

func callParams(name, arguments string) *mcp.CallToolParams {
	return &mcp.CallToolParams{Name: name, Arguments: json.RawMessage(arguments)}
}

func (c *testClient) callWith(params *mcp.CallToolParams) callResult {
	c.t.Helper()
	res, err := c.session.CallTool(context.Background(), params)
	if err != nil {
		c.t.Fatalf("%s: %v", params.Name, err)
	}
	var out callResult
	out.isError = res.IsError
	for _, content := range res.Content {
		if text, ok := content.(*mcp.TextContent); ok {
			out.text += text.Text
		}
	}
	if res.StructuredContent != nil {
		data, _ := json.Marshal(res.StructuredContent)
		_ = json.Unmarshal(data, &out.structured)
	}
	if strings.Contains(out.text, testKey) {
		c.t.Errorf("%s: the API key is in the answer", params.Name)
	}
	return out
}

func (r callResult) errorCode() string {
	var e struct {
		Code   string `json:"code"`
		Action string `json:"action"`
	}
	_ = json.Unmarshal(r.structured["error"], &e)
	return e.Code
}

func (r callResult) errorAction() string {
	var e struct {
		Action string `json:"action"`
	}
	_ = json.Unmarshal(r.structured["error"], &e)
	return e.Action
}

// structuredJSON is the structured part as JSON, escapes kept as sent.
func (r callResult) structuredJSON() string {
	data, _ := json.Marshal(r.structured)
	return string(data)
}

func (r callResult) field(name string) string {
	var value string
	_ = json.Unmarshal(r.structured[name], &value)
	return value
}

func mustContain(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(text, part) {
			t.Errorf("text has no %q:\n%s", part, text)
		}
	}
}

// joinTriple is join as the tests of earlier rounds read it.
func joinTriple(s *session, ctx context.Context, fp string, newTaskOK bool) (taskID, key string, problem *toolError) {
	v := s.join(ctx, fp, newTaskOK)
	return v.taskID, v.key, v.problem
}
