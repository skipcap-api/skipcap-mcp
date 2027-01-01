package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	skipcap "github.com/skipcap-api/skipcap-go"
)

// A variable so that tests do not wait 5 s.
var progressEvery = 5 * time.Second

const maxAnswerText = 4096

type server struct {
	cfg     config
	api     *skipcap.Client // nil without an API key
	session *session
}

// newServer builds the MCP server; httpClient is the client to the API.
func newServer(cfg config, httpClient *http.Client) (*mcp.Server, error) {
	s := &server{cfg: cfg, session: newSession(cfg.maxTasks)}
	if cfg.apiKey != "" {
		api, err := skipcap.NewClient(
			skipcap.WithAPIKey(cfg.apiKey),
			skipcap.WithBaseURL(cfg.baseURL),
			skipcap.WithHTTPClient(httpClient),
			// A failed task is sent again only when the agent calls again.
			skipcap.WithAttempts(1),
		)
		if err != nil {
			return nil, err
		}
		s.api = api
	}
	srv := mcp.NewServer(
		&mcp.Implementation{Name: "skipcap-mcp", Title: "SkipCap", Version: version},
		&mcp.ServerOptions{Instructions: instructions, Capabilities: &mcp.ServerCapabilities{}},
	)
	handlers := map[string]mcp.ToolHandler{
		"skipcap_solve":      s.solve,
		"skipcap_get_result": s.getResult,
		"skipcap_report":     s.report,
		"skipcap_balance":    s.balance,
		"skipcap_list_types": s.listTypes,
	}
	tools := toolDefinitions(cfg.window)
	for _, tool := range tools {
		srv.AddTool(tool, handlers[tool.Name])
	}
	srv.AddReceivingMiddleware(toolOrder(tools), redactResults(cfg.apiKey))
	if err := addResources(srv); err != nil {
		return nil, err
	}
	return srv, nil
}

// toolOrder keeps the tools in their declared order; the MCP SDK sorts them by name.
func toolOrder(tools []*mcp.Tool) mcp.Middleware {
	rank := map[string]int{}
	for i, tool := range tools {
		rank[tool.Name] = i
	}
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			res, err := next(ctx, method, req)
			if list, ok := res.(*mcp.ListToolsResult); ok && err == nil {
				slices.SortStableFunc(list.Tools, func(a, b *mcp.Tool) int { return rank[a.Name] - rank[b.Name] })
			}
			return res, err
		}
	}
}

// redactResults cuts API keys out of every tool answer, its text and its
// structured part, whatever argument echoed them.
func redactResults(apiKey string) mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			res, err := next(ctx, method, req)
			call, ok := res.(*mcp.CallToolResult)
			if !ok || err != nil {
				return res, err
			}
			for _, content := range call.Content {
				if text, ok := content.(*mcp.TextContent); ok {
					text.Text = redact(text.Text, apiKey)
				}
			}
			if raw, ok := call.StructuredContent.(json.RawMessage); ok {
				call.StructuredContent = redactJSON(raw, apiKey)
			}
			if call.IsError {
				return fitError(call), nil
			}
			return res, err
		}
	}
}

// taskOutput is the structured result of skipcap_solve and skipcap_get_result.
type taskOutput struct {
	Status      string     `json:"status,omitempty"`
	TaskID      string     `json:"task_id,omitempty"`
	Type        string     `json:"type,omitempty"`
	Answer      string     `json:"answer,omitempty"`
	UserAgent   string     `json:"user_agent,omitempty"`
	RespKey     string     `json:"resp_key,omitempty"`
	SolveTimeMs int64      `json:"solve_time_ms,omitempty"`
	Charged     *bool      `json:"charged,omitempty"`
	Next        string     `json:"next,omitempty"`
	Error       *toolError `json:"error,omitempty"`
}

func result(text string, structured json.RawMessage, isError bool) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		Content:           []mcp.Content{&mcp.TextContent{Text: text}},
		StructuredContent: structured,
		IsError:           isError,
	}
}

// encodeOutput marshals an output struct; these structs always marshal.
func encodeOutput(data []byte, _ error) json.RawMessage { return data }

func errorResult(e *toolError, taskID string, charged *bool) *mcp.CallToolResult {
	text := e.text()
	if taskID != "" {
		text += "\ntask_id: " + taskID
	}
	if charged != nil {
		text += fmt.Sprintf("\ncharged: %t", *charged)
	}
	return result(text, encodeOutput(json.Marshal(taskOutput{TaskID: taskID, Charged: charged, Error: e})), true)
}

