package main

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// The bonus that expires first is a part of the bonus.
const accountOnBalance = `{"currency":"USD","limited":true,"real":"9.4820","bonus":"3.0000","frozen":"0.0000",` +
	`"available":"12.4820","bonus_expires_at":"2027-11-27T10:00:00Z","bonus_expiring":"0.5000"}`

func balanceBody(body string) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) { fmt.Fprint(w, body) }
}

func TestBalanceShowsTheAccountBesideTheSession(t *testing.T) {
	api := newFakeAPI(t)
	api.balanceReply = balanceBody(accountOnBalance)
	api.nextState = completedBody("TASK", "42", true)
	c := connect(t, testConfig(api), nil)
	c.call("skipcap_solve", `{"type":"text","text":"40+2"}`)

	res := c.call("skipcap_balance", `{}`)
	// The session line first: weak models answered nothing to a text that began with the balance.
	if res.isError || !strings.HasPrefix(res.text, "This session:") {
		t.Fatalf("%+v", res)
	}
	mustContain(t, res.text,
		"Account balance: 12.4820 USD available (9.4820 of money paid in, 3.0000 bonus). Of the bonus, 0.5000 expires at 2027-11-27T10:00:00Z.\n",
		"This session: 1 tasks sent, 1 solved, 0 failed, 1 charged.",
		"Next: the user tops up the balance in the SkipCap dashboard at "+dashboardURL)
	mustContain(t, res.structuredJSON(), `"balance":{"available":"12.4820","bonus":"3.0000","bonus_expires_at":"2027-11-27T10:00:00Z",`+
		`"bonus_expiring":"0.5000","currency":"USD","frozen":"0.0000","limited":true,"real":"9.4820"}`, `"sent":1`)
}

func TestBalanceWithoutABonus(t *testing.T) {
	api := newFakeAPI(t)
	api.balanceReply = balanceBody(`{"currency":"USD","limited":true,"real":"1.0000","bonus":"0.0000","frozen":"0.0000",` +
		`"available":"0.9500","bonus_expires_at":null,"bonus_expiring":null}`)
	res := connect(t, testConfig(api), nil).call("skipcap_balance", `{}`)
	mustContain(t, res.text, "Account balance: 0.9500 USD available (1.0000 of money paid in, 0.0000 bonus).\n")
	if strings.Contains(res.text, "expires") || strings.Contains(res.structuredJSON(), "bonus_expires_at") {
		t.Fatalf("an expiry without a bonus: %s", res.text)
	}
}

func TestBalanceOfAnAccountNotLimited(t *testing.T) {
	api := newFakeAPI(t)
	api.balanceReply = balanceBody(`{"currency":"USD","limited":false}`)
	res := connect(t, testConfig(api), nil).call("skipcap_balance", `{}`)
	mustContain(t, res.text, "Account balance: not limited.\n", "This session: 0 tasks sent", "Next: tell the user that this account is not limited", dashboardURL)
	mustContain(t, res.structuredJSON(), `"balance":{"limited":false}`)
}

// Without the balance of the API the answer is the session alone, with no
// number for the account.
func TestBalanceWhenTheAPIDoesNotGiveIt(t *testing.T) {
	replies := map[string]func(http.ResponseWriter){
		"unknown route":       nil,
		"unavailable":         apiErrorReply(503, "balance_unavailable", 0),
		"no scope":            apiErrorReply(403, "insufficient_scope", 0),
		"too many requests":   apiErrorReply(429, "ERROR_RATE_LIMIT", 0),
		"not a balance":       balanceBody(`{"currency":"USD","limited":true,"real":9.48}`),
		"another currency":    balanceBody(strings.ReplaceAll(accountOnBalance, "USD", "EUR")),
		"without the limited": balanceBody(`{"currency":"USD"}`),
	}
	for name, reply := range replies {
		api := newFakeAPI(t)
		api.balanceReply = reply
		start := time.Now()
		res := connect(t, testConfig(api), nil).call("skipcap_balance", `{}`)
		if took := time.Since(start); took > 5*time.Second {
			t.Errorf("%s: %v", name, took)
		}
		if res.isError || strings.Contains(res.text, "Account balance:") || strings.Contains(res.text, "USD") ||
			strings.Contains(res.structuredJSON(), `"balance"`) {
			t.Errorf("%s: %s %s", name, res.text, res.structuredJSON())
		}
		mustContain(t, res.text, "This session: 0 tasks sent",
			"Next: the account balance is not shown here; it is in the SkipCap dashboard at "+dashboardURL)
	}
}

