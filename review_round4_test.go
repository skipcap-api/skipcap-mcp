package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// lostFirstSend leaves the entry fp with a first send that got no answer.
func lostFirstSend(s *session) {
	_, _, _ = joinTriple(s, context.Background(), "fp", false)
	s.submitted("fp", submitUnknown, "", taskInfo{}, nil)
}

// A waits for a repeat that is refused; a new call B repeats again and is
// refused too. A gets the refusal of the send it waited for, never a key, in
// whichever order A wakes.
func TestARefusalOfALaterSendDoesNotFreeTheWaiter(t *testing.T) {
	for range 50 {
		s := newSession(10)
		lostFirstSend(s)
		if _, key, _ := joinTriple(s, context.Background(), "fp", false); key == "" {
			t.Fatal("no repeat")
		}
		got := make(chan *toolError, 1)
		keys := make(chan string, 1)
		go func() {
			_, key, problem := joinTriple(s, context.Background(), "fp", false)
			keys <- key
			got <- problem
		}()
		waitForWaiter(t, s, "fp")
		refusal := apiError("insufficient_balance", errorContext{})
		s.submitted("fp", submitRefused, "", taskInfo{}, refusal)
		if _, key, _ := joinTriple(s, context.Background(), "fp", false); key != "" {
			s.submitted("fp", submitRefused, "", taskInfo{}, refusal)
		}
		if key := <-keys; key != "" {
			t.Fatalf("the waiter got a key for one more send")
		}
		if problem := <-got; problem == nil || problem.Next != nextLostAnswer {
			t.Fatalf("%+v", problem)
		}
	}
}

// The window of a waiter ends just as the send it waited for is refused: the
// refusal goes back, not cancelled or busy, for a first send and for a repeat.
func TestARefusalAtTheDeadlineIsNotCancelled(t *testing.T) {
	for _, repeat := range []bool{false, true} {
		for range 50 {
			s := newSession(10)
			if repeat {
				lostFirstSend(s)
			}
			_, _, _ = joinTriple(s, context.Background(), "fp", false)
			ctx, cancel := context.WithCancel(context.Background())
			got := make(chan *toolError, 1)
			go func() {
				_, _, problem := joinTriple(s, ctx, "fp", false)
				got <- problem
			}()
			waitForWaiter(t, s, "fp")
			// Both events are ready by the time the waiter holds the lock again.
			s.submitted("fp", submitRefused, "", taskInfo{}, apiError("insufficient_balance", errorContext{}))
			cancel()
			problem := <-got
			if problem == nil || problem.Code != "insufficient_balance" {
				t.Fatalf("repeat %t: %+v", repeat, problem)
			}
			if repeat != (problem.Next == nextLostAnswer) {
				t.Fatalf("repeat %t: next %q", repeat, problem.Next)
			}
		}
	}
}

// expiredCall leaves the entry fp with a first send without an answer from
// longer ago than a repeat is safe.
func expiredCall(t *testing.T) *session {
	t.Helper()
	now := time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)
	s := newSession(10)
	s.now = func() time.Time { return now }
	lostFirstSend(s)
	if c := s.counters(); c.UnknownNoID != 1 {
		t.Fatalf("within the term: %+v", c)
	}
	now = now.Add(safeRepeat)
	return s
}

func TestNoRepeatOnceTheKeyMayBeForgotten(t *testing.T) {
	s := expiredCall(t)
	// No call sends again on its own, the first one or any later one.
	for range 3 {
		_, key, problem := joinTriple(s, context.Background(), "fp", false)
		if key != "" || problem == nil || problem.Code != codeRepeatMayCharge || problem.Action != actionStop {
			t.Fatalf("after the term: key %q, %+v", key, problem)
		}
	}
	if c := s.counters(); c.Unknown != 1 || c.UnknownNoID != 1 {
		t.Errorf("the lost send is no longer counted: %+v", c)
	}
	old := s.calls["fp"].lostKey
	_, fresh, problem := joinTriple(s, context.Background(), "fp", true)
	if problem != nil || fresh == "" || fresh == old {
		t.Fatalf("the confirmed call: %q, %+v", fresh, problem)
	}
	s.submitted("fp", submitCreated, "t1", taskInfo{}, nil)
	// The first send stays unknown, but no hint offers one more new task for it.
	if c := s.counters(); c.Unknown != 2 || c.UnknownNoID != 1 || c.Sent != 1 {
		t.Errorf("after the new task: %+v", c)
	}
}

