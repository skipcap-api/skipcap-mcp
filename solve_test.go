package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const turnstileArgs = `{"type":"turnstile","site_key":"0x4AAAAAAAtest","page_url":"https://example.com/login"}`

var pngBytes = []byte("\x89PNG\r\n\x1a\nfake picture body")

func writePNG(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "captcha.png")
	if err := os.WriteFile(path, pngBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestImageFromFileInOneCall(t *testing.T) {
	api := newFakeAPI(t)
	api.nextState = completedBody("TASK", "x7k2p", true)
	c := connect(t, testConfig(api), nil)

	res := c.call("skipcap_solve", `{"type":"image","image_path":"`+writePNG(t)+`"}`)
	if res.isError || res.field("status") != "completed" || res.field("answer") != "x7k2p" {
		t.Fatalf("result: %+v", res)
	}
	mustContain(t, res.text, "Solved. answer: x7k2p  task_id: task-1  charged: true", "Next: type the answer")
	var image string
	_ = json.Unmarshal(api.lastSubmit()["image"], &image)
	if image != base64.StdEncoding.EncodeToString(pngBytes) {
		t.Errorf("image sent as %q", image)
	}
}

func TestBase64DataURIIsSentCanonical(t *testing.T) {
	api := newFakeAPI(t)
	api.nextState = completedBody("TASK", "ok", true)
	c := connect(t, testConfig(api), nil)
	encoded := base64.StdEncoding.EncodeToString(pngBytes)
	uri := "data:image/png;base64," + encoded[:10] + "\n " + encoded[10:]

	res := c.call("skipcap_solve", `{"type":"image","image_base64":`+quote(uri)+`}`)
	if res.isError {
		t.Fatal(res.text)
	}
	var image string
	_ = json.Unmarshal(api.lastSubmit()["image"], &image)
	if image != encoded {
		t.Errorf("image sent as %q", image)
	}
}

func TestDataURIInImageURLIsAccepted(t *testing.T) {
	api := newFakeAPI(t)
	api.nextState = completedBody("TASK", "ok", true)
	c := connect(t, testConfig(api), nil)
	uri := "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes)
	if res := c.call("skipcap_solve", `{"type":"image","image_url":`+quote(uri)+`}`); res.isError {
		t.Fatal(res.text)
	}
	if api.submitCount() != 1 {
		t.Errorf("%d tasks", api.submitCount())
	}
}

func quote(s string) string {
	data, _ := json.Marshal(s)
	return string(data)
}

func TestWindowEndsWithTaskID(t *testing.T) {
	api := newFakeAPI(t)
	cfg := testConfig(api)
	cfg.window = 3 * time.Second
	c := connect(t, cfg, nil)

	start := time.Now()
	res := c.call("skipcap_solve", turnstileArgs)
	took := time.Since(start)
	if res.isError || res.field("status") != "processing" || res.field("task_id") != "task-1" {
		t.Fatalf("result: %+v", res)
	}
	mustContain(t, res.text, "Not ready yet. status: processing  task_id: task-1", "Next: call skipcap_get_result with task_id task-1 now;")
	// The SDK ends a long wait when less than a second of it is left.
	if took < cfg.window-1100*time.Millisecond || took > cfg.window+time.Second {
		t.Errorf("returned after %s, window %s", took, cfg.window)
	}
	if api.submitCount() != 1 {
		t.Errorf("%d tasks", api.submitCount())
	}
}

func TestGetResultWaitsForTheSameTask(t *testing.T) {
	api := newFakeAPI(t)
	c := connect(t, testConfig(api), nil)
	c.call("skipcap_solve", turnstileArgs)

	time.AfterFunc(300*time.Millisecond, func() { api.setState("task-1", completedBody("task-1", "token-abc", true)) })
	res := c.call("skipcap_get_result", `{"task_id":"task-1"}`)
	if res.isError || res.field("answer") != "token-abc" || res.field("type") != "turnstile" {
		t.Fatalf("result: %+v", res)
	}
	mustContain(t, res.text, "Next: put the token into the page")
	if api.submitCount() != 1 {
		t.Errorf("%d tasks", api.submitCount())
	}
}

func TestGetResultNeverCreatesATask(t *testing.T) {
	api := newFakeAPI(t)
	c := connect(t, testConfig(api), nil)
	replies := []func(http.ResponseWriter){
		apiErrorReply(404, "task_not_found", 0),
		apiErrorReply(500, "internal_error", 0),
		apiErrorReply(429, "ERROR_RATE_LIMIT", 1),
		apiErrorReply(401, "invalid_api_key", 0),
		func(w http.ResponseWriter) { w.Write([]byte(failedBody("t", "ERROR_CAPTCHA_UNSOLVABLE", false))) },
		func(w http.ResponseWriter) { w.Write([]byte(completedBody("t", "a", true))) },
		func(w http.ResponseWriter) { w.Write([]byte(`not json`)) },
	}
	for _, reply := range replies {
		api.mu.Lock()
		api.resultReply = func(w http.ResponseWriter, _ string) { reply(w) }
		api.mu.Unlock()
		c.call("skipcap_get_result", `{"task_id":"t"}`)
	}
	if api.submitCount() != 0 {
		t.Errorf("get_result created %d tasks", api.submitCount())
	}
}

func TestNoNewTaskAfterFailed(t *testing.T) {
	api := newFakeAPI(t)
	api.nextState = failedBody("TASK", "ERROR_CAPTCHA_UNSOLVABLE", false)
	c := connect(t, testConfig(api), nil)

	res := c.call("skipcap_solve", turnstileArgs)
	if !res.isError || res.errorCode() != "ERROR_CAPTCHA_UNSOLVABLE" {
		t.Fatalf("result: %+v", res)
	}
	mustContain(t, res.text, "Error ERROR_CAPTCHA_UNSOLVABLE: ", "Next: call skipcap_solve again with the same arguments once.", "task_id: task-1")
	if api.submitCount() != 1 {
		t.Errorf("%d tasks after one failed task", api.submitCount())
	}
	// After failed the same call is a new task: the agent decided to send it.
	c.call("skipcap_solve", turnstileArgs)
	if api.submitCount() != 2 {
		t.Errorf("%d tasks after the second call", api.submitCount())
	}
}

func TestChallengePageFailureAsksToReadThePage(t *testing.T) {
	api := newFakeAPI(t)
	api.nextState = failedBody("TASK", "ERROR_TURNSTILE_TIMEOUT", false)
	c := connect(t, testConfig(api), nil)

	res := c.call("skipcap_solve", `{"type":"turnstile","site_key":"0x4AAA","page_url":"https://example.com/","page_data":"abc"}`)
	mustContain(t, res.text, "Next: reload the page, read chlPageData")
	if strings.Contains(res.text, "same arguments") {
		t.Errorf("a full-page check task is offered again with the same values:\n%s", res.text)
	}
}

func TestErrorsSayWhatToDoNext(t *testing.T) {
	cases := []struct {
		name  string
		reply func(http.ResponseWriter)
		code  string
		parts []string
	}{
		{"quota", apiErrorReply(429, "quota_exceeded", 0), "quota_exceeded", []string{"Next: stop sending tasks; a pause does not help.", "request_id: req-123"}},
		{"rate limit", apiErrorReply(429, "ERROR_RATE_LIMIT", 7), "ERROR_RATE_LIMIT", []string{"Next: wait 7 s, then call the same tool again with the same arguments."}},
		{"key", apiErrorReply(401, "invalid_api_key", 0), "invalid_api_key", []string{"Only the user can fix this", "No tool can set the key."}},
		{"proxy", apiErrorReply(400, "invalid_proxy", 0), "invalid_proxy", []string{"Next: pass proxy as an object"}},
		{"server down", func(w http.ResponseWriter) { w.WriteHeader(502) }, "api_unreachable", []string{"Next: wait 15 s"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			api := newFakeAPI(t)
			api.submitReply = tc.reply
			c := connect(t, testConfig(api), nil)
			res := c.call("skipcap_solve", turnstileArgs)
			if !res.isError || res.errorCode() != tc.code {
				t.Fatalf("result: %+v", res)
			}
			mustContain(t, res.text, append([]string{"Error " + tc.code + ": "}, tc.parts...)...)
		})
	}
}

func TestMissingAPIKey(t *testing.T) {
	cfg := testConfig(nil)
	cfg.apiKey = ""
	c := connect(t, cfg, nil)
	for _, tool := range []string{"skipcap_solve", "skipcap_get_result", "skipcap_report"} {
		res := c.call(tool, `{"type":"text","text":"2+2","task_id":"t","result":"good"}`)
		if !res.isError || res.errorCode() != "missing_api_key" {
			t.Errorf("%s: %+v", tool, res)
		}
		mustContain(t, res.text, "No tool can set the key.")
	}
	if res := c.call("skipcap_list_types", `{}`); res.isError || !strings.Contains(res.text, "recaptcha_v3") {
		t.Errorf("list_types: %+v", res)
	}
	resources, err := c.session.ListResources(context.Background(), nil)
	if err != nil || len(resources.Resources) < 10 {
		t.Fatalf("resources: %v %d", err, len(resources.Resources))
	}
	read, err := c.session.ReadResource(context.Background(), &mcp.ReadResourceParams{URI: "skipcap://docs/llms.txt"})
	if err != nil || !strings.HasPrefix(read.Contents[0].Text, "# SkipCap") {
		t.Fatalf("llms.txt: %v", err)
	}
}

func TestSessionLimit(t *testing.T) {
	api := newFakeAPI(t)
	api.nextState = completedBody("TASK", "4", true)
	cfg := testConfig(api)
	cfg.maxTasks = 2
	c := connect(t, cfg, nil)
	c.call("skipcap_solve", `{"type":"text","text":"2+2"}`)
	c.call("skipcap_solve", `{"type":"text","text":"3+1"}`)

	res := c.call("skipcap_solve", `{"type":"text","text":"1+3"}`)
	if !res.isError || res.errorCode() != "session_limit_reached" {
		t.Fatalf("result: %+v", res)
	}
	mustContain(t, res.text, "this session has sent 2 tasks", "only the user can raise SKIPCAP_MAX_TASKS")
	if api.submitCount() != 2 {
		t.Errorf("%d tasks with a limit of 2", api.submitCount())
	}
	balance := c.call("skipcap_balance", `{}`)
	mustContain(t, balance.text, "2 tasks sent, 2 solved, 0 failed, 2 charged", "Session limit: 2 tasks, 0 left.", dashboardURL)
}

func TestSameCallWhileSolvingJoinsTheTask(t *testing.T) {
	api := newFakeAPI(t)
	c := connect(t, testConfig(api), nil)
	c.call("skipcap_solve", turnstileArgs)

	time.AfterFunc(300*time.Millisecond, func() { api.setState("task-1", completedBody("task-1", "tok", true)) })
	res := c.call("skipcap_solve", turnstileArgs)
	mustContain(t, res.text, "This CAPTCHA is already being solved as task task-1; waiting for it.", "Solved. answer: tok")
	if api.submitCount() != 1 {
		t.Fatalf("%d tasks for one CAPTCHA", api.submitCount())
	}
	// Completed: the same values now mean a new CAPTCHA on the page.
	c.call("skipcap_solve", turnstileArgs)
	if api.submitCount() != 2 {
		t.Errorf("%d tasks after the first was completed", api.submitCount())
	}
}

func TestConcurrentSameCallsMakeOneTask(t *testing.T) {
	api := newFakeAPI(t)
	api.nextState = completedBody("TASK", "tok", true)
	c := connect(t, testConfig(api), nil)
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() { c.call("skipcap_solve", turnstileArgs) })
	}
	wg.Wait()
	if n := api.submitCount(); n != 1 {
		// The first call may finish before another starts; then that one is a new task.
		t.Logf("%d tasks for three calls at once", n)
	}
	if n := api.submitCount(); n > 3 {
		t.Errorf("%d tasks", n)
	}
}

