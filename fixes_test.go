package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestClosedAddrNonPublicPrefixes(t *testing.T) {
	blocked := []string{
		"0.0.0.1",
		"192.0.0.1",
		"192.0.2.1",
		"198.18.0.1",
		"198.51.100.1",
		"203.0.113.1",
		"240.0.0.1",
		"255.255.255.255",
		"::2",
		"100::1",
		"2001::1",
		"2001:db8::1",
		"2002:7f00:1::",
		"64:ff9b::0.0.0.1",
		"64:ff9b::198.18.0.1",
	}
	for _, raw := range blocked {
		addr := netip.MustParseAddr(raw)
		if !blockedAddr(addr) {
			t.Errorf("expected %s to be blocked", raw)
		}
	}
	for _, raw := range []string{"93.184.216.34", "2001:4860:4860::8888"} {
		if closedAddr(netip.MustParseAddr(raw)) {
			t.Errorf("expected public address %s to be allowed by closedAddr", raw)
		}
	}
}

func TestDecodeBase64BoundsAndCaseInsensitiveDataURI(t *testing.T) {
	huge := strings.Repeat("A", maxBase64Len+16)
	if _, err := decodeBase64(huge); !errors.Is(err, errImageTooLarge) {
		t.Fatalf("expected errImageTooLarge, got %v", err)
	}
	_, problem := loadImage(context.Background(), solveArgs{ImageBase64: huge})
	if problem == nil || problem.Code != "image_too_large" {
		t.Fatalf("expected image_too_large, got %+v", problem)
	}
	_, problem = loadImage(context.Background(), solveArgs{ImageURL: "DATA:image/png;base64," + huge})
	if problem == nil || problem.Code != "image_too_large" {
		t.Fatalf("expected image_too_large for DATA: URI, got %+v", problem)
	}

	valid := "DATA:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes)
	got, problem := loadImage(context.Background(), solveArgs{ImageURL: valid})
	if problem != nil || string(got) != string(pngBytes) {
		t.Fatalf("DATA: URI failed: len=%d problem=%+v", len(got), problem)
	}
}

func TestDownloadCancelledReturnsCancelled(t *testing.T) {
	started := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	}))
	defer srv.Close()
	oldBlocked := blockedAddr
	blockedAddr = func(netip.Addr) bool { return false }
	t.Cleanup(func() { blockedAddr = oldBlocked })

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan *toolError, 1)
	go func() {
		_, problem := download(ctx, srv.URL+"/captcha.png")
		done <- problem
	}()
	<-started
	cancel()
	problem := <-done
	if problem == nil || problem.Code != "cancelled" {
		t.Fatalf("expected cancelled, got %+v", problem)
	}
}

func TestEndedTaskLineAndAlreadyRunningInStructuredContent(t *testing.T) {
	api := newFakeAPI(t)
	api.dropAnswers = 3
	api.nextState = failedBody("TASK", "ERROR_CAPTCHA_UNSOLVABLE", false)
	cfg := testConfig(api)
	cfg.window = 5 * time.Second
	c := connect(t, cfg, nil)

	c.call("skipcap_solve", turnstileArgs)
	res := c.call("skipcap_solve", turnstileArgs)
	if !res.isError || res.errorCode() != "ERROR_CAPTCHA_UNSOLVABLE" {
		t.Fatalf("expected ERROR_CAPTCHA_UNSOLVABLE, got %+v", res)
	}
	mustContain(t, res.text, "task-1")
	res = c.call("skipcap_solve", turnstileArgs)
	mustContain(t, res.text, "already has task task-1, which has ended", "new_task_ok true")
	mustContain(t, res.structuredJSON(), "already has task task-1, which has ended", "new_task_ok true")

	// Also verify the already-being-solved notice on a non-error completed result.
	api2 := newFakeAPI(t)
	c2 := connect(t, testConfig(api2), nil)
	c2.call("skipcap_solve", turnstileArgs)
	time.AfterFunc(200*time.Millisecond, func() { api2.setState("task-1", completedBody("task-1", "tok", true)) })
	res2 := c2.call("skipcap_solve", turnstileArgs)
	mustContain(t, res2.structuredJSON(), "already being solved as task task-1")
}

func TestReportTimeoutStopsRepeatedRetryAfter(t *testing.T) {
	old := reportTimeout
	reportTimeout = 150 * time.Millisecond
	t.Cleanup(func() { reportTimeout = old })

	api := newFakeAPI(t)
	api.reportReply = apiErrorReply(429, "ERROR_RATE_LIMIT", 120)
	c := connect(t, testConfig(api), nil)

	start := time.Now()
	res := c.call("skipcap_report", `{"task_id":"task-1","result":"bad"}`)
	if took := time.Since(start); took > 2*time.Second {
		t.Fatalf("skipcap_report hung for %s", took)
	}
	if !res.isError || res.errorCode() != "ERROR_RATE_LIMIT" {
		t.Fatalf("unexpected result: %+v", res)
	}
}

func TestLoadConfigBaseURLHardening(t *testing.T) {
	env := func(base string) func(string) string {
		return func(k string) string {
			if k == "SKIPCAP_BASE_URL" {
				return base
			}
			return ""
		}
	}
	for _, bad := range []string{
		"http://127.0.0.1:8080?x=1",
		"http://127.0.0.1:8080?",
		"http://127.0.0.1:8080#frag",
		"https://api.skipcap.io?k=v",
	} {
		if _, err := loadConfig(env(bad)); err == nil {
			t.Errorf("expected error for %q", bad)
		}
	}
	for _, ok := range []string{
		"http://LOCALHOST:8080",
		"http://[::ffff:127.0.0.1]:8080",
	} {
		if _, err := loadConfig(env(ok)); err != nil {
			t.Errorf("expected %q to be accepted, got %v", ok, err)
		}
	}
}

