package main

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// Sol review 10, finding 1: after task A of a CAPTCHA with a lost send leaves
// the history, neither skipcap_solve with its arguments nor skipcap_get_result
// by its ID says charged: false.
func TestNoChargedFalseAfterTheTaskLeftTheHistory(t *testing.T) {
	api := newFakeAPI(t)
	api.nextState = failedBody("TASK", "ERROR_CAPTCHA_UNSOLVABLE", false)
	api.dropAnswers = 3
	cfg := testConfig(api)
	cfg.window = 5 * time.Second
	cfg.maxTasks = 0
	c := connect(t, cfg, nil)
	c.call("skipcap_solve", turnstileArgs) // the answer is lost
	if res := c.call("skipcap_solve", turnstileArgs); res.field("task_id") != "task-1" {
		t.Fatalf("the repeat: %+v", res)
	}
	for i := range maxRecent {
		c.call("skipcap_solve", fmt.Sprintf(`{"type":"text","text":"question %d"}`, i))
	}
	for name, res := range map[string]callResult{
		"solve":      c.call("skipcap_solve", turnstileArgs),
		"get_result": c.call("skipcap_get_result", `{"task_id":"task-1"}`),
	} {
		if res.field("task_id") != "task-1" || strings.Contains(res.text, "charged: false") || strings.Contains(res.structuredJSON(), `"charged":false`) {
			t.Errorf("%s: %s\n%s", name, res.text, res.structuredJSON())
		}
	}
	// skipcap_solve knows the CAPTCHA, so it also says why.
	mustContain(t, c.call("skipcap_solve", turnstileArgs).text, "An earlier send of the same arguments got no answer")
}

// Finding 2: forgotten and chargeOpen stay within their capacity, and a late
// charge inside it is still counted once.
func TestOpenChargesAndForgottenStayBounded(t *testing.T) {
	s := newSession(0)
	for i := range 1000 {
		fp, id := fmt.Sprint("fp", i), fmt.Sprint("t", i)
		_, _, _ = joinTriple(s, context.Background(), fp, false)
		s.submitted(fp, submitCreated, id, taskInfo{}, nil)
		if i%2 == 0 {
			s.finish(id, false, nil) // no decision about the charge yet
		} else {
			end := s.startRead(id)
			s.forget(id) // a 404 with no other read under way
			end()
		}
	}
	if s.chargeOpen.len() > maxRecent || len(s.forgotten) != 0 || len(s.reading) != 0 {
		t.Fatalf("%d open, %d forgotten, %d reading", s.chargeOpen.len(), len(s.forgotten), len(s.reading))
	}
	s.finish("t998", false, boolPtr(true))
	s.finish("t998", false, boolPtr(true))
	if c := s.counters(); c.Charged != 1 {
		t.Errorf("a late charge inside the capacity: %d", c.Charged)
	}

	// A 404 while another read is under way keeps the task until that read ends.
	_, _, _ = joinTriple(s, context.Background(), "fpx", false)
	s.submitted("fpx", submitCreated, "tx", taskInfo{}, nil)
	endA, endB := s.startRead("tx"), s.startRead("tx")
	s.forget("tx")
	endA()
	s.finish("tx", true, boolPtr(true))
	endB()
	if c := s.counters(); c.Completed != 1 || len(s.forgotten) != 0 {
		t.Errorf("the other read's answer: %+v, %d forgotten", c, len(s.forgotten))
	}
	// A 404 while another read is under way that then ends with no answer
	// leaves nothing behind.
	_, _, _ = joinTriple(s, context.Background(), "fpz", false)
	s.submitted("fpz", submitCreated, "tz", taskInfo{}, nil)
	endA, endB = s.startRead("tz"), s.startRead("tz")
	s.forget("tz")
	endA()
	endB()
	if len(s.forgotten) != 0 {
		t.Errorf("%d forgotten after the reads ended", len(s.forgotten))
	}
	// A final 404 closes an open charge.
	_, _, _ = joinTriple(s, context.Background(), "fpy", false)
	s.submitted("fpy", submitCreated, "ty", taskInfo{}, nil)
	s.finish("ty", false, nil)
	s.forget("ty")
	if s.chargeOpen.remove("ty") {
		t.Error("a 404 left the open charge")
	}
}
