package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestRetryFailureKeepsTheUnknownOutcome(t *testing.T) {
	api := newFakeAPI(t)
	api.nextState = completedBody("TASK", "tok", true)
	api.dropAnswers = 3
	cfg := testConfig(api)
	cfg.window = 5 * time.Second
	cfg.maxTasks = 1
	c := connect(t, cfg, nil)
	if res := c.call("skipcap_solve", turnstileArgs); res.errorCode() != "api_unreachable" {
		t.Fatalf("first call: %+v", res)
	}
	balance := c.call("skipcap_balance", `{}`)
	mustContain(t, balance.text, "without a task_id: 1.", "calling skipcap_solve again with the same arguments")
	if strings.Contains(balance.text, "skipcap_get_result") {
		t.Errorf("get_result advised for a task without task_id:\n%s", balance.text)
	}

	// A limit, a server error and even a refusal after the lost answer keep
	// the key and the reservation: the first submit may have made the task.
	for _, reply := range []func(http.ResponseWriter){
		apiErrorReply(429, "ERROR_RATE_LIMIT", 1),
		apiErrorReply(503, "internal_error", 1),
		apiErrorReply(400, "invalid_turnstile_params", 0),
	} {
		api.mu.Lock()
		api.submitReply = reply
		api.mu.Unlock()
		c.call("skipcap_solve", turnstileArgs)
		mustContain(t, c.call("skipcap_balance", `{}`).text, "Outcome not known yet: 1.", "0 left.")
	}
	api.mu.Lock()
	api.submitReply = nil
	api.mu.Unlock()
	if res := c.call("skipcap_solve", turnstileArgs); res.field("task_id") != "task-1" || api.submitCount() != 1 {
		t.Errorf("after the repeats: %+v, %d tasks", res, api.submitCount())
	}
}