// answerSize is the error answer as sent: the text as a JSON string plus the
// structured part.
func answerSize(res *mcp.CallToolResult) int {
	size := 0
	for _, content := range res.Content {
		if text, ok := content.(*mcp.TextContent); ok {
			encoded, _ := json.Marshal(text.Text)
			size += len(encoded)
		}
	}
	if raw, ok := res.StructuredContent.(json.RawMessage); ok {
		size += len(raw)
	}
	return size
}

// fitError keeps an error answer within maxAnswerText, escapes counted: the
// longest field is halved until it fits, and the text is built again from them.
func fitError(res *mcp.CallToolResult) *mcp.CallToolResult {
	raw, ok := res.StructuredContent.(json.RawMessage)
	var out taskOutput
	if !ok || answerSize(res) <= maxAnswerText || json.Unmarshal(raw, &out) != nil || out.Error == nil {
		return res
	}
	e := out.Error
	fields := []*string{&e.Message, &e.Next, &e.RequestID, &e.Code, &e.Action, &out.TaskID}
	for answerSize(res) > maxAnswerText {
		longest := fields[0]
		for _, field := range fields {
			if len(*field) > len(*longest) {
				longest = field
			}
		}
		if len(*longest) <= 16 {
			break
		}
		*longest = clipBytes(*longest, len(*longest)/2)
		res = errorResult(e, out.TaskID, out.Charged)
	}
	return res
}

// earlyError is an error before any task: nothing is charged.
func earlyError(e *toolError) *mcp.CallToolResult { return errorResult(e, "", boolPtr(false)) }

func (s *server) solve(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	start := time.Now()
	if s.api == nil {
		return earlyError(errMissingKey()), nil
	}
	args, problem := parseSolveArgs(req.Params.Arguments)
	if problem == nil {
		problem = args.validate()
	}
	if problem != nil {
		return earlyError(problem), nil
	}
	var image []byte
	if args.Type == "image" || args.Type == "grid" {
		if image, problem = loadImage(ctx, args); problem != nil {
			return earlyError(problem), nil
		}
	}
	ctx, pauses := withPauseHolder(ctx)
	window, cancel := context.WithDeadline(ctx, start.Add(s.cfg.window))
	defer cancel()
	defer s.progress(ctx, req, start)()
	fp := fingerprint(args, image)
	v := s.session.join(window, fp, args.NewTaskOK)
	if v.problem != nil {
		if ctx.Err() != nil {
			return errorResult(errCancelled(""), "", nil), nil
		}
		return sayError(s.session, fp, v.problem, "", boolPtr(false)), nil
	}
	if v.taskID != "" {
		res := s.wait(ctx, window, v.taskID, fp, pauses)
		line := fmt.Sprintf("This CAPTCHA is already being solved as task %s; waiting for it.\n", v.taskID)
		if v.ended {
			line = fmt.Sprintf(endedTaskLine, v.taskID)
		}
		prependText(res, line)
		prependStructuredNext(res, strings.TrimSpace(line))
		return res, nil
	}
	akamaiOneShot := false
	if args.Type == "akamai_web" {
		if mat, _ := args.akamaiMaterial(); mat != nil {
			akamaiOneShot = mat.Context != "" || mat.SecCptChallenge != nil
		}
	}
	info := taskInfo{
		captchaType:     args.Type,
		challenge:       args.PageData != "",
		awsWafChallenge: args.Type == "aws_waf" && (args.Key != "" || args.IV != "" || args.Context != ""),
		akamaiOneShot:   akamaiOneShot,
	}
	// The HTTP repeats of the submit stay inside the safe term of its key,
	// measured on s.session.wall so injected clocks stay consistent; when
	// remaining <= 0, apiTransport's term.ended cancels with errKeyExpired
	// before sending anything instead of turning into DeadlineExceeded.
	submitCtx := window
	if remaining := v.until.Sub(s.session.wall()); remaining > 0 {
		var cancelDeadline context.CancelFunc
		submitCtx, cancelDeadline = context.WithTimeout(window, remaining)
		defer cancelDeadline()
	}
	submitCtx, term, cancelTerm := withKeyTerm(submitCtx, v.key, v.until, s.session.wall)
	defer cancelTerm()
	taskID, err := s.api.Submit(submitCtx, buildTask(args, image), skipcap.WithIdempotencyKey(v.key))
	if errors.Is(err, errKeyExpired) || (err != nil && !s.session.wall().Before(v.until) && !refused(err)) {
		if !v.repeat && !term.wasAttempted() {
			problem := &toolError{
				Code:    "cancelled",
				Message: "the call was delayed before sending, so no task was created.",
				Next:    "call skipcap_solve again with the same arguments.",
				Action:  actionFix,
			}
			s.session.releaseUnsent(fp, problem)
			return sayError(s.session, fp, problem, "", boolPtr(false)), nil
		}
		// An earlier attempt with the key may have made a task; the next one may be a new paid task.
		s.session.submitted(fp, submitUnknown, "", info, nil)
		return errorResult(errRepeatMayCharge(), "", nil), nil
	}
	if err != nil {
		outcome := submitUnknown
		if refused(err) {
			outcome = submitRefused
		}
		// No answer: the task may exist. The key and the reservation stay, so
		// the same call gets that task instead of a new one.
		problem := fromSDK(err, errorContext{
			pause:           pauses.get(),
			captchaType:     args.Type,
			challenge:       info.challenge,
			awsWafChallenge: info.awsWafChallenge,
			akamaiOneShot:   info.akamaiOneShot,
		})
		counted := s.session.submitted(fp, outcome, "", info, problem)
		switch {
		case counted == submitRefused:
			return sayError(s.session, fp, problem, "", boolPtr(false)), nil
		case ctx.Err() != nil:
			return errorResult(errCancelled(""), "", nil), nil
		case outcome == submitRefused:
			return errorResult(errRefusedAfterLostAnswer(problem), "", nil), nil
		}
		return errorResult(problem, "", nil), nil
	}
	s.session.submitted(fp, submitCreated, taskID, info, nil)
	return s.wait(ctx, window, taskID, fp, pauses), nil
}

