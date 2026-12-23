package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

const keyLike = "skc_ksYmWwnEjB3n3IMt_FAKEFAKEFAKEfakefake0000"

func TestLostSubmitAnswerMakesNoSecondTask(t *testing.T) {
	api := newFakeAPI(t)
	api.nextState = completedBody("TASK", "tok", true)
	api.dropAnswers = 3 // the first submit and both of its repeats inside the SDK
	cfg := testConfig(api)
	cfg.window = 5 * time.Second
	cfg.maxTasks = 1
	c := connect(t, cfg, nil)

	first := c.call("skipcap_solve", turnstileArgs)
	if !first.isError || first.errorCode() != "api_unreachable" {
		t.Fatalf("first call: %+v", first)
	}
	balance := c.call("skipcap_balance", `{}`)
	mustContain(t, balance.text, "Outcome not known yet: 1.", "Session limit: 1 tasks, 0 left.")

	second := c.call("skipcap_solve", turnstileArgs)
	if second.isError || second.field("task_id") != "task-1" {
		t.Fatalf("second call: %+v", second)
	}
	if api.submitCount() != 1 {
		t.Errorf("%d paid tasks for one CAPTCHA after a lost answer", api.submitCount())
	}
	// The reservation was kept, so another CAPTCHA is over the limit.
	other := c.call("skipcap_solve", `{"type":"turnstile","site_key":"0x4AAAother","page_url":"https://example.com/"}`)
	if other.errorCode() != "session_limit_reached" {
		t.Errorf("other call: %+v", other)
	}
}

func TestRefusedSubmitFreesTheReservation(t *testing.T) {
	api := newFakeAPI(t)
	api.submitReply = apiErrorReply(400, "invalid_turnstile_params", 0)
	cfg := testConfig(api)
	cfg.maxTasks = 1
	c := connect(t, cfg, nil)
	res := c.call("skipcap_solve", turnstileArgs)
	if res.field("charged") != "" || !strings.Contains(res.text, "charged: false") {
		t.Errorf("a refused submit: %+v", res)
	}
	balance := c.call("skipcap_balance", `{}`)
	mustContain(t, balance.text, "0 tasks sent", "1 left.")
}

func TestKeyNeverLeaks(t *testing.T) {
	api := newFakeAPI(t)
	c := connect(t, testConfig(api), nil)
	for _, args := range []string{
		`{"task_id":"` + keyLike + `"}`,
		`{"` + keyLike + `":"x"}`,
	} {
		res := c.call("skipcap_get_result", args)
		raw := res.text + res.structuredJSON()
		if strings.Contains(raw, "skc_ksYm") || !strings.Contains(raw, "[redacted]") {
			t.Errorf("%s: %s", args, raw)
		}
	}
	report := c.call("skipcap_report", `{"task_id":"`+keyLike+`","result":"good"}`)
	if strings.Contains(report.text+report.structuredJSON(), "skc_ksYm") {
		t.Errorf("report: %+v", report)
	}

	_, err := loadConfig(func(name string) string {
		return map[string]string{"SKIPCAP_MAX_TASKS": keyLike}[name]
	})
	var stderr bytes.Buffer
	logError(&stderr, err, "")
	if strings.Contains(stderr.String(), "skc_ksYm") || !strings.Contains(stderr.String(), "[redacted]") {
		t.Errorf("stderr: %s", stderr.String())
	}
	logError(&stderr, errors.New("bad value my-own-key-123"), "my-own-key-123")
	if strings.Contains(stderr.String(), "my-own-key-123") {
		t.Errorf("stderr: %s", stderr.String())
	}
}

func TestRedactKeepsTokens(t *testing.T) {
	token := "0.AbCskc_ksYmWwnEjB3n3IMt_OCuiUsW_3Lodkxte7IPe75wzyg"
	if got := redact(token, ""); got != token {
		t.Errorf("a token was changed: %s", got)
	}
	if got := redact("task "+keyLike, ""); got != "task [redacted]" {
		t.Errorf("got %s", got)
	}
}

func TestPlainHTTPOnlyForThisComputer(t *testing.T) {
	for url, ok := range map[string]bool{
		"https://api.example.com":    true,
		"http://127.0.0.1:8082":      true,
		"http://localhost:8082":      true,
		"http://[::1]:8082":          true,
		"http://api.skipcap.io":      false,
		"http://10.0.0.5:8082":       false,
		"https://user:pw@example.io": false,
	} {
		_, err := loadConfig(func(name string) string {
			return map[string]string{"SKIPCAP_BASE_URL": url}[name]
		})
		if (err == nil) != ok {
			t.Errorf("%s: %v", url, err)
		}
	}
}

