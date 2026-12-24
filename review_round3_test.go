package main

import (
	"context"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestNAT64ToAnOwnAddressIsBlocked(t *testing.T) {
	old := interfaceAddrs
	interfaceAddrs = func() ([]net.Addr, error) {
		return []net.Addr{
			&net.IPNet{IP: net.ParseIP("93.184.216.34"), Mask: net.CIDRMask(24, 32)},
			&net.IPNet{IP: net.ParseIP("2606:2800:220:1::5"), Mask: net.CIDRMask(64, 128)},
		}, nil
	}
	t.Cleanup(func() { interfaceAddrs = old })
	for addr, blocked := range map[string]bool{
		"93.184.216.34":          true,
		"64:ff9b::5db8:d822":     true, // 93.184.216.34 through NAT64
		"2606:2800:220:1::5%en0": true, // a zone does not hide an own address
		"93.184.216.35":          false,
		"64:ff9b::5db8:d823":     false,
		"2606:2800:220:1::6%en0": false,
	} {
		if got := blockedAddr(netip.MustParseAddr(addr)); got != blocked {
			t.Errorf("%s: blocked %t", addr, got)
		}
	}
}

func TestRefusalAfterALostAnswerIsNotFree(t *testing.T) {
	api := newFakeAPI(t)
	api.dropAnswers = 3
	cfg := testConfig(api)
	cfg.window = 5 * time.Second
	c := connect(t, cfg, nil)
	c.call("skipcap_solve", turnstileArgs)
	api.mu.Lock()
	api.submitReply = apiErrorReply(422, "invalid_turnstile_params", 0)
	api.mu.Unlock()
	res := c.call("skipcap_solve", turnstileArgs)
	if !res.isError || res.errorAction() != actionStop || res.field("charged") != "" || strings.Contains(res.structuredJSON(), `"charged"`) {
		t.Fatalf("result: %+v", res)
	}
	mustContain(t, res.text, "may have been charged", "skipcap_balance")
	if strings.Contains(res.text, "charged: false") {
		t.Errorf("an unknown outcome said free:\n%s", res.text)
	}
}

func TestCancelledSubmitIsReusedByTheSameCall(t *testing.T) {
	api := newFakeAPI(t)
	api.nextState = completedBody("TASK", "tok", true)
	api.submitDelay = time.Second
	cfg := testConfig(api)
	cfg.window = 5 * time.Second
	c := connect(t, cfg, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if _, err := c.session.CallTool(ctx, callParams("skipcap_solve", turnstileArgs)); err == nil {
		t.Fatal("the call was not cancelled")
	}
	time.Sleep(1200 * time.Millisecond) // the submit reaches the API and creates the task
	if api.submitCount() != 1 {
		t.Fatalf("the cancelled submit made %d tasks", api.submitCount())
	}
	api.mu.Lock()
	api.submitDelay = 0
	api.mu.Unlock()
	if res := c.call("skipcap_solve", turnstileArgs); res.field("task_id") != "task-1" || api.submitCount() != 1 {
		t.Errorf("after the cancel: %+v, %d tasks", res, api.submitCount())
	}
	next := errCancelled("").Next
	if !strings.Contains(next, "skipcap_balance") || strings.Contains(next, "not sent again") {
		t.Errorf("next promises too much: %s", next)
	}
}

func TestEndedWaiterDoesNotRepeatTheSubmit(t *testing.T) {
	// Both the end of the submit and the end of the context are ready when the
	// waiter wakes; select picks either, so the race is run many times.
	for range 50 {
		s := newSession(10)
		_, _, _ = joinTriple(s, context.Background(), "fp", false)
		ctx, cancel := context.WithCancel(context.Background())
		got := make(chan string)
		go func() {
			_, key, _ := joinTriple(s, ctx, "fp", false)
			got <- key
		}()
		waitForWaiter(t, s, "fp")
		s.mu.Lock()
		cancel()
		s.mu.Unlock()
		s.submitted("fp", submitUnknown, "", taskInfo{}, nil)
		if key := <-got; key != "" || s.calls["fp"].current != nil {
			t.Fatalf("a waiter with an ended context repeated the submit: %q", key)
		}
	}
}

func TestRepeatUnderWayStaysUnknown(t *testing.T) {
	s := newSession(5)
	_, _, _ = joinTriple(s, context.Background(), "fp", false)
	s.submitted("fp", submitUnknown, "", taskInfo{}, nil)
	if _, key, _ := joinTriple(s, context.Background(), "fp", false); key == "" {
		t.Fatal("no repeat")
	}
	if c := s.counters(); c.Unknown != 1 || c.UnknownNoID != 1 || *c.Left != 4 {
		t.Errorf("a repeat under way: %+v left %d", c, *c.Left)
	}
	s.submitted("fp", submitCreated, "t1", taskInfo{}, nil)
	if c := s.counters(); c.Unknown != 1 || c.UnknownNoID != 0 || c.Sent != 1 || *c.Left != 4 {
		t.Errorf("after the repeat: %+v left %d", c, *c.Left)
	}
}

func TestBalanceAfterARefusedRepeatSaysStop(t *testing.T) {
	api := newFakeAPI(t)
	api.dropAnswers = 3
	cfg := testConfig(api)
	cfg.window = 5 * time.Second
	c := connect(t, cfg, nil)
	c.call("skipcap_solve", turnstileArgs)
	api.mu.Lock()
	api.submitReply = apiErrorReply(422, "invalid_turnstile_params", 0)
	api.mu.Unlock()
	c.call("skipcap_solve", turnstileArgs)
	balance := c.call("skipcap_balance", `{}`)
	mustContain(t, balance.text, "without a task_id: 1.", "may have been charged", "one more task for them needs new_task_ok true, after the user has said yes")
	if strings.Contains(balance.text, "call skipcap_solve again") || strings.Contains(balance.field("next"), "call skipcap_solve again") {
		t.Errorf("the balance advises the refused repeat again:\n%s", balance.text)
	}

	// A later repeat without a refusal brings the advice back.
	s := newSession(5)
	_, _, _ = joinTriple(s, context.Background(), "fp", false)
	s.submitted("fp", submitUnknown, "", taskInfo{}, nil)
	_, _, _ = joinTriple(s, context.Background(), "fp", false)
	s.submitted("fp", submitRefused, "", taskInfo{}, nil)
	if got := s.counters(); got.UnknownNoID != 1 {
		t.Errorf("after the refusal: %+v", got)
	}
	_, _, _ = joinTriple(s, context.Background(), "fp", false)
	s.submitted("fp", submitUnknown, "", taskInfo{}, nil)
	if got := s.counters(); got.UnknownNoID != 1 {
		t.Errorf("after a repeat without an answer: %+v", got)
	}
}