func TestUnsentFreshKeyExpiryReleasesSlot(t *testing.T) {
	now := time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	reads := 0
	old := clock
	clock = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		reads++
		// Advance past safeRepeat after join() captures firstSent, before RoundTrip().
		if reads == 3 {
			now = now.Add(25 * time.Hour)
		}
		return now
	}
	t.Cleanup(func() { clock = old })

	api := newFakeAPI(t)
	api.nextState = completedBody("TASK", "ok", true)
	cfg := testConfig(api)
	cfg.maxTasks = 1
	c := connect(t, cfg, nil)

	res := c.call("skipcap_solve", turnstileArgs)
	if !res.isError || res.errorCode() == codeRepeatMayCharge {
		t.Fatalf("expected unsent expiry without repeat_may_charge, got %+v", res)
	}
	if api.submitCount() != 0 {
		t.Fatalf("expected 0 submits, got %d", api.submitCount())
	}
	bal := c.call("skipcap_balance", `{}`)
	mustContain(t, bal.text, "0 tasks sent", "Session limit: 1 tasks, 1 left.")
	if strings.Contains(bal.text, "Outcome not known") {
		t.Fatalf("unsent key left unknown state: %s", bal.text)
	}
	// Reset clock hook behavior: next call succeeds with the freed slot.
	res2 := c.call("skipcap_solve", turnstileArgs)
	if res2.isError || res2.field("answer") != "ok" {
		t.Fatalf("follow-up solve failed: %+v", res2)
	}
}

func TestPauseHolderResetsAndCapsRetryAfter(t *testing.T) {
	step := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		step++
		if step == 1 {
			w.Header().Set("Retry-After", "300")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	client := newAPIClient("skipcap-mcp/test")
	ctx, holder := withPauseHolder(context.Background())

	req1, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	resp1, err := client.Do(req1)
	if err != nil {
		t.Fatal(err)
	}
	resp1.Body.Close()
	if got := holder.get(); got != 120 {
		t.Fatalf("expected Retry-After capped at 120, got %d", got)
	}

	req2, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	resp2, err := client.Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()
	if got := holder.get(); got != 0 {
		t.Fatalf("expected Retry-After reset to 0, got %d", got)
	}
}

func TestDecodeStrictNonObjectJSONError(t *testing.T) {
	for _, raw := range []string{`[]`, `"str"`, `42`} {
		var args solveArgs
		problem := decodeStrict(json.RawMessage(raw), func(d *json.Decoder) error { return d.Decode(&args) }, solveFields...)
		if problem == nil || problem.Message != "arguments must be a JSON object." || strings.Contains(problem.Message, "solveArgs") {
			t.Errorf("%s: got %+v", raw, problem)
		}
	}
}

func TestChallengeForbiddenDestinationNoDoublePunctuation(t *testing.T) {
	e := apiError("forbidden_turnstile_destination", errorContext{taskFailed: true, challenge: true})
	if strings.Contains(e.Next, ".;") || !strings.Contains(e.Next, "; then reload the page") {
		t.Fatalf("unexpected Next: %q", e.Next)
	}
}

func TestFIFOSetReinsertSafety(t *testing.T) {
	s := newFIFOSet(2)
	s.add("a")
	s.remove("a")
	s.add("a")
	s.add("b")
	if !s.remove("a") {
		t.Fatal("stale removed copy evicted re-inserted member")
	}
	if s.len() != 1 {
		t.Fatalf("expected 1 remaining, got %d", s.len())
	}
}

func TestCLIRejectsExtraArgsAfterFlags(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "skipcap-mcp")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	for _, flag := range []string{"--version", "--help"} {
		cmd := exec.Command(bin, flag, "extra")
		err := cmd.Run()
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) || exitErr.ExitCode() != 2 {
			t.Fatalf("%s extra: expected exit 2, got %v", flag, err)
		}
	}
}

func TestAuthRefusalIsNotUncertainOrCharged(t *testing.T) {
	cases := []struct {
		name   string
		status int
		code   string
	}{
		{"invalid_api_key", http.StatusUnauthorized, "invalid_api_key"},
		{"insufficient_scope", http.StatusForbidden, "insufficient_scope"},
		{"ip_not_allowed", http.StatusForbidden, "ip_not_allowed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			api := newFakeAPI(t)
			api.submitReply = apiErrorReply(tc.status, tc.code, 0)
			c := connect(t, testConfig(api), nil)

			res := c.call("skipcap_solve", turnstileArgs)
			if !res.isError || res.errorCode() != tc.code || res.errorAction() != actionStop {
				t.Fatalf("result: %+v", res)
			}
			mustContain(t, res.text, "charged: false")
			mustContain(t, res.structuredJSON(), `"charged":false`)

			balance := c.call("skipcap_balance", `{}`)
			mustContain(t, balance.text, "This session: 0 tasks sent", "Session limit: 100 tasks, 100 left.")
			if strings.Contains(balance.text, "Outcome not known") || strings.Contains(balance.structuredJSON(), "unknown_without_task_id") {
				t.Fatalf("auth refusal left uncertain session state: %s\n%s", balance.text, balance.structuredJSON())
			}
		})
	}
}