func allowLoopback(t *testing.T) {
	old := blockedAddr
	blockedAddr = func(a netip.Addr) bool { return !a.Unmap().IsLoopback() && old(a) }
	t.Cleanup(func() { blockedAddr = old })
}

func TestImageURLReachesPublicAddressesOnly(t *testing.T) {
	api := newFakeAPI(t)
	api.nextState = completedBody("TASK", "ok", true)
	c := connect(t, testConfig(api), nil)
	picture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/metadata":
			http.Redirect(w, r, "http://169.254.169.254/latest/meta-data", http.StatusFound)
		case "/private":
			http.Redirect(w, r, "http://10.1.2.3/x.png", http.StatusFound)
		case "/login":
			http.Redirect(w, r, "http://user:pw@"+r.Host+"/ok.png", http.StatusFound)
		default:
			w.Write(pngBytes)
		}
	}))
	t.Cleanup(picture.Close)
	solve := func(url string) callResult {
		return c.call("skipcap_solve", `{"type":"image","image_url":"`+url+`"}`)
	}

	if res := solve(picture.URL + "/ok.png"); res.errorCode() != "image_download_failed" || !strings.Contains(res.text, "not a public") {
		t.Errorf("loopback: %+v", res)
	}
	if res := solve("http://user:pw@example.com/a.png"); res.errorCode() != "image_download_failed" {
		t.Errorf("userinfo: %+v", res)
	}
	if res := solve("ftp://example.com/a.png"); res.errorCode() != "image_download_failed" {
		t.Errorf("ftp: %+v", res)
	}
	allowLoopback(t)
	for _, path := range []string{"/metadata", "/private", "/login"} {
		if res := solve(picture.URL + path); res.errorCode() != "image_download_failed" {
			t.Errorf("redirect %s: %+v", path, res)
		}
	}
	if res := solve(picture.URL + "/ok.png"); res.isError {
		t.Errorf("public picture: %+v", res)
	}
	if api.submitCount() != 1 {
		t.Errorf("%d tasks", api.submitCount())
	}
}

func TestProxyFingerprintIsNormalized(t *testing.T) {
	api := newFakeAPI(t)
	c := connect(t, testConfig(api), nil)
	c.call("skipcap_solve", `{"type":"turnstile","site_key":"0x4A","page_url":"https://e.com/","proxy":{"type":"socks5","host":"h.example.com","port":1080}}`)
	res := c.call("skipcap_solve", `{"type":"turnstile","site_key":"0x4A","page_url":"https://e.com/","proxy":{"type":"SOCKS5","host":" h.example.com ","port":"1080"}}`)
	mustContain(t, res.text, "already being solved as task task-1")
	if api.submitCount() != 1 {
		t.Errorf("%d tasks for one proxy written two ways", api.submitCount())
	}
}

func TestTaskNotFoundLeavesTheCall(t *testing.T) {
	api := newFakeAPI(t)
	c := connect(t, testConfig(api), nil)
	c.call("skipcap_solve", turnstileArgs)
	api.mu.Lock()
	delete(api.state, "task-1")
	api.mu.Unlock()
	if res := c.call("skipcap_get_result", `{"task_id":"task-1"}`); res.errorCode() != "task_not_found" {
		t.Fatalf("get_result: %+v", res)
	}
	c.call("skipcap_solve", turnstileArgs)
	if api.submitCount() != 2 {
		t.Errorf("the same call still waited for a task the API does not know: %d tasks", api.submitCount())
	}
}