func TestBalanceWithoutAKeyAsksNothing(t *testing.T) {
	api := newFakeAPI(t)
	api.balanceReply = balanceBody(accountOnBalance)
	cfg := testConfig(api)
	cfg.apiKey = ""
	res := connect(t, cfg, nil).call("skipcap_balance", `{}`)
	mustContain(t, res.text, "This session: 0 tasks sent", dashboardURL)
	api.mu.Lock()
	asked := api.balances
	api.mu.Unlock()
	if strings.Contains(res.text, "Account balance:") || asked != 0 {
		t.Fatalf("%d balance requests: %s", asked, res.text)
	}
}

func TestInsufficientBalanceStopsWithTheDashboard(t *testing.T) {
	api := newFakeAPI(t)
	api.submitReply = apiErrorReply(402, "insufficient_balance", 0)
	c := connect(t, testConfig(api), nil)
	res := c.call("skipcap_solve", turnstileArgs)
	if !res.isError || res.errorCode() != "insufficient_balance" || res.errorAction() != actionStop {
		t.Fatalf("%+v", res)
	}
	mustContain(t, res.text, "the account balance is too low for this task",
		"Tell the user to top up the balance in the SkipCap dashboard at "+dashboardURL, "charged: false")
	// Refused before any task: the session has nothing unknown to look for.
	balance := c.call("skipcap_balance", `{}`)
	mustContain(t, balance.text, "This session: 0 tasks sent", "Session limit: 100 tasks, 100 left.")
	if strings.Contains(balance.text, "Outcome not known") {
		t.Fatal(balance.text)
	}
}

// Two calls of the same CAPTCHA share one submit; its 402 is the answer of both.
func TestInsufficientBalanceIsTheAnswerOfEveryWaitingCall(t *testing.T) {
	api := newFakeAPI(t)
	api.submitReply = func(w http.ResponseWriter) {
		time.Sleep(300 * time.Millisecond)
		apiErrorReply(402, "insufficient_balance", 0)(w)
	}
	c := connect(t, testConfig(api), nil)
	results := make(chan callResult, 2)
	for range 2 {
		go func() { results <- c.call("skipcap_solve", turnstileArgs) }()
	}
	for range 2 {
		if res := <-results; res.errorCode() != "insufficient_balance" {
			t.Errorf("%+v", res)
		}
	}
	api.mu.Lock()
	defer api.mu.Unlock()
	if api.submitCalls != 1 {
		t.Fatalf("%d submits", api.submitCalls)
	}
}

// A repeat after a lost answer that the API refused (402) ends the wait of
// every call for that submit: no more submits from them.
func TestARefusedRepeatIsTheAnswerOfEveryLaterCall(t *testing.T) {
	s := newSession(10)
	ctx := context.Background()
	_, _, _ = joinTriple(s, ctx, "fp", false)
	s.submitted("fp", submitUnknown, "", taskInfo{}, nil)
	if _, key, _ := joinTriple(s, ctx, "fp", false); key == "" {
		t.Fatal("no repeat after the lost answer")
	}
	refusals := make(chan *toolError, 1)
	go func() {
		_, key, problem := joinTriple(s, ctx, "fp", false)
		if key != "" {
			t.Errorf("a waiting call got a key for one more submit")
		}
		refusals <- problem
	}()
	waitForWaiter(t, s, "fp")
	s.submitted("fp", submitRefused, "", taskInfo{}, apiError("insufficient_balance", errorContext{}))
	if problem := <-refusals; problem == nil || problem.Code != "insufficient_balance" || problem.Next != nextLostAnswer {
		t.Errorf("%+v", problem)
	}
	if c := s.counters(); c.Unknown != 1 || c.UnknownNoID != 1 {
		t.Errorf("the lost first send is no longer counted: %+v", c)
	}
}

// The window of a waiting call ends just as the submit names its task: the
// call gets the task, not busy.
func TestAWaitThatEndsAsTheTaskIsNamedGetsTheTask(t *testing.T) {
	s := newSession(10)
	_, _, _ = joinTriple(s, context.Background(), "fp", false)
	ctx, cancel := context.WithCancel(context.Background())
	got := make(chan string, 1)
	go func() {
		id, _, _ := joinTriple(s, ctx, "fp", false)
		got <- id
	}()
	waitForWaiter(t, s, "fp")
	s.submitted("fp", submitCreated, "task-9", taskInfo{}, nil)
	cancel()
	if id := <-got; id != "task-9" {
		t.Fatalf("got %q", id)
	}
}

func TestBusyPromisesNoSafeRepeat(t *testing.T) {
	next := errSameCallBusy().Next
	if strings.Contains(next, "creates no new") || !strings.Contains(next, "do not call skipcap_solve again") {
		t.Fatal(next)
	}
}
