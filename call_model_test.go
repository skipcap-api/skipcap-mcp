package main

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The model test runs every order of events up to a depth on one fingerprint
// with the real enter, wake, submitted, finish and forget, a clock moved by
// hand and no goroutines: a wait is a state of a participant, waking it is an
// event. It does not predict the verdicts; it checks them against predicates
// over the trace of events:
//
//	(a) once a POST of the trace got no answer, a new key goes only to a call
//	    that came with new_task_ok and found no POST under way; a repeat uses
//	    the newest key without an answer within its term; a call that woke
//	    sends only a repeat of its own POST;
//	(b) every participant gets the task_id of the POST it waited for, or of
//	    the task the trace had when it came;
//	(c) no result says charged: false once a POST got no answer or while one
//	    is under way;
//	(d) the entry has a fixed size (TestCallEntryHasAFixedSize);
//
// and the counters against counts of the trace.

type modelKind int

const (
	evCall   modelKind = iota // a new call (v: 0 plain, 1 with new_task_ok, 2 its context already ended)
	evAnswer                  // the answer to the poster's submit (v: 0 a task_id, 1 a refusal 402, 2 none)
	evWake                    // a waiter wakes: its submit ended or its window did
	evWindow                  // the window of a waiter ends
	evTime                    // the clock moves (v: 0 by safeRepeat less a tick, 1 by a tick)
	evPoll                    // an answer of get_result for a task (v: 0 completed and charged, 1 failed without billing, 2 404)
	evLate                    // a task that failed without billing is charged, by its task_id
)

type modelEvent struct {
	kind   modelKind
	p, v   int
	task   string
	poller int
}

func (e modelEvent) String() string {
	names := []string{"call", "answer", "wake", "window", "time", "poll", "late"}
	return fmt.Sprintf("%s(p%d,%d%s)", names[e.kind], e.p, e.v, e.task)
}

const (
	pIdle = iota
	pWaiting
	pPosting
)

const (
	outPending = iota
	outCreated
	outRefused
	outLost
)

// tracePost is one POST of the trace.
type tracePost struct {
	key     string
	outcome int
	taskID  string
	request string // the request id of its refusal
}

type traceTask struct {
	endedAt   time.Time // first terminal answer or 404
	terminal  int       // -1 none yet, 0 completed and charged, 1 failed without billing
	counted   bool
	forgotten bool
	late      bool
	notFound  bool // a 404 came: the API answers nothing more for it
}

type modelParticipant struct {
	state   int
	ok      bool
	ended   bool
	c       *call
	j       *joiner
	awaited int // the POST it waits for
	woke    bool
}

type modelWorld struct {
	t       *testing.T
	trace   []modelEvent
	now     time.Time
	reads   int
	s       *session
	limit   int
	ps      []*modelParticipant
	times   int
	focused bool

	posts     []*tracePost
	firstSent map[string]time.Time
	tasks     map[string]*traceTask
	taskOrder []string
	polls     map[string]int
	reads2    map[string][2]func()
	last      verdict // the newest verdict that ended a call
	done      int
	failed    int
	charged   int
}

func newModelWorld(t *testing.T, participants, limit int) *modelWorld {
	w := &modelWorld{t: t, now: time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC), limit: limit,
		firstSent: map[string]time.Time{}, tasks: map[string]*traceTask{}, polls: map[string]int{}, reads2: map[string][2]func(){}}
	w.s = newSession(limit)
	// The first reading of an event gets now, later ones a later time: a
	// transition that read the clock twice would see the time move.
	w.s.now = func() time.Time { return w.read() }
	for range participants {
		w.ps = append(w.ps, &modelParticipant{})
	}
	return w
}

func (w *modelWorld) read() time.Time {
	w.reads++
	if w.reads == 1 {
		return w.now
	}
	return w.now.Add(2 * time.Nanosecond)
}