// Calls of the same CAPTCHA at once after the term: without a confirmation
// none sends; with one, exactly one does, the others wait for it.
func TestCallsAtOnceAfterTheTermSendOnlyOnConfirmation(t *testing.T) {
	for range 50 {
		s := expiredCall(t)
		keys := make(chan string, 8)
		run := func(newTaskOK bool, n int) {
			done := make(chan struct{})
			for range n {
				go func() {
					ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
					defer cancel()
					_, key, _ := joinTriple(s, ctx, "fp", newTaskOK)
					keys <- key
					done <- struct{}{}
				}()
			}
			for range n {
				<-done
			}
		}
		run(false, 4)
		for range 4 {
			if key := <-keys; key != "" {
				t.Fatal("a call without a confirmation got a key")
			}
		}
		run(true, 2)
		got := 0
		for range 2 {
			if <-keys != "" {
				got++
			}
		}
		if got != 1 {
			t.Fatalf("%d confirmed calls got a key", got)
		}
	}
}

func TestConfirmationIsNotAValueOfTheCaptcha(t *testing.T) {
	args := solveArgs{Type: "turnstile", SiteKey: "k", PageURL: "https://a.example/"}
	confirmed := args
	confirmed.NewTaskOK = true
	if fingerprint(args, nil) != fingerprint(confirmed, nil) {
		t.Fatal("new_task_ok changes the fingerprint")
	}
	api := newFakeAPI(t)
	api.nextState = completedBody("TASK", "tok", true)
	c := connect(t, testConfig(api), nil)
	res := c.call("skipcap_solve", `{"type":"turnstile","site_key":"0x4AAAAAAADnPIDROrmt1Wwj","page_url":"https://shop.example.com/login","new_task_ok":true}`)
	if res.isError || api.submitCount() != 1 {
		t.Fatalf("%+v, %d tasks", res, api.submitCount())
	}
}

// A confirmed call W waits on a repeat that ends without an answer after the
// term, while another confirmed call X comes: only X, the call that came,
// gets a new key; a waiter never does (server-behavior.md §4, rule 4).
func TestOneConfirmationOneNewTask(t *testing.T) {
	for range 50 {
		s := newSession(10)
		now := time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)
		var clock sync.Mutex
		s.now = func() time.Time { clock.Lock(); defer clock.Unlock(); return now }
		lostFirstSend(s)
		_, _, _ = joinTriple(s, context.Background(), "fp", false) // a repeat within the term
		waiter, came := make(chan string, 1), make(chan string, 1)
		go func() {
			_, key, _ := joinTriple(s, context.Background(), "fp", true)
			waiter <- key
		}()
		waitForWaiter(t, s, "fp")
		clock.Lock()
		now = now.Add(safeRepeat)
		clock.Unlock()
		s.submitted("fp", submitUnknown, "", taskInfo{}, nil)
		go func() {
			_, key, _ := joinTriple(s, context.Background(), "fp", true)
			came <- key
		}()
		if key := <-came; key == "" {
			t.Fatal("the confirmed call that came did not send")
		}
		if key := <-waiter; key != "" {
			t.Fatal("the waiter got a key too")
		}
		s.submitted("fp", submitCreated, "task-1", taskInfo{}, nil)
	}
}

// A waits for a repeat that is refused; before A wakes, a later submit names
// the task. A gets the refusal it waited for, not that task.
func TestARefusalGoesBeforeATaskOfALaterSend(t *testing.T) {
	s := newSession(10)
	lostFirstSend(s)
	_, _, _ = joinTriple(s, context.Background(), "fp", false)
	got := make(chan *toolError, 1)
	ids := make(chan string, 1)
	go func() {
		id, _, problem := joinTriple(s, context.Background(), "fp", false)
		ids <- id
		got <- problem
	}()
	waitForWaiter(t, s, "fp")
	// What submitted does for the refused repeat and then for a later created
	// one, under one lock, so the waiter wakes to both.
	s.mu.Lock()
	c := s.calls["fp"]
	d := c.current
	d.outcome, d.refusal = sendRefused, errRefusedAfterLostAnswer(apiError("insufficient_balance", errorContext{}))
	close(d.done)
	c.current, c.refusals = nil, c.refusals+1
	c.sends++ // a later submit named another task
	c.taskID = "task-B"
	s.mu.Unlock()
	if id, problem := <-ids, <-got; id != "" || problem == nil || problem.Code != "insufficient_balance" {
		t.Fatalf("id %q, %+v", id, problem)
	}
}

// Sol review 8: the hint promises no first task and asks for a yes for a new one.
func TestBalanceHintPromisesNoFirstTask(t *testing.T) {
	api := newFakeAPI(t)
	api.dropAnswers = 3
	cfg := testConfig(api)
	cfg.window = 5 * time.Second
	c := connect(t, cfg, nil)
	c.call("skipcap_solve", turnstileArgs)
	text := c.call("skipcap_balance", `{}`).text
	mustContain(t, text, "may have been charged", "creates and charges it if that send never reached SkipCap, but never a second one",
		"one more task for them needs new_task_ok true, after the user has said yes")
	if strings.Contains(text, "returns the task that send created") {
		t.Errorf("the hint promises the first task:\n%s", text)
	}
	if strings.Contains(text, "never charged twice") {
		t.Errorf("the hint still promises no second charge:\n%s", text)
	}
	if strings.Contains(text, "creates no new one") {
		t.Errorf("the hint promises no new task:\n%s", text)
	}
}