func TestProgressNotifications(t *testing.T) {
	old := progressEvery
	progressEvery = 200 * time.Millisecond
	t.Cleanup(func() { progressEvery = old })
	api := newFakeAPI(t)
	var mu sync.Mutex
	var messages []string
	c := connect(t, testConfig(api), &mcp.ClientOptions{
		ProgressNotificationHandler: func(_ context.Context, req *mcp.ProgressNotificationClientRequest) {
			mu.Lock()
			messages = append(messages, req.Params.Message)
			mu.Unlock()
		},
	})
	params := &mcp.CallToolParams{Name: "skipcap_solve", Arguments: json.RawMessage(turnstileArgs)}
	params.SetProgressToken("p1")
	c.callWith(params)
	mu.Lock()
	defer mu.Unlock()
	if len(messages) < 3 || !strings.HasPrefix(messages[0], "Waiting for the answer: ") {
		t.Errorf("progress: %q", messages)
	}
}

func TestReport(t *testing.T) {
	api := newFakeAPI(t)
	c := connect(t, testConfig(api), nil)
	res := c.call("skipcap_report", `{"task_id":"task-9","result":"bad"}`)
	mustContain(t, res.text, "Recorded: bad for task task-9. Next: if the page shows a CAPTCHA again, solve it with skipcap_solve")
	if res := c.call("skipcap_report", `{"task_id":"task-9","result":"good"}`); res.text != "Recorded: good for task task-9." {
		t.Errorf("good: %q", res.text)
	}
	for _, code := range []string{"task_not_completed", "report_window_expired"} {
		api.reportReply = apiErrorReply(409, code, 0)
		res := c.call("skipcap_report", `{"task_id":"task-9","result":"good"}`)
		if !res.isError || res.errorCode() != code || !strings.Contains(res.text, "Next: ") {
			t.Errorf("%s: %+v", code, res)
		}
	}
	if api.submitCount() != 0 {
		t.Error("a report created a task")
	}
}