func (w *modelWorld) fail(msg string) {
	w.t.Helper()
	parts := make([]string, len(w.trace))
	for i, e := range w.trace {
		parts[i] = e.String()
	}
	w.t.Fatalf("after [%s]: %s", strings.Join(parts, " "), msg)
}

// --- what the trace says ---

func (w *modelWorld) pending() int {
	if n := len(w.posts); n > 0 && w.posts[n-1].outcome == outPending {
		return n - 1
	}
	return -1
}

func (w *modelWorld) keyPosts(key string) []*tracePost {
	var out []*tracePost
	for _, p := range w.posts {
		if p.key == key {
			out = append(out, p)
		}
	}
	return out
}

// unknownKey: a POST with it got no answer and none got the task_id.
func (w *modelWorld) unknownKey(key string) bool {
	lost := false
	for _, p := range w.keyPosts(key) {
		switch p.outcome {
		case outCreated:
			return false
		case outLost:
			lost = true
		}
	}
	return lost
}

// sticky: a POST of the trace got no answer.
func (w *modelWorld) sticky() bool {
	for _, p := range w.posts {
		if p.outcome == outLost {
			return true
		}
	}
	return false
}

func (w *modelWorld) lastCreated() int {
	for i := len(w.posts) - 1; i >= 0; i-- {
		if w.posts[i].outcome == outCreated {
			return i
		}
	}
	return -1
}

// keysAfter are the keys first sent after POST i, in order.
func (w *modelWorld) keysAfter(i int) []string {
	var out []string
	for n, p := range w.posts {
		if n > i && !slices.Contains(out, p.key) && !w.sentBefore(p.key, i+1) {
			out = append(out, p.key)
		}
	}
	return out
}

func (w *modelWorld) sentBefore(key string, n int) bool {
	for _, p := range w.posts[:n] {
		if p.key == key {
			return true
		}
	}
	return false
}

func (w *modelWorld) liveTask() bool {
	last := w.lastCreated()
	return last >= 0 && w.tasks[w.posts[last].taskID].endedAt.IsZero()
}

// --- events ---

func (w *modelWorld) enabled() []modelEvent {
	var out []modelEvent
	called := false
	for i, p := range w.ps {
		switch p.state {
		case pIdle:
			// Idle participants carry nothing, so one of them stands for all.
			if !called {
				called = true
				out = append(out, modelEvent{kind: evCall, p: i}, modelEvent{kind: evCall, p: i, v: 1})
				if !w.focused {
					out = append(out, modelEvent{kind: evCall, p: i, v: 2})
				}
			}
		case pPosting:
			out = append(out, modelEvent{kind: evAnswer, p: i}, modelEvent{kind: evAnswer, p: i, v: 1}, modelEvent{kind: evAnswer, p: i, v: 2})
		case pWaiting:
			if p.ended || w.posts[p.awaited].outcome != outPending {
				out = append(out, modelEvent{kind: evWake, p: i})
			}
			if !p.ended {
				out = append(out, modelEvent{kind: evWindow, p: i})
			}
		}
	}
	if w.times < 3 {
		out = append(out, modelEvent{kind: evTime}, modelEvent{kind: evTime, v: 1})
	}
	for _, id := range w.taskOrder {
		t := w.tasks[id]
		for poller := range 2 {
			if w.polls[id]&(1<<poller) != 0 || w.focused && poller == 1 {
				continue
			}
			for v := range 3 {
				if v < 2 && t.terminal >= 0 && v != t.terminal || w.focused && v == 2 {
					continue // the API gives one terminal answer per task
				}
				out = append(out, modelEvent{kind: evPoll, task: id, poller: poller, v: v})
			}
		}
		if t.terminal == 1 && t.counted && !t.late && !t.notFound && !w.focused {
			out = append(out, modelEvent{kind: evLate, task: id})
		}
	}
	return out
}

