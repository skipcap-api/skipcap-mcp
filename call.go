package main

import (
	"context"
	"time"
)

// call is the entry of one CAPTCHA by the fingerprint of its arguments; its
// size does not grow. All of it changes under session.mu, with one reading
// of the calendar clock per transition.
//
// The rule: once a submit of the fingerprint got no answer (lost), the entry
// keeps that mark until the session ends. While it is set, a new key goes
// only to a call that came with new_task_ok and found no submit under way;
// any other call gets the known task, a repeat of the newest key without an
// answer within safeRepeat of its first submit, or repeat_may_charge, and no
// result says charged: false. A call that woke never gets a new key.
type call struct {
	lost    bool  // a submit of it got no answer once; never cleared
	current *send // the submit under way; nil when none is
	sends   int   // submits so far; a waiter sees whether another came after its own

	// The newest key whose submit got no answer, until a task_id comes.
	lostKey  string
	lostSent time.Time

	taskID    string // the newest task the API named
	taskEnded bool
	refused   bool // the newest submit was refused

	refusals    int        // final refusals so far: a waiter that saw a new one does not send
	lastRefusal *toolError // the newest of them
	waiters     int        // calls in join on it; tests wait for them
}

// send is one submit. Its outcome is written once, before done closes; a call
// that waited for it reads it here and not from the entry.
type send struct {
	key       string
	firstSent time.Time // the first submit with this key
	repeat    bool      // an earlier submit with this key got no answer
	n         int       // its number among the submits of the entry
	done      chan struct{}
	outcome   sendOutcome
	taskID    string
	refusal   *toolError
}

type sendOutcome int

const (
	sendPending sendOutcome = iota
	sendCreated
	sendRefused
	sendLost
)

// mayBeCharged: a submit of the entry may have made a paid task nobody has
// seen, so no result for it says charged: false.
func (c *call) mayBeCharged() bool { return c.lost || c.current != nil }

// joiner is one call of skipcap_solve inside join.
type joiner struct {
	fp        string
	newTaskOK bool
	awaited   *send // the submit it waits for
	seen      int   // refusals of the entry when it began to wait
}

// verdict of a step: a task_id, a key to submit with, a problem, or a submit
// to wait for.
type verdict struct {
	taskID, key string
	until       time.Time // the end of the safe term of key: HTTP repeats of its submit stay inside it
	repeat      bool      // an earlier submit with key got no answer
	ended       bool      // taskID has ended already
	problem     *toolError
	wait        *send
}

// join returns the task of the same call when the API has named it. Otherwise
// it reserves a submit and returns its Idempotency-Key; the caller submits and
// then calls submitted. It waits for a submit of the same call under way.
// newTaskOK: the user agreed to a new paid task where the server asks for it.
func (s *session) join(ctx context.Context, fp string, newTaskOK bool) verdict {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, j, v := s.enter(fp, newTaskOK, ctx.Err() != nil, s.wall())
	if c != nil {
		defer func() { c.waiters-- }()
	}
	for v.wait != nil {
		s.mu.Unlock()
		select {
		case <-v.wait.done:
		case <-ctx.Done():
		}
		s.mu.Lock()
		v = s.wake(c, j, ctx.Err() != nil, s.wall())
	}
	return v
}

// enter is the step of a call that has just come; s.mu is held. It returns the
// entry and the joiner when the call waits. ended is checked right before a
// reservation: a submit with an ended context gets no answer and would hold
// the reservation.
func (s *session) enter(fp string, newTaskOK, ended bool, now time.Time) (*call, *joiner, verdict) {
	c := s.calls[fp]
	if ended {
		problem := errCancelled("")
		problem.unknownCharge = c != nil && c.mayBeCharged()
		return nil, nil, verdict{problem: problem}
	}
	switch {
	case c == nil:
		c = &call{}
		v := s.newKey(c, now)
		if v.key != "" {
			s.calls[fp] = c
		}
		return nil, nil, v
	case c.current != nil:
		c.waiters++
		return c, &joiner{fp: fp, newTaskOK: newTaskOK, awaited: c.current, seen: c.refusals}, verdict{wait: c.current}
	case c.taskID != "" && !c.taskEnded:
		return nil, nil, verdict{taskID: c.taskID}
	case !c.lost:
		return nil, nil, s.newKey(c, now)
	case c.lostKey != "" && now.Sub(c.lostSent) < safeRepeat:
		// The same key gets the task of the lost submit if it made one.
		return nil, nil, s.submit(c, c.lostKey, c.lostSent, true)
	case !newTaskOK && c.lostKey != "":
		return nil, nil, verdict{problem: errRepeatMayCharge()}
	case !newTaskOK:
		return nil, nil, verdict{taskID: c.taskID, ended: true}
	}
	// With the user's yes: a new key, so a new task.
	return nil, nil, s.newKey(c, now)
}

