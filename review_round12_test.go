package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// movableClock is a calendar that the server of a test moves.
type movableClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *movableClock) read() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *movableClock) sleep(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// submitOnReusedConnection sends one POST with key K on a warm HTTP/1.1
// connection that the server closes without an answer to the first POST;
// sleep: the computer sleeps for 25 h before the close.
func submitOnReusedConnection(t *testing.T, sleep bool) (keys []string, err error) {
	t.Helper()
	clock := &movableClock{now: time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)}
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.Write([]byte("ok"))
			return
		}
		_, _ = io.ReadAll(r.Body)
		mu.Lock()
		keys = append(keys, r.Header.Get("Idempotency-Key"))
		first := len(keys) == 1
		mu.Unlock()
		if first {
			if sleep {
				clock.sleep(25 * time.Hour)
			}
			conn, _, _ := w.(http.Hijacker).Hijack()
			conn.Close()
			return
		}
		w.WriteHeader(http.StatusAccepted)
		w.Write([]byte(`{"task_id":"task-1","status":"processing"}`))
	}))
	t.Cleanup(srv.Close)
	client := newAPIClient("skipcap-mcp/test")
	warm, werr := client.Get(srv.URL + "/warm")
	if werr != nil {
		t.Fatal(werr)
	}
	_, _ = io.ReadAll(warm.Body)
	warm.Body.Close()

	ctx, cancel := withKeyTerm(context.Background(), "K", clock.read().Add(safeRepeat), clock.read)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL+"/api/submit", bytes.NewReader([]byte(`{"type":"text"}`)))
	req.Header.Set("Idempotency-Key", "K")
	resp, err := client.Do(req)
	if err == nil {
		resp.Body.Close()
	}
	mu.Lock()
	defer mu.Unlock()
	return append([]string(nil), keys...), err
}

// Sol review 12: http.Transport repeats a POST with an Idempotency-Key inside
// one RoundTrip after a reused connection broke; that repeat checks the term too.
func TestTransportRepeatOfAKeyChecksTheCalendar(t *testing.T) {
	keys, err := submitOnReusedConnection(t, false)
	if err != nil || strings.Join(keys, " ") != "K K" {
		t.Fatalf("control: the transport did not repeat on its own: %v, %v", keys, err)
	}
	keys, err = submitOnReusedConnection(t, true)
	if len(keys) != 1 || !errors.Is(err, errKeyExpired) {
		t.Fatalf("after the sleep: %v, %v", keys, err)
	}
}

// The same through skipcap_solve: one POST, then repeat_may_charge without charged.
func TestSolveAfterASleepInsideTheTransportRepeat(t *testing.T) {
	clk := &movableClock{now: time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)}
	old := clock
	clock = clk.read
	t.Cleanup(func() { clock = old })
	api := newFakeAPI(t)
	api.balanceReply = func(w http.ResponseWriter) {
		w.Write([]byte(`{"limited":true,"currency":"USD","available":"1.0000","real":"1.0000","bonus":"0.0000","frozen":"0.0000"}`))
	}
	api.submitReply = func(w http.ResponseWriter) {
		clk.sleep(25 * time.Hour)
		conn, _, _ := w.(http.Hijacker).Hijack()
		conn.Close()
	}
	c := connect(t, testConfig(api), nil)
	c.call("skipcap_balance", `{}`) // the connection is warm
	res := c.call("skipcap_solve", turnstileArgs)
	if res.errorCode() != codeRepeatMayCharge || strings.Contains(res.structuredJSON(), `"charged"`) {
		t.Fatalf("%s\n%s", res.text, res.structuredJSON())
	}
	api.mu.Lock()
	defer api.mu.Unlock()
	if api.submitCalls != 1 {
		t.Fatalf("%d POSTs", api.submitCalls)
	}
}