func (w *modelWorld) apply(e modelEvent) {
	w.t.Helper()
	w.trace = append(w.trace, e)
	w.reads = 0
	switch e.kind {
	case evCall:
		p := w.ps[e.p]
		*p = modelParticipant{ok: e.v == 1, awaited: -1}
		now := w.read()
		w.s.mu.Lock()
		c, j, v := w.s.enter("fp", p.ok, e.v == 2, now)
		w.s.mu.Unlock()
		p.c, p.j = c, j
		if want := w.knownTask(); want != "" && !p.ok && e.v != 2 && v.taskID != want {
			w.fail(fmt.Sprintf("a plain call did not get the known task %s: %+v", want, v))
		}
		w.verdict(p, v, now)
	case evAnswer:
		w.answer(w.ps[e.p], e.v)
	case evWake:
		p := w.ps[e.p]
		p.woke = true
		now := w.read()
		w.s.mu.Lock()
		v := w.s.wake(p.c, p.j, p.ended, now)
		w.s.mu.Unlock()
		w.verdict(p, v, now)
	case evWindow:
		w.ps[e.p].ended = true
	case evTime:
		w.times++
		if e.v == 0 {
			w.now = w.now.Add(safeRepeat - time.Nanosecond)
		} else {
			w.now = w.now.Add(time.Nanosecond)
		}
	case evPoll:
		w.poll(e)
	case evLate:
		w.s.finish(e.task, false, boolPtr(true))
		w.s.finish(e.task, false, boolPtr(true)) // seen twice, counted once
		w.tasks[e.task].late = true
		w.charged++
	}
	w.reads = 0
	w.checkCounters()
}

func (w *modelWorld) poll(e modelEvent) {
	w.polls[e.task] |= 1 << e.poller
	t := w.tasks[e.task]
	switch e.v {
	case 0:
		w.s.finish(e.task, true, boolPtr(true))
	case 1:
		w.s.finish(e.task, false, nil)
		// A failed task may also come with billing charged: false; what the
		// result would say then is checked by (c).
		w.checkCharged(sayError(w.s, "fp", &toolError{Code: "solver_error", Message: "failed."}, e.task, boolPtr(false)))
	case 2:
		w.s.forget(e.task)
	}
	w.reads2[e.task][e.poller]()
	if t.endedAt.IsZero() {
		t.endedAt = w.now
	}
	if e.v == 2 {
		t.notFound = true
		if !t.counted {
			t.forgotten = true
		}
		return
	}
	t.terminal, t.forgotten = e.v, false
	if !t.counted {
		t.counted = true
		if e.v == 0 {
			w.done++
			w.charged++
		} else {
			w.failed++
		}
	}
}

// --- checks ---

func (w *modelWorld) verdict(p *modelParticipant, v verdict, now time.Time) {
	w.t.Helper()
	if v.wait != nil {
		if p.woke || w.pending() < 0 {
			w.fail(fmt.Sprintf("a wait with no submit to wait for, or after waking: %+v", v))
		}
		p.awaited, p.state = w.pending(), pWaiting
		return
	}
	if p.c != nil {
		p.c.waiters--
	}
	switch {
	case v.key != "":
		w.post(p, v, now)
		p.state = pPosting
		return
	case v.taskID != "":
		w.checkTask(p, v)
	default:
		w.checkProblem(p, v)
	}
	w.last = v
	p.state = pIdle
}

// checkTask is (b).
func (w *modelWorld) checkTask(p *modelParticipant, v verdict) {
	w.t.Helper()
	want := ""
	if p.woke {
		own := w.posts[p.awaited]
		if own.outcome != outCreated {
			w.fail(fmt.Sprintf("a waiter got task %s, its submit did not name one", v.taskID))
		}
		want = own.taskID
	} else if last := w.lastCreated(); last >= 0 {
		want = w.posts[last].taskID
	}
	if v.taskID != want || v.ended != !w.tasks[want].endedAt.IsZero() {
		w.fail(fmt.Sprintf("got task %s ended %t, want %s", v.taskID, v.ended, want))
	}
}