func TestJoinWaitRespectsTheContext(t *testing.T) {
	s := newSession(10)
	if _, _, problem := joinTriple(s, context.Background(), "fp", false); problem != nil {
		t.Fatal(problem)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, _, problem := joinTriple(s, ctx, "fp", false)
	if problem == nil || problem.Code != "busy" || time.Since(start) > time.Second {
		t.Errorf("join under way: %+v after %s", problem, time.Since(start))
	}
}

func TestSessionDropsFinishedEntries(t *testing.T) {
	s := newSession(0)
	for i := range 50 {
		fp := fmt.Sprintf("fp-%d", i)
		_, _, _ = joinTriple(s, context.Background(), fp, false)
		id := fmt.Sprintf("t-%d", i)
		s.submitted(fp, submitCreated, id, taskInfo{}, nil)
		s.finish(id, i%2 == 0, boolPtr(true))
	}
	c := s.counters()
	if len(s.tasks) != 0 || len(s.calls) != 0 || c.Sent != 50 || c.Completed != 25 || c.Failed != 25 || c.Unknown != 0 {
		t.Errorf("tasks %d calls %d counters %+v", len(s.tasks), len(s.calls), c)
	}
}

func TestFailureHints(t *testing.T) {
	cases := []struct {
		name, args, state string
		code, action      string
		has, hasNot       []string
	}{
		{"challenge bad proxy", `{"type":"turnstile","site_key":"0x4AAA","page_url":"https://e.com/","page_data":"abc","proxy":{"type":"http","host":"p.example.com","port":8080}}`,
			failedBody("TASK", "ERROR_BAD_PROXY", false), "ERROR_BAD_PROXY", actionFix,
			[]string{"check that your proxy works", "reload the page, read chlPageData", "charged: false"}, []string{"then call skipcap_solve again."}},
		{"unknown code", turnstileArgs, failedBody("TASK", "SOMETHING_NEW", true), "task_failed", actionStop,
			[]string{"stop and tell the user", "charged: true"}, []string{"SOMETHING_NEW", "again"}},
		{"no slot", turnstileArgs, failedBody("TASK", "ERROR_NO_SLOT_AVAILABLE", false), "ERROR_NO_SLOT_AVAILABLE", actionWait,
			[]string{"skipcap_get_result will not help", "call skipcap_solve again with the same arguments once"}, []string{"call the same tool again"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			api := newFakeAPI(t)
			api.nextState = tc.state
			c := connect(t, testConfig(api), nil)
			res := c.call("skipcap_solve", tc.args)
			if res.errorCode() != tc.code || res.errorAction() != tc.action {
				t.Fatalf("result: %+v", res)
			}
			mustContain(t, res.text, tc.has...)
			for _, part := range tc.hasNot {
				if strings.Contains(res.text, part) {
					t.Errorf("text has %q:\n%s", part, res.text)
				}
			}
		})
	}
	api := newFakeAPI(t)
	api.submitReply = apiErrorReply(400, "brand_new_code", 0)
	c := connect(t, testConfig(api), nil)
	if res := c.call("skipcap_solve", turnstileArgs); res.errorCode() != "request_failed" || strings.Contains(res.text, "brand_new_code") {
		t.Errorf("unknown refusal: %+v", res)
	}
}

func TestUnreachableAPIIsNotProcessing(t *testing.T) {
	api := newFakeAPI(t)
	c := connect(t, testConfig(api), nil)
	api.resultReply = func(w http.ResponseWriter, _ string) { apiErrorReply(503, "internal_error", 0)(w) }
	res := c.call("skipcap_solve", turnstileArgs)
	if res.field("status") == "processing" || res.errorCode() != "internal_error" || res.field("task_id") != "task-1" {
		t.Errorf("result: %+v", res)
	}
	for _, err := range []error{context.DeadlineExceeded, &netTimeout{}} {
		if got := fromSDK(err, errorContext{}); got.Code != "api_unreachable" {
			t.Errorf("%v: %s", err, got.Code)
		}
	}
}

type netTimeout struct{}

func (*netTimeout) Error() string   { return "i/o timeout" }
func (*netTimeout) Timeout() bool   { return true }
func (*netTimeout) Temporary() bool { return true }

func TestChecksBeforeSubmit(t *testing.T) {
	api := newFakeAPI(t)
	c := connect(t, testConfig(api), nil)
	path := writePNG(t)
	for args, part := range map[string]string{
		`{"type":"grid","image_path":"` + path + `","instructions":"buses","rows":0}`: "rows and cols must be 1 or more",
		`{"type":"text","text":"2+2","case_sensitive":true}`:                          "case_sensitive is a field of image",
		`{"type":"turnstile","site_key":"0x4AAA","page_url":"https://"}`:              "and a host",
		`{"type":"turnstile","site_key":"0x","page_url":"https://e.com/"}`:            "is cut short",
		`{"type":"recaptcha_v2","site_key":"0x","page_url":"https://e.com/"}`:         "is cut short",
	} {
		res := c.call("skipcap_solve", args)
		if !res.isError || !strings.Contains(res.text, part) || !strings.Contains(res.text, "charged: false") {
			t.Errorf("%s: %+v", args, res)
		}
	}
	long := strings.Repeat("x", 5000)
	if res := c.call("skipcap_solve", `{"type":"text","`+long+`":1}`); len(res.text) > maxAnswerText {
		t.Errorf("an echo of %d characters", len(res.text))
	}
	if api.submitCount() != 0 {
		t.Errorf("%d tasks", api.submitCount())
	}
}

func TestListTypesIsStructured(t *testing.T) {
	c := connect(t, testConfig(nil), nil)
	res := c.call("skipcap_list_types", `{}`)
	if res.structured["types"] == nil || res.field("documentation") != "skipcap://docs/llms.txt" {
		t.Errorf("structured: %v", res.structured)
	}
}
