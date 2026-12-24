package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	skipcap "github.com/skipcap-api/skipcap-go"
)

func (s *server) getResult(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	start := time.Now()
	if s.api == nil {
		return errorResult(errMissingKey(), "", nil), nil
	}
	var args struct {
		TaskID string `json:"task_id"`
	}
	if problem := decodeStrict(req.Params.Arguments, func(d *json.Decoder) error { return d.Decode(&args) }, "task_id"); problem != nil {
		return errorResult(problem, "", nil), nil
	}
	taskID := strings.TrimSpace(args.TaskID)
	if taskID == "" {
		return errorResult(&toolError{Code: "invalid_arguments", Message: "task_id is missing.", Next: "pass the task_id from skipcap_solve.", Action: actionFix}, "", nil), nil
	}
	ctx, pauses := withPauseHolder(ctx)
	window, cancel := context.WithDeadline(ctx, start.Add(s.cfg.window))
	defer cancel()
	defer s.progress(ctx, req, start)()
	return s.wait(ctx, window, taskID, "", pauses), nil
}

type reportOutput struct {
	TaskID string     `json:"task_id,omitempty"`
	Result string     `json:"result,omitempty"`
	Next   string     `json:"next,omitempty"`
	Error  *toolError `json:"error,omitempty"`
}

// reportTimeout caps skipcap_report so repeated 429 Retry-After responses cannot block for minutes.
var reportTimeout = 15 * time.Second

func (s *server) report(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if s.api == nil {
		return errorResult(errMissingKey(), "", nil), nil
	}
	var args struct {
		TaskID string `json:"task_id"`
		Result string `json:"result"`
	}
	if problem := decodeStrict(req.Params.Arguments, func(d *json.Decoder) error { return d.Decode(&args) }, "task_id", "result"); problem != nil {
		return errorResult(problem, "", nil), nil
	}
	taskID := strings.TrimSpace(args.TaskID)
	verdict := skipcap.Verdict(strings.ToLower(strings.TrimSpace(args.Result)))
	if taskID == "" || (verdict != skipcap.Good && verdict != skipcap.Bad) {
		return errorResult(&toolError{Code: "invalid_arguments", Message: "skipcap_report needs task_id and result good or bad.",
			Next: "call skipcap_report with the task_id from skipcap_solve and result good if the site accepted the answer, or bad if it rejected it.", Action: actionFix}, "", nil), nil
	}
	ctx, cancel := context.WithTimeout(ctx, reportTimeout)
	defer cancel()
	ctx, pauses := withPauseHolder(ctx)
	if err := s.api.Report(ctx, taskID, verdict); err != nil {
		return errorResult(fromSDK(err, errorContext{pause: pauses.get()}), clip(taskID, 64), nil), nil
	}
	text := fmt.Sprintf("Recorded: good for task %s.", taskID)
	next := "nothing more for this task."
	if verdict == skipcap.Bad {
		next = "if the page shows a CAPTCHA again, solve it with skipcap_solve; the old token cannot be used again."
		text = fmt.Sprintf("Recorded: bad for task %s. Next: %s", taskID, next)
	}
	return result(text, encodeOutput(json.Marshal(reportOutput{TaskID: taskID, Result: string(verdict), Next: next})), false), nil
}

// balanceTimeout keeps the answer quick: without the account balance the
// tool still answers with the session counters.
const balanceTimeout = 10 * time.Second

// accountBalance is GET /api/balance as the agent sees it; sums as sent.
type accountBalance struct {
	Limited        bool   `json:"limited"`
	Currency       string `json:"currency,omitempty"`
	Available      string `json:"available,omitempty"`
	Real           string `json:"real,omitempty"`
	Bonus          string `json:"bonus,omitempty"`
	Frozen         string `json:"frozen,omitempty"`
	BonusExpiresAt string `json:"bonus_expires_at,omitempty"`
	BonusExpiring  string `json:"bonus_expiring,omitempty"`
}

type balanceOutput struct {
	Balance *accountBalance `json:"balance,omitempty"`
	Session sessionCounters `json:"session"`
	Next    string          `json:"next"`
}