// knownTask: the task a plain call that came now must get, or "": the newest
// task, while it is not over or after a POST without an answer, when no
// POST is under way and none without an answer came after it.
func (w *modelWorld) knownTask() string {
	last := w.lastCreated()
	if last < 0 || w.pending() >= 0 {
		return ""
	}
	for _, q := range w.posts[last+1:] {
		if q.outcome == outLost {
			return ""
		}
	}
	if id := w.posts[last].taskID; w.tasks[id].endedAt.IsZero() || w.sticky() {
		return id
	}
	return ""
}

func (w *modelWorld) checkProblem(p *modelParticipant, v verdict) {
	w.t.Helper()
	pr := v.problem
	if pr == nil {
		w.fail("an empty verdict")
	}
	if p.woke {
		own := w.posts[p.awaited]
		switch {
		case own.outcome == outCreated:
			w.fail(fmt.Sprintf("a waiter lost the task of its submit: %s", pr.Code))
		case own.outcome == outRefused && pr.RequestID != own.request:
			w.fail(fmt.Sprintf("a waiter got the refusal %q, its submit was refused as %q", pr.RequestID, own.request))
		case own.outcome == outLost:
			// A refusal while it waited is what it gets (§4, order 3).
			latest := ""
			for _, q := range w.posts[p.awaited:] {
				if q.outcome == outRefused {
					latest = q.request
				}
			}
			if latest != "" && pr.RequestID != latest {
				w.fail(fmt.Sprintf("a waiter got %s %q, a refusal %q came while it waited", pr.Code, pr.RequestID, latest))
			}
		}
	}
	w.checkCharged(sayError(w.s, "fp", pr, "", boolPtr(false)))
}

// checkCharged is (d).
func (w *modelWorld) checkCharged(res *mcp.CallToolResult) {
	w.t.Helper()
	text := res.Content[0].(*mcp.TextContent).Text
	data, _ := json.Marshal(res.StructuredContent)
	said := strings.Contains(text, "charged: false") || strings.Contains(string(data), `"charged":false`)
	if said && (w.sticky() || w.pending() >= 0) {
		w.fail(fmt.Sprintf("charged: false after a POST without an answer or while one is under way:\n%s", text))
	}
}

// post is (a) and (c).
func (w *modelWorld) post(p *modelParticipant, v verdict, now time.Time) {
	w.t.Helper()
	if w.pending() >= 0 {
		w.fail("a second submit while one is under way")
	}
	if p.ended {
		w.fail("a call whose window ended submits")
	}
	if !v.until.Equal(w.firstSentOr(v.key, now).Add(safeRepeat)) {
		w.fail(fmt.Sprintf("the HTTP repeats may run until %s", v.until))
	}
	if p.woke {
		own := w.posts[p.awaited]
		if own.key != v.key || own.outcome != outLost || p.awaited != len(w.posts)-1 {
			w.fail("a waiter submits, not as a repeat of its own submit without an answer")
		}
		for _, q := range w.posts[p.awaited:] {
			if q.outcome == outRefused {
				w.fail("a waiter submits after a refusal")
			}
		}
	}
	newest := ""
	if n := len(w.posts); n > 0 {
		newest = w.posts[n-1].key
	}
	newestOpen := newest != "" && w.unknownKey(newest) && now.Sub(w.firstSent[newest]) < safeRepeat
	if _, known := w.firstSent[v.key]; known {
		if v.key != newest || !newestOpen {
			w.fail(fmt.Sprintf("a repeat with key %s that is not the newest key without an answer in its term", v.key))
		}
	} else {
		switch {
		case p.woke:
			w.fail("a waiter got a new key")
		case w.liveTask():
			w.fail("a new key while the task is not over")
		case newestOpen:
			w.fail(fmt.Sprintf("a new key while %s may still be repeated", newest))
		case w.sticky() && !p.ok:
			w.fail("a new key without new_task_ok after a POST without an answer")
		}
		w.firstSent[v.key] = now
	}
	w.posts = append(w.posts, &tracePost{key: v.key})
}