// sayError is the one place that says charged in an error of a CAPTCHA with
// fingerprint fp: never while a submit of fp may have made a task nobody has
// seen; the text then says why.
func sayError(sess *session, fp string, e *toolError, taskID string, charged *bool) *mcp.CallToolResult {
	if e.unknownCharge || e.Next == nextLostAnswer || e.Code == codeBusy || e.Code == codeRepeatMayCharge {
		charged = nil
	}
	charged, e = sess.sayCharged(fp, charged, e)
	return errorResult(e, taskID, charged)
}

// refused: the API refused the auth (401, 403), the arguments (400, 422), or
// the balance (402) before task creation, so the submit created no task: a
// repeat with the same Idempotency-Key would have got the task instead. A
// limit, a server error or no answer leaves the outcome unknown.
func refused(err error) bool {
	var e *skipcap.Error
	if !errors.As(err, &e) {
		return false
	}
	if e.Kind == skipcap.KindDeadlineExceeded && e.Cause != nil {
		return refused(e.Cause)
	}
	return e.Status == http.StatusBadRequest || e.Status == http.StatusUnauthorized ||
		e.Status == http.StatusPaymentRequired || e.Status == http.StatusForbidden ||
		e.Status == http.StatusUnprocessableEntity
}

func prependText(res *mcp.CallToolResult, line string) {
	if len(res.Content) == 0 {
		return
	}
	if text, ok := res.Content[0].(*mcp.TextContent); ok {
		text.Text = line + text.Text
	}
}

// prependStructuredNext mirrors a prepended task notice into structuredContent
// so clients that display only structured output keep the guidance.
func prependStructuredNext(res *mcp.CallToolResult, note string) {
	raw, ok := res.StructuredContent.(json.RawMessage)
	if !ok || note == "" {
		return
	}
	var out taskOutput
	if json.Unmarshal(raw, &out) != nil {
		return
	}
	if out.Error != nil {
		if out.Error.Next != "" {
			out.Error.Next = note + " " + out.Error.Next
		} else {
			out.Error.Next = note
		}
	} else if out.Next != "" {
		out.Next = note + " " + out.Next
	} else {
		out.Next = note
	}
	res.StructuredContent = encodeOutput(json.Marshal(out))
}