func TestUnknownChargeIsNotFalse(t *testing.T) {
	for _, problem := range []*toolError{errSameCallBusy(), errRepeatMayCharge(),
		errRefusedAfterLostAnswer(apiError("insufficient_balance", errorContext{}))} {
		res := sayError(newSession(0), "fp", problem, "", boolPtr(false))
		text := res.Content[0].(*mcp.TextContent).Text
		if strings.Contains(text, "charged") && !strings.Contains(text, "may have been charged") ||
			strings.Contains(string(res.StructuredContent.(json.RawMessage)), `"charged"`) {
			t.Errorf("%s: charged is said:\n%s", problem.Code, text)
		}
	}
	if res := sayError(newSession(0), "fp", errSessionLimit(3), "", boolPtr(false)); !strings.Contains(res.Content[0].(*mcp.TextContent).Text, "charged: false") {
		t.Error("an early error lost charged: false")
	}
}

// A late charge is counted however many tasks ended after it.
func TestLateChargeAfterManyTasks(t *testing.T) {
	s := newSession(0)
	_, _, _ = joinTriple(s, context.Background(), "fp", false)
	s.submitted("fp", submitCreated, "t0", taskInfo{}, nil)
	s.finish("t0", false, nil)
	for i := range maxRecent + 10 {
		fp, id := fmt.Sprint("fp", i+1), fmt.Sprint("t", i+1)
		_, _, _ = joinTriple(s, context.Background(), fp, false)
		s.submitted(fp, submitCreated, id, taskInfo{}, nil)
		s.finish(id, true, boolPtr(false))
	}
	s.finish("t0", false, boolPtr(true))
	s.finish("t0", false, boolPtr(true))
	if c := s.counters(); c.Charged != 1 {
		t.Errorf("the late charge: %+v", c.Charged)
	}
}

func TestLateChargeIsCountedOnce(t *testing.T) {
	s := newSession(10)
	_, _, _ = joinTriple(s, context.Background(), "fp", false)
	s.submitted("fp", submitCreated, "t1", taskInfo{}, nil)
	s.finish("t1", false, nil)
	s.finish("t1", false, boolPtr(true))
	s.finish("t1", false, boolPtr(true))
	if c := s.counters(); c.Charged != 1 || c.Failed != 1 {
		t.Errorf("a late charge: %+v", c)
	}

	_, _, _ = joinTriple(s, context.Background(), "fp2", false)
	s.submitted("fp2", submitCreated, "t2", taskInfo{}, nil)
	s.finish("t2", true, boolPtr(true))
	s.finish("t2", true, boolPtr(true))
	if c := s.counters(); c.Charged != 2 || c.Completed != 1 {
		t.Errorf("a charge seen twice: %+v", c)
	}
	if !strings.Contains(errRepeatMayCharge().Message, "23 hours") {
		t.Error(errRepeatMayCharge().Message)
	}
}

// Sol review 5, finding 2: a refusal of the confirmed new task keeps the need
// for a yes; a later call without new_task_ok sends nothing.
func TestARefusedReplacementStillNeedsAYes(t *testing.T) {
	s := expiredCall(t)
	if _, key, _ := joinTriple(s, context.Background(), "fp", true); key == "" {
		t.Fatal("no new task on the yes")
	}
	refusal := apiError("insufficient_balance", errorContext{})
	if counted := s.submitted("fp", submitRefused, "", taskInfo{}, refusal); counted == submitRefused {
		t.Fatal("the refusal said nothing may have been charged")
	}
	if _, key, problem := joinTriple(s, context.Background(), "fp", false); key != "" || problem == nil || problem.Code != codeRepeatMayCharge {
		t.Fatalf("key %q, %+v", key, problem)
	}
	if c := s.counters(); c.UnknownNoID != 1 {
		t.Errorf("the lost send is no longer counted: %+v", c)
	}
}

// Sol review 6, finding 8: a wrong JSON type is named by the public argument.
func TestATypeErrorNamesTheArgument(t *testing.T) {
	_, problem := parseSolveArgs([]byte(`{"type":"turnstile","new_task_ok":"yes"}`))
	if problem == nil || !strings.Contains(problem.Message, "argument new_task_ok must be a JSON boolean") || strings.Contains(problem.Message, "solveArgs") {
		t.Fatalf("%+v", problem)
	}
}