func (s *server) balance(ctx context.Context, _ *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	balance := s.accountBalance(ctx)
	c := s.session.counters()
	// Include a "Next:" line in every answer so clients always receive an explicit action.
	dashboard := "the account balance is not shown here; it is in the SkipCap dashboard at " + dashboardURL + "."
	// Put the session summary before the account balance for readability.
	account := ""
	switch {
	case balance == nil:
		// The API did not give the balance: no number is made up.
	case !balance.Limited:
		account = "\nAccount balance: not limited."
		// Direct phrasing avoids ambiguous empty replies when no numeric balance exists.
		dashboard = "tell the user that this account is not limited by a balance, so there is no sum to show; its spending is in the SkipCap dashboard at " + dashboardURL + "."
	default:
		// Spell out "of money paid in" so available funds are not confused with spent funds.
		account = fmt.Sprintf("\nAccount balance: %s USD available (%s of money paid in, %s bonus).", balance.Available, balance.Real, balance.Bonus)
		if balance.BonusExpiresAt != "" {
			// State expiry in a separate sentence so it is scoped clearly to that portion of the bonus.
			account += fmt.Sprintf(" Of the bonus, %s expires at %s.", balance.BonusExpiring, balance.BonusExpiresAt)
		}
		dashboard = "the user tops up the balance in the SkipCap dashboard at " + dashboardURL + "."
	}
	next := dashboard
	text := fmt.Sprintf("This session: %d tasks sent, %d solved, %d failed, %d charged.", c.Sent, c.Completed, c.Failed, c.Charged)
	if c.Unknown > 0 {
		// Not seen is not free: such a task may be solved and charged.
		text += fmt.Sprintf(" Outcome not known yet: %d.", c.Unknown)
		var steps []string
		if len(c.UnknownTasks) > 0 {
			text += " Their task_id: " + strings.Join(c.UnknownTasks, ", ") + "."
			steps = append(steps, "for each task_id with an unknown outcome, call skipcap_get_result to see it")
		}
		if c.UnknownNoID > 0 {
			text += fmt.Sprintf(" Sent without an answer, so without a task_id: %d.", c.UnknownNoID)
		}
		if c.UnknownNoID > 0 {
			// No promise that a repeat reaches the first task: the API may never
			// have received that send.
			steps = append(steps, "tell the user that the tasks sent without an answer may have been charged; calling skipcap_solve again with the same arguments within 23 hours of such a send returns its task, or creates and charges it if that send never reached SkipCap, but never a second one; one more task for them needs new_task_ok true, after the user has said yes")
		}
		if len(steps) > 0 {
			next = strings.Join(steps, "; ") + "; " + dashboard
		}
	}
	if c.Limit != nil {
		text += fmt.Sprintf(" Session limit: %d tasks, %d left.", *c.Limit, *c.Left)
	} else {
		text += " No session task limit."
	}
	text += account + "\nNext: " + next
	return result(text, encodeOutput(json.Marshal(balanceOutput{Balance: balance, Session: c, Next: next})), false), nil
}

// accountBalance reads the balance of the account, nil when there is no key or
// the API did not give it.
func (s *server) accountBalance(ctx context.Context) *accountBalance {
	if s.api == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, balanceTimeout)
	defer cancel()
	b, err := s.api.Balance(ctx)
	if err != nil {
		return nil
	}
	if !b.Limited {
		return &accountBalance{}
	}
	return &accountBalance{Limited: true, Currency: "USD", Available: b.Available, Real: b.Real, Bonus: b.Bonus,
		Frozen: b.Frozen, BonusExpiresAt: b.BonusExpiresAt, BonusExpiring: b.BonusExpiring}
}

func (s *server) listTypes(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	text, out := typesList()
	return result(text, encodeOutput(json.Marshal(out)), false), nil
}

// decodeStrict decodes tool arguments with decode; an unknown name is an
// error, so a misspelt field is named instead of being dropped.
func decodeStrict(raw json.RawMessage, decode func(*json.Decoder) error, fields ...string) *toolError {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decode(decoder); err != nil {
		if name, ok := strings.CutPrefix(err.Error(), "json: unknown field "); ok {
			return errArguments("unknown argument " + clip(name, 64) + "; the arguments are " + fieldList(fields) + ".")
		}
		// The text of a type error names our Go types: the public name and JSON type instead.
		var typeErr *json.UnmarshalTypeError
		if errors.As(err, &typeErr) {
			if typeErr.Field != "" {
				return errArguments(fmt.Sprintf("argument %s must be a JSON %s.", clip(typeErr.Field, 64), jsonType(typeErr.Type)))
			}
			return errArguments("arguments must be a JSON object.")
		}
		return errArguments("the arguments could not be read: " + clip(strings.TrimPrefix(err.Error(), "json: "), 200) + ".")
	}
	return nil
}

func jsonType(t reflect.Type) string {
	switch t.Kind() {
	case reflect.Bool:
		return "boolean"
	case reflect.String:
		return "string"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return "integer"
	case reflect.Float32, reflect.Float64:
		return "number"
	case reflect.Slice, reflect.Array:
		return "array"
	}
	return "object"
}

// progress sends notifications/progress every 5 s while a call waits, when
// the client gave a progressToken. The returned function stops it and waits
// until the goroutine exits so no notification fires after the tool returns.
func (s *server) progress(ctx context.Context, req *mcp.CallToolRequest, start time.Time) func() {
	token := req.Params.GetProgressToken()
	if token == nil || req.Session == nil {
		return func() {}
	}
	notifyBase, cancelNotify := context.WithCancel(ctx)
	done := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		ticker := time.NewTicker(progressEvery)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				seconds := int(time.Since(start).Round(time.Second) / time.Second)
				notifyCtx, cancel := context.WithTimeout(notifyBase, time.Second)
				_ = req.Session.NotifyProgress(notifyCtx, &mcp.ProgressNotificationParams{
					ProgressToken: token,
					Progress:      float64(seconds),
					Total:         s.cfg.window.Seconds(),
					Message:       fmt.Sprintf("Waiting for the answer: %d s", seconds),
				})
				cancel()
			}
		}
	}()
	return func() {
		cancelNotify()
		close(done)
		<-stopped
	}
}