func (w *modelWorld) firstSentOr(key string, now time.Time) time.Time {
	if t, ok := w.firstSent[key]; ok {
		return t
	}
	return now
}

func (w *modelWorld) answer(p *modelParticipant, v int) {
	w.t.Helper()
	p.state = pIdle
	post := w.posts[w.pending()]
	var refusal *toolError
	outcome := submitCreated
	switch v {
	case 0:
		post.outcome, post.taskID = outCreated, fmt.Sprint("task-", len(w.taskOrder)+1)
		w.tasks[post.taskID] = &traceTask{terminal: -1}
		// Two reads of its result start now and end with their answers.
		w.reads2[post.taskID] = [2]func(){w.s.startRead(post.taskID), w.s.startRead(post.taskID)}
		w.taskOrder = append(w.taskOrder, post.taskID)
	case 1:
		post.outcome, post.request = outRefused, fmt.Sprint("req-", len(w.posts))
		refusal = apiError("insufficient_balance", errorContext{})
		refusal.RequestID = post.request
		outcome = submitRefused
	case 2:
		post.outcome = outLost
		outcome = submitUnknown
	}
	counted := w.s.submitted("fp", outcome, post.taskID, taskInfo{}, refusal)
	if counted == submitRefused {
		w.checkCharged(sayError(w.s, "fp", refusal, "", boolPtr(false)))
	}
	if v == 1 && (counted == submitRefused) == w.sticky() {
		w.fail(fmt.Sprintf("a refusal counted as %d after a POST without an answer: %t", counted, w.sticky()))
	}
}

func (w *modelWorld) checkCounters() {
	w.t.Helper()
	c := w.s.counters()
	sent, uncertain, pending := 0, 0, 0
	for _, p := range w.posts {
		if p.outcome == outCreated {
			sent++
		}
	}
	for key := range w.firstSent {
		if w.unknownKey(key) {
			uncertain++
		}
	}
	if i := w.pending(); i >= 0 && !w.lostBeforeIndex(w.posts[i].key, i) {
		pending++
	}
	var open []string
	for _, id := range w.taskOrder {
		if t := w.tasks[id]; t.endedAt.IsZero() {
			open = append(open, id)
		}
	}
	// The bound on entries bounds the tasks under way: each keeps its entry.
	for id, info := range w.s.tasks {
		if e := w.s.calls[info.fingerprint]; e == nil || e.taskID != id {
			w.fail(fmt.Sprintf("task %s under way without its entry", id))
		}
	}
	tasks := c.UnknownTasks
	bad := c.Sent != sent || c.Completed != w.done || c.Failed != w.failed || c.Charged != w.charged ||
		c.UnknownNoID != uncertain || c.Unknown != sent-w.done-w.failed+uncertain || !slices.Equal(tasks, open)
	if w.limit > 0 && (c.Left == nil || *c.Left != max(0, w.limit-sent-pending-uncertain)) {
		bad = true
	}
	if bad {
		w.fail(fmt.Sprintf("counters %+v, want sent %d done %d failed %d charged %d uncertain %d pending %d tasks %v",
			c, sent, w.done, w.failed, w.charged, uncertain, pending, open))
	}
}

func (w *modelWorld) lostBeforeIndex(key string, n int) bool {
	for _, p := range w.posts[:n] {
		if p.key == key && p.outcome == outLost {
			return true
		}
	}
	return false
}

// --- runs ---

type modelRun struct {
	participants, limit, depth int
	focused                    bool
}