// waitForWaiter returns once a call waits in join for the entry fp.
func waitForWaiter(t *testing.T, s *session, fp string) {
	t.Helper()
	for range 200 {
		s.mu.Lock()
		waiting := s.calls[fp] != nil && s.calls[fp].waiters > 0
		s.mu.Unlock()
		if waiting {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("no call waits")
}

func TestWaiterGetsTheTaskItWaitedFor(t *testing.T) {
	s := newSession(10)
	if _, key, _ := joinTriple(s, context.Background(), "fp", false); key == "" {
		t.Fatal("no reservation")
	}
	type joined struct{ taskID, key string }
	got := make(chan joined)
	go func() {
		id, key, _ := joinTriple(s, context.Background(), "fp", false)
		got <- joined{id, key}
	}()
	waitForWaiter(t, s, "fp")
	// The task ends before the waiting call wakes up.
	s.submitted("fp", submitCreated, "t1", taskInfo{}, nil)
	s.finish("t1", true, boolPtr(true))
	if j := <-got; j.taskID != "t1" || j.key != "" {
		t.Errorf("the waiting call got %+v, not the task it waited for", j)
	}
	if len(s.calls) != 0 {
		t.Errorf("a finished entry stayed after its last waiter: %d", len(s.calls))
	}

	// A refusal is final for the waiting call too: it gets the same refusal
	// and sends nothing, since a new submit could become a paid task.
	_, _, _ = joinTriple(s, context.Background(), "fp2", false)
	refusals := make(chan *toolError, 1)
	go func() {
		id, key, problem := joinTriple(s, context.Background(), "fp2", false)
		if id != "" || key != "" {
			t.Errorf("after a refusal: %q %q", id, key)
		}
		refusals <- problem
	}()
	waitForWaiter(t, s, "fp2")
	refusal := apiError("insufficient_balance", errorContext{})
	s.submitted("fp2", submitRefused, "", taskInfo{}, refusal)
	if problem := <-refusals; problem != refusal {
		t.Errorf("the waiting call got %+v", problem)
	}
}

func TestNoReservationAfterTheContextEnded(t *testing.T) {
	s := newSession(2)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, key, problem := joinTriple(s, ctx, "fp", false)
	if key != "" || problem == nil || problem.Code != "cancelled" {
		t.Fatalf("join after cancel: %q %+v", key, problem)
	}
	if !strings.Contains(problem.Next, "skipcap_balance") || !strings.Contains(problem.Next, "may be charged") || strings.Contains(problem.Next, "get_result") {
		t.Errorf("next without a task_id: %s", problem.Next)
	}
	if c := s.counters(); *c.Left != 2 || c.Unknown != 0 {
		t.Errorf("counters %+v", c)
	}
	// A submit under way counts against the limit.
	_, _, _ = joinTriple(s, context.Background(), "fp", false)
	if c := s.counters(); *c.Left != 1 {
		t.Errorf("left with a submit under way: %d", *c.Left)
	}
}

func TestChallengeHintOutlivesTheEntry(t *testing.T) {
	api := newFakeAPI(t)
	api.nextState = failedBody("TASK", "ERROR_NO_SLOT_AVAILABLE", false)
	c := connect(t, testConfig(api), nil)
	c.call("skipcap_solve", `{"type":"turnstile","site_key":"0x4AAA","page_url":"https://e.com/","page_data":"abc"}`)
	res := c.call("skipcap_get_result", `{"task_id":"task-1"}`)
	mustContain(t, res.text, "reload the page, read chlPageData")
}

func TestNAT64AndOwnAddressesAreBlocked(t *testing.T) {
	for addr, blocked := range map[string]bool{
		"64:ff9b::a00:1":         true,  // 10.0.0.1
		"64:ff9b::a9fe:a9fe":     true,  // 169.254.169.254
		"64:ff9b::808:808":       false, // 8.8.8.8
		"64:ff9b:1:c0a8:1:100::": true,  // local-use NAT64: closed whole
		"64:ff9b:1::808:808":     true,
		"::ffff:127.0.0.1":       true,
		"8.8.8.8":                false,
		"2001:4860:4860::8888":   false,
		"fe80::1":                true,
		"100.64.1.1":             true,
		"64:ff9b::7f00:1":        true, // 127.0.0.1
		"64:ff9b::6440:101":      true, // 100.64.1.1
		"64:ff9b::ac10:1":        true, // 172.16.0.1
		"64:ff9b::c0a8:101":      true, // 192.168.1.1
		"64:ff9b::e000:1":        true, // 224.0.0.1
		"64:ff9b::0:0":           true, // 0.0.0.0
		"64:ff9b::101:101":       false,
	} {
		if got := blockedAddr(netip.MustParseAddr(addr)); got != blocked {
			t.Errorf("%s: blocked %t", addr, got)
		}
	}
	addrs, _ := net.InterfaceAddrs()
	for _, addr := range addrs {
		if prefix, err := netip.ParsePrefix(addr.String()); err == nil && !blockedAddr(prefix.Addr()) {
			t.Errorf("an address of this computer is open: %s", prefix.Addr())
		}
	}
}

func TestKeyCutAfterADotAndALineBreak(t *testing.T) {
	if got := redact("backup."+keyLike, ""); got != "backup.[redacted]" {
		t.Errorf("after a dot: %s", got)
	}
	raw := json.RawMessage(`{"a":"line\n` + keyLike + `","b":"x\"` + keyLike + `","c":"0.AbCskc_ksYmWwnEjB3n3IMt_OCuiUsW"}`)
	clean := string(redactJSON(raw, ""))
	var out map[string]string
	if err := json.Unmarshal([]byte(clean), &out); err != nil {
		t.Fatalf("invalid JSON %s: %v", clean, err)
	}
	if strings.Contains(clean, "skc_ksYmWwnEjB3n3IMt_FAKE") || out["a"] != "line\n[redacted]" || out["b"] != `x"[redacted]` {
		t.Errorf("redacted JSON: %s", clean)
	}
	if out["c"] != "0.AbCskc_ksYmWwnEjB3n3IMt_OCuiUsW" {
		t.Errorf("a token was changed: %s", out["c"])
	}

	c := connect(t, testConfig(newFakeAPI(t)), nil)
	for _, id := range []string{"backup." + keyLike, `line\n` + keyLike} {
		res := c.call("skipcap_get_result", `{"task_id":"`+id+`"}`)
		if strings.Contains(res.text+res.structuredJSON(), "skc_ksYm") {
			t.Errorf("%s: %s %s", id, res.text, res.structuredJSON())
		}
	}
}

func TestImageErrorsSayNoTransportDetails(t *testing.T) {
	allowLoopback(t)
	c := connect(t, testConfig(newFakeAPI(t)), nil)
	closed, _ := net.Listen("tcp", "127.0.0.1:0")
	address := closed.Addr().String()
	closed.Close()
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write(pngBytes) }))
	t.Cleanup(plain.Close)
	for _, url := range []string{"http://" + address + "/a.png", strings.Replace(plain.URL, "http:", "https:", 1) + "/a.png"} {
		res := c.call("skipcap_solve", `{"type":"image","image_url":"`+url+`"}`)
		message := res.text + res.structuredJSON()
		if res.errorCode() != "image_download_failed" || strings.Contains(message, "127.0.0.1") ||
			strings.Contains(message, "dial") || strings.Contains(message, "tls") {
			t.Errorf("%s: %s", url, message)
		}
	}
}