// wake is the step of a call that waited for j.awaited; s.mu is held. Its own
// submit decides; the entry is read only to block a POST and to say charged.
func (s *session) wake(c *call, j *joiner, ended bool, now time.Time) verdict {
	d := j.awaited
	switch {
	case d.outcome == sendRefused:
		return verdict{problem: s.refusalNow(j.fp, d.refusal)}
	case d.outcome == sendCreated:
		_, open := s.tasks[d.taskID]
		return verdict{taskID: d.taskID, ended: !open}
	case c.refusals != j.seen:
		// A refusal came while this call waited: it does not send after it.
		return verdict{problem: s.refusalNow(j.fp, c.lastRefusal)}
	case ended || c.sends != d.n || c.current != nil:
		// Its window ended, or another call went on with the same CAPTCHA and
		// returns that answer.
		problem := errSameCallBusy()
		problem.unknownCharge = true
		return verdict{problem: problem}
	case c.lostKey == d.key && now.Sub(c.lostSent) < safeRepeat:
		// Its own submit got no answer and nothing came after: the same key.
		return s.submit(c, c.lostKey, c.lostSent, true)
	}
	return verdict{problem: errRepeatMayCharge()}
}

// refusalNow is a refusal as said now: without charged: false while the same
// CAPTCHA may have made a task nobody has seen.
func (s *session) refusalNow(fp string, refusal *toolError) *toolError {
	if refusal == nil {
		return nil
	}
	if e := s.calls[fp]; e != nil && e.mayBeCharged() && !refusal.unknownCharge {
		said := *refusal
		said.unknownCharge = true
		return &said
	}
	return refusal
}

func (s *session) atLimit() bool {
	return s.limit > 0 && s.sent+s.pending+s.uncertain >= s.limit
}

// newKey reserves the first submit of a new key; it counts toward the limit.
func (s *session) newKey(c *call, now time.Time) verdict {
	var problem *toolError
	switch {
	case s.atLimit():
		problem = errSessionLimit(s.sent)
	case len(s.calls) >= maxTracked:
		// A task under way keeps its entry, so this bounds s.tasks too.
		problem = errTooManyUnread()
	}
	if problem != nil {
		problem.unknownCharge = c.mayBeCharged()
		return verdict{problem: problem}
	}
	s.pending++
	return s.submit(c, newKey(), now, false)
}

// submit reserves a submit with key.
func (s *session) submit(c *call, key string, firstSent time.Time, repeat bool) verdict {
	c.sends++
	c.current = &send{key: key, firstSent: firstSent, repeat: repeat, n: c.sends, done: make(chan struct{})}
	return verdict{key: key, until: firstSent.Add(safeRepeat), repeat: repeat}
}

// releaseUnsent drops a fresh submit reservation whose key expired before any
// HTTP attempt left the process, without marking the entry lost.
func (s *session) releaseUnsent(fp string, problem *toolError) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.calls[fp]
	if c == nil || c.current == nil || c.current.repeat {
		return
	}
	d := c.current
	c.current = nil
	s.pending--
	c.refusals++
	d.outcome = sendRefused
	if problem != nil && c.mayBeCharged() {
		said := *problem
		said.unknownCharge = true
		problem = &said
	}
	c.lastRefusal, d.refusal = problem, problem
	close(d.done)
	if !c.lost && (c.taskID == "" || c.taskEnded) {
		delete(s.calls, fp)
	}
}

type submitOutcome int

const (
	submitCreated submitOutcome = iota
	submitRefused               // the API refused the arguments: no task was created
	submitUnknown               // no answer, a limit or a server error: the task may exist
)

// submitted writes the outcome of the submit under way and returns it as
// counted: a refusal where the entry may have made a task stays unknown, and
// its text says so.
func (s *session) submitted(fp string, outcome submitOutcome, taskID string, info taskInfo, refusal *toolError) submitOutcome {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.calls[fp]
	d := c.current
	c.current = nil
	defer close(d.done)
	if !d.repeat {
		s.pending--
	}
	c.refused = outcome == submitRefused
	switch outcome {
	case submitCreated:
		s.sent++
		if d.repeat {
			s.uncertain--
		}
		c.lostKey, c.taskID, c.taskEnded = "", taskID, false
		d.outcome, d.taskID = sendCreated, taskID
		info.fingerprint = fp
		s.tasks[taskID] = &info
		return submitCreated
	case submitUnknown:
		if !d.repeat {
			s.uncertain++
			c.lostKey, c.lostSent = d.key, d.firstSent
		}
		c.lost = true
		d.outcome = sendLost
		return submitUnknown
	}
	c.refusals++
	d.outcome = sendRefused
	counted := submitRefused
	if c.lost {
		// One more submit could become a paid task (402 once money is there).
		counted = submitUnknown
		if refusal != nil {
			refusal = errRefusedAfterLostAnswer(refusal)
		}
	} else if c.taskID == "" || c.taskEnded {
		delete(s.calls, fp) // nothing to keep: no task under way and no submit without an answer
	}
	c.lastRefusal, d.refusal = refusal, refusal
	return counted
}