func exploreModel(t *testing.T, run modelRun, prefix []modelEvent) int {
	w := newModelWorld(t, run.participants, run.limit)
	w.focused = run.focused
	for _, e := range prefix {
		w.apply(e)
	}
	if len(prefix) == run.depth {
		return 1
	}
	n := 0
	for _, e := range w.enabled() {
		n += exploreModel(t, run, append(slices.Clone(prefix), e))
	}
	return n
}

func TestCallModel(t *testing.T) {
	for _, run := range []modelRun{
		{2, 0, 7, false}, {2, 1, 7, false}, {2, 2, 6, false}, {3, 0, 6, false}, {3, 1, 5, false},
		{2, 0, 9, true}, {3, 0, 8, true},
	} {
		t.Run(fmt.Sprintf("p%d_limit%d_depth%d_focused%t", run.participants, run.limit, run.depth, run.focused), func(t *testing.T) {
			t.Logf("%d orders", exploreModel(t, run, nil))
		})
	}
}

// replay runs a fixed trace with all checks and returns the world.
func replay(t *testing.T, participants int, events ...modelEvent) *modelWorld {
	t.Helper()
	w := newModelWorld(t, participants, 0)
	for _, e := range events {
		w.apply(e)
	}
	return w
}

func evc(p, v int) modelEvent { return modelEvent{kind: evCall, p: p, v: v} }
func eva(p, v int) modelEvent { return modelEvent{kind: evAnswer, p: p, v: v} }
func evw(p int) modelEvent    { return modelEvent{kind: evWake, p: p} }
func ended(task string) modelEvent {
	return modelEvent{kind: evPoll, task: task}
}

var (
	termLess = modelEvent{kind: evTime}
	tick     = modelEvent{kind: evTime, v: 1}
)

// A confirmed waiter gets the replacement it waited for, not a second one.
func TestTraceConfirmedWaiterGetsTheReplacement(t *testing.T) {
	w := replay(t, 2, evc(0, 0), eva(0, 2), termLess, tick, evc(0, 1), evc(1, 1), eva(0, 0), ended("task-1"), evw(1))
	if len(w.firstSent) != 2 || w.ps[1].state != pIdle {
		t.Fatalf("keys %d", len(w.firstSent))
	}
}

// Finding 2: a refusal of a confirmed new task keeps the ended task and its
// term; and a refusal never says charged: false while the first key is unknown.
func TestTraceRefusedNewTaskKeepsTheEndedTask(t *testing.T) {
	w := replay(t, 1, evc(0, 0), eva(0, 2), evc(0, 0), eva(0, 0), ended("task-1"), evc(0, 1), eva(0, 1), evc(0, 0))
	if len(w.firstSent) != 2 || len(w.posts) != 3 {
		t.Fatalf("posts %d", len(w.posts))
	}
	replay(t, 1, evc(0, 0), eva(0, 2), termLess, tick, evc(0, 1), eva(0, 0), ended("task-1"), evc(0, 1), eva(0, 1))
}

// Finding 3: a waiter of a repeat that named task A gets A, even after a
// confirmed call started a new key in the same entry.
func TestTraceWaiterKeepsTheTaskOfItsSubmit(t *testing.T) {
	replay(t, 2, evc(0, 0), eva(0, 2), evc(0, 0), evc(1, 0), eva(0, 0), ended("task-1"), evc(0, 1), evw(1))
}

// After a recovered K1 and a confirmed K2 that both ended, a plain call gets
// the newest task and sends nothing.
func TestTraceOldHintAfterAReplacementSendsNothing(t *testing.T) {
	w := replay(t, 1, evc(0, 0), eva(0, 2), evc(0, 0), eva(0, 0), ended("task-1"), evc(0, 1), eva(0, 0), ended("task-2"), evc(0, 0))
	if len(w.firstSent) != 2 || len(w.posts) != 3 {
		t.Fatalf("keys %d, posts %d", len(w.firstSent), len(w.posts))
	}
}