func TestAnswerWithinFourKiB(t *testing.T) {
	for _, e := range []*toolError{
		errArguments(strings.Repeat("\x01", 5000)),
		errArguments(strings.Repeat("é", 3000)),
		{Code: "x", Message: "m", Next: strings.Repeat("<\n", 2000), Action: actionFix, RequestID: strings.Repeat("\x02", 900)},
	} {
		handler := redactResults("")(func(context.Context, string, mcp.Request) (mcp.Result, error) {
			long := errorResult(e, strings.Repeat("t", 700), boolPtr(false))
			prependText(long, strings.Repeat("x", 100))
			return long, nil
		})
		out, _ := handler(context.Background(), "tools/call", nil)
		res := out.(*mcp.CallToolResult)
		text := res.Content[0].(*mcp.TextContent).Text
		if size := answerSize(res); size > maxAnswerText || !utf8.ValidString(text) || !json.Valid(res.StructuredContent.(json.RawMessage)) {
			t.Errorf("an answer of %d bytes", size)
		}
	}
}

func TestBaseURLErrorHidesTheLogin(t *testing.T) {
	for _, url := range []string{"https://user:secretpw@example.io", "ftp://user:secretpw@example.io", "https://:443", "https://user:secretpw@:443", "https:user:secretpw@example.io", "http:user:secretpw@127.0.0.1"} {
		_, err := loadConfig(func(name string) string { return map[string]string{"SKIPCAP_BASE_URL": url}[name] })
		if err == nil || strings.Contains(err.Error(), "secretpw") || strings.Contains(err.Error(), "user") {
			t.Errorf("%s: %v", url, err)
		}
	}
}

func TestEmptyHostIsALocalError(t *testing.T) {
	api := newFakeAPI(t)
	c := connect(t, testConfig(api), nil)
	if res := c.call("skipcap_solve", `{"type":"turnstile","site_key":"0x4AAA","page_url":"https://:443/"}`); res.errorCode() != "invalid_arguments" {
		t.Errorf("page_url: %+v", res)
	}
	if res := c.call("skipcap_solve", `{"type":"image","image_url":"https://:443/a.png"}`); res.errorCode() != "image_download_failed" {
		t.Errorf("image_url: %+v", res)
	}
	if api.submitCount() != 0 {
		t.Errorf("%d tasks", api.submitCount())
	}
}
