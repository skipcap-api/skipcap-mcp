package main

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// Sol review 11, finding 1. Go cannot build a time whose calendar moved and
// whose monotonic reading did not, so the test pins both halves: the session
// keeps the first send of a key without a monotonic reading, and a calendar
// past the term stops every send of that key.
func TestKeyAgeRunsOnTheCalendar(t *testing.T) {
	s := newSession(0)
	lostFirstSend(s) // the real clock, with its monotonic reading
	c := s.calls["fp"]
	if c.lostSent != c.lostSent.Round(0) {
		t.Fatal("the first send keeps the monotonic reading")
	}
	_, _, _ = joinTriple(s, context.Background(), "fp", false) // a repeat within the term
	if until := s.join(context.Background(), "other", false).until; until != until.Round(0) {
		t.Fatal("the term of a key keeps the monotonic reading")
	}

	// A call that waits on the repeat wakes after the calendar has passed the term.
	now := c.lostSent
	var mu sync.Mutex
	s.now = func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	got := make(chan verdict, 1)
	go func() { got <- s.join(context.Background(), "fp", false) }()
	waitForWaiter(t, s, "fp")
	mu.Lock()
	now = now.Add(25 * time.Hour)
	mu.Unlock()
	s.submitted("fp", submitUnknown, "", taskInfo{}, nil)
	if v := <-got; v.key != "" || v.problem == nil || v.problem.Code != codeRepeatMayCharge {
		t.Fatalf("the waiter: %+v", v)
	}
	// A call that comes now.
	if v := s.join(context.Background(), "fp", false); v.key != "" || v.problem == nil || v.problem.Code != codeRepeatMayCharge {
		t.Fatalf("a new call: %+v", v)
	}
}

// The term is checked again before each HTTP attempt of a submit: the deadline
// of its context would not see a sleep.
func TestNoHTTPRepeatOfAKeyPastItsTerm(t *testing.T) {
	now := time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	old := clock
	clock = func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	t.Cleanup(func() { clock = old })

	api := newFakeAPI(t)
	api.dropAnswers = 1000
	cfg := testConfig(api)
	cfg.window = 3 * time.Second
	c := connect(t, cfg, nil)
	c.call("skipcap_solve", turnstileArgs) // every answer is lost
	api.mu.Lock()
	api.dropAnswers = 0
	before := api.submitCalls
	// The API cannot keep the key now and asks to try again; meanwhile the
	// computer slept for a day.
	api.submitReply = func(w http.ResponseWriter) {
		mu.Lock()
		now = now.Add(25 * time.Hour)
		mu.Unlock()
		apiErrorReply(503, "idempotency_unavailable", 0)(w)
	}
	api.mu.Unlock()
	res := c.call("skipcap_solve", turnstileArgs)
	if res.errorCode() != codeRepeatMayCharge || strings.Contains(res.structuredJSON(), `"charged"`) {
		t.Fatalf("%s\n%s", res.text, res.structuredJSON())
	}
	if res := c.call("skipcap_solve", turnstileArgs); res.errorCode() != codeRepeatMayCharge {
		t.Fatalf("the next call: %s", res.text)
	}
	api.mu.Lock()
	defer api.mu.Unlock()
	if sent := api.submitCalls - before; sent != 1 {
		t.Fatalf("%d POSTs with the key after its term began to end, want 1", sent)
	}
}

// Finding 2: with SKIPCAP_MAX_TASKS=0, abandoned tasks stop at maxTracked;
// a read result or a final 404 frees a place; a known task is still given.
func TestAbandonedTasksStayBounded(t *testing.T) {
	s := newSession(0)
	var ids []string
	refused := 0
	for i := range 5000 {
		fp, id := fmt.Sprint("fp", i), fmt.Sprintf("t%04d", i)
		v := s.join(context.Background(), fp, false)
		if v.key == "" {
			if v.problem == nil || v.problem.Code != codeTooManyUnread || v.problem.unknownCharge {
				t.Fatalf("send %d: %+v", i+1, v)
			}
			refused++
			continue
		}
		s.submitted(fp, submitCreated, id, taskInfo{}, nil)
		ids = append(ids, id)
	}
	if len(ids) != maxTracked || len(s.tasks) > maxTracked || len(s.calls) > maxTracked {
		t.Fatalf("%d sent, %d tasks, %d entries", len(ids), len(s.tasks), len(s.calls))
	}
	if v := s.join(context.Background(), "fp7", false); v.taskID != "t0007" {
		t.Fatalf("a known task at the bound: %+v", v)
	}
	counted := s.counters()
	sort.Strings(ids)
	if !slices.Equal(counted.UnknownTasks, ids[:maxListedTasks]) || counted.Unknown != maxTracked {
		t.Fatalf("the balance lists %v of %d", counted.UnknownTasks, counted.Unknown)
	}
	s.finish("t0001", true, boolPtr(true))
	if v := s.join(context.Background(), "new-1", false); v.key == "" {
		t.Fatalf("a read result frees no place: %+v", v)
	}
	s.submitted("new-1", submitCreated, "n1", taskInfo{}, nil)
	end := s.startRead("t0002")
	s.forget("t0002")
	end()
	if v := s.join(context.Background(), "new-2", false); v.key == "" {
		t.Fatalf("a final 404 frees no place: %+v", v)
	}
}

// Entries kept by a lost send count too: they live to the end of the session.
func TestLostEntriesStayBounded(t *testing.T) {
	s := newSession(0)
	for i := range maxTracked {
		fp := fmt.Sprint("fp", i)
		_, _, _ = joinTriple(s, context.Background(), fp, false)
		s.submitted(fp, submitUnknown, "", taskInfo{}, nil)
	}
	v := s.join(context.Background(), "one-more", false)
	if v.key != "" || v.problem == nil || v.problem.Code != codeTooManyUnread {
		t.Fatalf("%+v", v)
	}
	// A repeat with the known key is not a new entry and still goes.
	if v := s.join(context.Background(), "fp3", false); v.key == "" {
		t.Fatalf("the repeat of a lost send: %+v", v)
	}
}