func buildTask(a solveArgs, image []byte) skipcap.Task {
	proxy, _ := a.proxy()
	switch a.Type {
	case "recaptcha_v2":
		return skipcap.RecaptchaV2Task{SiteKey: a.SiteKey, PageURL: a.PageURL, TaskProxy: proxy}
	case "recaptcha_v3":
		return skipcap.RecaptchaV3Task{SiteKey: a.SiteKey, PageURL: a.PageURL, Action: a.Action}
	case "turnstile":
		return skipcap.TurnstileTask{SiteKey: a.SiteKey, PageURL: a.PageURL, Action: a.Action, Data: a.Data,
			PageData: a.PageData, UserAgent: a.UserAgent, TaskProxy: proxy}
	case "aws_waf":
		return skipcap.AwsWafTask{
			WebsiteURL:      a.PageURL,
			TaskProxy:       proxy,
			Key:             a.Key,
			IV:              a.IV,
			Context:         a.Context,
			ChallengeScript: a.ChallengeScript,
			CaptchaScript:   a.CaptchaScript,
			UserAgent:       a.UserAgent,
		}
	case "hcaptcha":
		var enterprise *skipcap.HCaptchaEnterprisePayload
		if a.RqData != "" {
			enterprise = &skipcap.HCaptchaEnterprisePayload{RqData: a.RqData}
		}
		return skipcap.HCaptchaTask{
			SiteKey:            a.SiteKey,
			WebsiteURL:         a.PageURL,
			TaskProxy:          proxy,
			IsInvisible:        a.IsInvisible,
			EnterprisePayload:  enterprise,
			Domain:             a.Domain,
			UserAgent:          a.UserAgent,
			FallbackToActualUA: a.FallbackToActualUA,
		}
	case "akamai_web":
		mat, _ := a.akamaiMaterial()
		return skipcap.AkamaiWebTask{
			PageURL:        a.PageURL,
			Material:       mat,
			UserAgent:      a.UserAgent,
			AcceptLanguage: a.AcceptLanguage,
			Cookies:        cleanCookies(a.Cookies),
		}
	case "grid":
		return skipcap.GridTask{Image: image, Instructions: a.Instructions, Rows: a.Rows.n, Cols: a.Cols.n}
	case "text":
		return skipcap.TextTask{Text: a.Text, Instructions: a.Instructions}
	}
	return skipcap.ImageTask{Image: image, Instructions: a.Instructions, CaseSensitive: a.CaseSensitive}
}

// wait waits for the task until the window ends.
// fp: the CAPTCHA of the task when the caller knows it; "" for a read by ID.
func (s *server) wait(ctx, window context.Context, taskID, fp string, pauses *pauseHolder) *mcp.CallToolResult {
	info, ours := s.session.task(taskID)
	if fp == "" {
		fp = info.fingerprint
	}
	defer s.session.startRead(taskID)()
	sol, err := s.api.Wait(window, taskID, 0)
	if err == nil {
		charged := chargedOf(sol.Billing)
		s.session.finish(taskID, true, charged)
		return completedResult(sol, info.captchaType, charged)
	}
	if ctx.Err() != nil {
		// Cancelled by the client: the task goes on and skipcap_get_result can collect it.
		return errorResult(errCancelled(taskID), clip(taskID, 64), nil)
	}
	var e *skipcap.Error
	if errors.As(err, &e) {
		switch {
		case e.Kind == skipcap.KindTaskFailed:
			charged := chargedOf(e.Billing)
			s.session.finish(taskID, false, charged) // the counters keep the billing of this task
			problem := fromSDK(err, errorContext{
				taskFailed:      true,
				captchaType:     info.captchaType,
				challenge:       ours && info.challenge,
				awsWafChallenge: ours && info.awsWafChallenge,
				akamaiOneShot:   ours && info.akamaiOneShot,
			})
			return sayError(s.session, fp, problem, taskID, charged)
		case e.Kind == skipcap.KindDeadlineExceeded && e.Cause == nil:
			return processingResult(taskID, info.captchaType)
		case e.Code == skipcap.CodeTaskNotFound:
			s.session.forget(taskID)
		}
	}
	// The window ended on an unreachable API or a limit, or the API refused:
	// the task may still be solved, so its task_id goes with the error.
	return errorResult(fromSDK(err, errorContext{
		pause:           pauses.get(),
		captchaType:     info.captchaType,
		challenge:       ours && info.challenge,
		awsWafChallenge: ours && info.awsWafChallenge,
		akamaiOneShot:   ours && info.akamaiOneShot,
	}), clip(taskID, 64), nil)
}

func chargedOf(b *skipcap.Billing) *bool {
	if b == nil {
		return nil
	}
	return boolPtr(b.Charged)
}

// fromSDK turns an error of the Go SDK into the error of a tool.
func fromSDK(err error, ctx errorContext) *toolError {
	var e *skipcap.Error
	if !errors.As(err, &e) {
		var netErr net.Error
		switch {
		case errors.Is(err, context.Canceled):
			return errCancelled("")
		case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr):
			return errUnreachable(0)
		}
		return errArguments("the task could not be built from these arguments.")
	}
	// The window ended while the SDK waited to repeat a request: the answer
	// that made it wait is what the agent needs.
	if e.Kind == skipcap.KindDeadlineExceeded && e.Cause != nil {
		return fromSDK(e.Cause, ctx)
	}
	var te *toolError
	switch {
	case e.Code != "":
		te = apiError(e.Code, ctx)
	case e.Kind == skipcap.KindAuthentication:
		te = apiError("invalid_api_key", ctx)
	default:
		te = errUnreachable(e.Status)
	}
	te.RequestID = e.RequestID
	return te
}