// Finding 2: a waiter of a lost K1 gets the refusal of K2 that came while it
// waited without charged: false, also after K3 went out without an answer.
func TestTraceStoredRefusalIsSaidNow(t *testing.T) {
	replay(t, 2, evc(0, 0), evc(1, 0), eva(0, 2), evc(0, 0), eva(0, 0), ended("task-1"),
		evc(0, 1), eva(0, 1), evc(0, 1), eva(0, 2), evw(1))
}

// (d): the entry keeps no list of its submits, so it does not grow.
func TestCallEntryHasAFixedSize(t *testing.T) {
	for _, rt := range []reflect.Type{reflect.TypeFor[call](), reflect.TypeFor[send]()} {
		for i := range rt.NumField() {
			if k := rt.Field(i).Type.Kind(); k == reflect.Slice || k == reflect.Map {
				t.Errorf("%s.%s is a %s", rt.Name(), rt.Field(i).Name, k)
			}
		}
	}
	// Many refused confirmed calls on a lost CAPTCHA leave one entry of one size.
	w := newModelWorld(t, 1, 0)
	for _, e := range []modelEvent{evc(0, 0), eva(0, 2), termLess, tick} {
		w.apply(e)
	}
	for range 50 {
		w.apply(evc(0, 1))
		w.apply(eva(0, 1))
	}
	if len(w.s.calls) != 1 {
		t.Fatalf("%d entries", len(w.s.calls))
	}
}

// A lost answer, then a 402 for its repeat, then a plain call: the only POST
// it makes is with the same key, so no second task.
func TestTraceRepeatAfterARefusalKeepsTheKey(t *testing.T) {
	w := replay(t, 1, evc(0, 0), eva(0, 2), evc(0, 0), eva(0, 1), evc(0, 0))
	if len(w.firstSent) != 1 || len(w.posts) != 3 || w.posts[2].key != w.posts[0].key {
		t.Fatalf("keys %d, posts %d", len(w.firstSent), len(w.posts))
	}
}

// Finding 4: the plain call after a recovered K1 and a confirmed K2 gets K2.
func TestTraceOldHintGetsTheNewestTask(t *testing.T) {
	w := replay(t, 1, evc(0, 0), eva(0, 2), evc(0, 0), eva(0, 0), ended("task-1"), evc(0, 1), eva(0, 0), ended("task-2"), evc(0, 0))
	if w.last.taskID != "task-2" || !w.last.ended {
		t.Fatalf("got %+v", w.last)
	}
}

// Finding 3: tasks that ended with a final charged: false leave nothing open.
func TestFreeTasksLeaveNothingOpen(t *testing.T) {
	s := newSession(0)
	for i := range 1000 {
		fp, id := fmt.Sprint("fp", i), fmt.Sprint("t", i)
		_, _, _ = joinTriple(s, context.Background(), fp, false)
		s.submitted(fp, submitCreated, id, taskInfo{}, nil)
		if i%2 == 0 {
			s.finish(id, false, boolPtr(false))
		} else {
			s.finish(id, false, nil)
			s.finish(id, false, boolPtr(false)) // decided later
		}
	}
	if s.chargeOpen.len() != 0 || s.counters().Charged != 0 {
		t.Fatalf("%d open, %+v", s.chargeOpen.len(), s.counters())
	}
}

// Finding 2: a failed task with charged: false says no charged while an
// earlier send of the same CAPTCHA got no answer.
func TestFailedTaskAfterALostSendSaysNoCharged(t *testing.T) {
	w := replay(t, 1, evc(0, 0), eva(0, 2), termLess, tick, evc(0, 1), eva(0, 0))
	res := sayError(w.s, "fp", &toolError{Code: "solver_error", Message: "failed."}, "task-1", boolPtr(false))
	text := res.Content[0].(*mcp.TextContent).Text
	if strings.Contains(text, "charged:") || !strings.Contains(text, "got no answer") {
		t.Fatal(text)
	}
}
