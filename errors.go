package main

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Retry rules for public SkipCap API error codes, as the agent sees them.
const (
	actionFix      = "fix"
	actionSameOnce = "same_once"
	actionWait     = "wait"
	actionStop     = "stop"
)

const defaultPause = 15

// toolError is the error of a tool call: what happened and what to do next.
type toolError struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Next      string `json:"next"`
	Action    string `json:"action"`
	RequestID string `json:"request_id,omitempty"`
	// unknownCharge: a send of the same CAPTCHA may have made a paid task, so
	// the result does not say charged: false.
	unknownCharge bool
}

func (e *toolError) text() string {
	text := fmt.Sprintf("Error %s: %s Next: %s", e.Code, e.Message, e.Next)
	if e.RequestID != "" {
		text += "\nrequest_id: " + e.RequestID + " (quote it if the user writes to support)"
	}
	return text
}

const (
	nextKey     = "stop. Only the user can fix this: ask them to check SKIPCAP_API_KEY in the skipcap server settings (the key is in the SkipCap dashboard) and restart the client. No tool can set the key."
	nextSame    = "call skipcap_solve again with the same arguments once. If it fails again, check site_key and page_url (or that the image is sharp and complete), and your proxy if you pass one."
	nextFixArgs = "fix the arguments and call skipcap_solve again."
	nextType    = "this type cannot be solved right now. Tell the user; do not try another type."
	nextQuota   = "stop sending tasks; a pause does not help. Tell the user the account limit is used up and to write to support@skipcap.io."
	nextBalance = "stop sending tasks; a pause does not help. Tell the user to top up the balance in the SkipCap dashboard at " + dashboardURL + "."
	nextProxy   = "check that your proxy works and accepts the login and password, pass another proxy or leave proxy out, then call skipcap_solve again."
	// AWS WAF tasks require a working proxy and cannot omit it.
	nextAwsWafProxy = "check that your proxy works and accepts the login and password, or pass another working proxy, then call skipcap_solve again."
	// The parameters of the full-page check are valid for one page load only.
	nextChallenge = "reload the page, read chlPageData, cData and action from it again and call skipcap_solve with the new values; the old values cannot be used again."
	// AWS WAF key/iv/context parameters expire quickly and belong to one page load.
	nextAwsWafChallenge = "reload the page, read fresh key, iv and context values from it (or omit all three and pass only page_url, proxy and user_agent) and call skipcap_solve again; the old values expire quickly and cannot be used again."
	// Akamai Web context and sec_cpt_challenge parameters are single-use.
	nextAkamaiOneShot = "fetch fresh script, context, or sec_cpt challenge values from the page and call skipcap_solve with the updated material; the old values are single-use."
)

type codeText struct {
	action string
	what   string
	next   string // empty: the next step of the action
}

// apiCodes holds every supported public API error code.
var apiCodes = map[string]codeText{
	"missing_auth":        {actionStop, "the request reached SkipCap without an API key.", nextKey},
	"invalid_auth_format": {actionStop, "the API key is not in the expected format.", nextKey},
	"invalid_api_key":     {actionStop, "the API key is not accepted: it is unknown, revoked or its account is not active.", nextKey},
	"ip_not_allowed":      {actionStop, "the API key accepts requests only from a list of trusted addresses, and this computer is not on it.", "stop. Only the user can fix this: ask them to add this computer's address to the key's trusted addresses in the SkipCap dashboard, or to clear the list."},
	"insufficient_scope":  {actionStop, "the API key does not have the access this request needs.", "stop. Only the user can fix this: ask them to create a key with the needed access in the SkipCap dashboard, put it in SKIPCAP_API_KEY in the skipcap server settings and restart the client. No tool can set the key."},

	"invalid_json":                    {actionFix, "the request could not be read.", "check the arguments against the tool description and call the tool again."},
	"missing_type":                    {actionFix, "the type is missing.", "pass type: recaptcha_v2, recaptcha_v3, turnstile, aws_waf, hcaptcha, akamai_web, image, grid or text, then call skipcap_solve again."},
	"invalid_type":                    {actionFix, "the type is unknown.", "pass type: recaptcha_v2, recaptcha_v3, turnstile, aws_waf, hcaptcha, akamai_web, image, grid or text, then call skipcap_solve again."},
	"unsupported_type":                {actionStop, "tasks of this type are not accepted now.", nextType},
	"empty_image":                     {actionFix, "the picture is empty.", "pass the whole picture in image_path, image_url or image_base64, then call skipcap_solve again."},
	"empty_text":                      {actionFix, "the question (text) or, for grid, what to select (instructions) is empty.", "pass the question in text, or for grid what to select in instructions, then call skipcap_solve again."},
	"invalid_image":                   {actionFix, "the picture cannot be read: it is not a whole PNG, JPEG or GIF picture.", "pass the whole picture, for example a PNG screenshot of the CAPTCHA in image_path, then call skipcap_solve again."},
	"image_too_large":                 {actionFix, "the picture is larger than allowed in file size or dimensions.", "crop the picture to the CAPTCHA itself or lower its resolution, then call skipcap_solve again."},
	"missing_recaptcha_params":        {actionFix, "site_key or page_url is empty.", "pass the data-sitekey value from the page in site_key and the full page address in page_url, then call skipcap_solve again."},
	"invalid_recaptcha_action":        {actionFix, "the action is missing or invalid.", "pass the action from grecaptcha.execute as it is (Latin letters, digits, underscores and slashes), then call skipcap_solve again."},
	"invalid_recaptcha_params":        {actionFix, "site_key has an invalid format.", "copy the data-sitekey value from the page exactly, without spaces, quotes or extra characters, then call skipcap_solve again."},
	"invalid_page_url":                {actionFix, "page_url (or material.script_url for akamai_web, or challenge_script / captcha_script for aws_waf) is malformed or not a valid http:// or https:// address without userinfo (or uses a non-public host for recaptcha, aws_waf or hcaptcha).", "pass full http:// or https:// addresses without embedded credentials (public addresses for recaptcha, aws_waf and hcaptcha; localhost, internal domains and private IP addresses are rejected for those types), then call skipcap_solve again."},
	"unsupported_recaptcha_option":    {actionFix, "a reCAPTCHA task does not take user_agent, and recaptcha_v3 does not take proxy.", "remove user_agent, and proxy for recaptcha_v3, then call skipcap_solve again."},
	"missing_turnstile_params":        {actionFix, "site_key or page_url is empty.", "pass the data-sitekey value of the widget in site_key and the full address of the page in page_url, then call skipcap_solve again."},
	"invalid_turnstile_params":        {actionFix, "a Turnstile value is too long or malformed: page_url is not a full http(s) address, or action or data has characters other than Latin letters, digits, _ and -.", "copy the values from the page as they are, pass the full page address with https:// and without the part after #, then call skipcap_solve again."},
	"invalid_params":                  {actionFix, "a required field is missing or invalid, or paired fields such as key, iv and context were only partially provided.", "check the required fields for this type, pass key, iv and context either all together or omit all three, then call skipcap_solve again."},
	"forbidden_turnstile_destination": {actionFix, "the host in page_url is a local or private address, or the domain does not exist.", "pass the public address of the page with the widget. If the domain is public, wait 15 s and call skipcap_solve again."},
	"invalid_proxy":                   {actionFix, "proxy is not a valid proxy, or its host is not a public address.", "pass proxy as an object: type (http, https, socks4 or socks5), host, port from 1 to 65535, and login and password together or neither; then call skipcap_solve again."},
	"missing_task_id":                 {actionFix, "task_id is missing.", "pass the task_id from skipcap_solve."},
	"invalid_wait":                    {actionFix, "the request could not be read.", "call the same tool again with the same arguments."},
	"invalid_idempotency_key":         {actionFix, "the request could not be read.", "call the same tool again with the same arguments."},
	"idempotency_conflict":            {actionFix, "the request repeated an earlier one with other values; no task was created.", "call skipcap_solve again."},
	"invalid_report_result":           {actionFix, "result is neither good nor bad.", "call skipcap_report with result good if the site accepted the answer, or bad if it rejected it."},
	"ERROR_RECAPTCHA_PARAMS":          {actionFix, "site_key or page_url is wrong: the page at page_url has no reCAPTCHA widget with this site_key, or the page led to another site.", "check that site_key is the data-sitekey of the widget and page_url is the address of the page that shows it, then call skipcap_solve again."},
	"ERROR_TURNSTILE_PARAMS":          {actionFix, "site_key or page_url is missing or wrong, or page_url is not a public http(s) address.", "pass the data-sitekey value of the widget in site_key and the full public page address in page_url; copy action and data as they are; then call skipcap_solve again."},

	"task_not_found":                            {actionFix, "there is no task with this task_id for this API key.", "check the task_id; only task_id values from skipcap_solve work. If the task is old, call skipcap_solve for the CAPTCHA now on the page."},
	"solve_timeout":                             {actionSameOnce, "the answer was not ready in time.", ""},
	"ERROR_CAPTCHA_UNSOLVABLE":                  {actionSameOnce, "the task was accepted, but no answer was found for it.", ""},
	"ERROR_TURNSTILE_TIMEOUT":                   {actionSameOnce, "no Turnstile token was received before the task deadline.", ""},
	"ERROR_BAD_PROXY":                           {actionFix, "the proxy you passed did not respond or refused the connection.", nextProxy},
	"proxy_unreachable":                         {actionFix, "the proxy you passed did not respond or refused the connection.", nextProxy},
	"ERROR_TURNSTILE_CHALLENGE_PARAMS_REQUIRED": {actionFix, "page_url shows the full-page Cloudflare check, and page_data is missing.", "read chlPageData from the page and pass it in page_data, plus cData in data and action if the page has them, then call skipcap_solve again."},
	"task_not_completed":                        {actionStop, "this task has no answer to report on: it is still being solved or it failed.", "report only after skipcap_solve or skipcap_get_result returned an answer. A task that failed needs no report."},
	"report_window_expired":                     {actionStop, "more than 5 minutes have passed since the task was solved.", "this report can no longer be sent. Next time, report right after you use the answer."},

	"quota_exceeded":       {actionStop, "the account request limit is used up.", nextQuota},
	"insufficient_balance": {actionStop, "the account balance is too low for this task, so no task was created.", nextBalance},
	"balance_unavailable":  {actionWait, "the account balance could not be read right now; it is also shown in the SkipCap dashboard at " + dashboardURL + ".", ""},
	"ERROR_RATE_LIMIT":     {actionWait, "too many requests came in a short time.", ""},
	"quota_unavailable":    {actionWait, "the account request limit could not be checked, so no task was created.", ""},

	"no_slot_available":         {actionWait, "the task could not be accepted at this moment.", ""},
	"idempotency_unavailable":   {actionWait, "the request could not be accepted at this moment; no new task was created.", ""},
	"internal_error":            {actionWait, "the request could not be processed because of a server error.", ""},
	"unknown_status":            {actionWait, "the state of the task could not be determined.", ""},
	"solver_not_configured":     {actionStop, "tasks of this type are not available now.", nextType},
	"recaptcha_not_configured":  {actionStop, "reCAPTCHA tasks are not available now.", nextType},
	"turnstile_not_configured":  {actionStop, "Turnstile tasks are not available now.", nextType},
	"aws_waf_not_configured":    {actionStop, "AWS WAF tasks are not available now.", nextType},
	"hcaptcha_not_configured":   {actionStop, "hCaptcha tasks are not available now.", nextType},
	"akamai_not_configured":     {actionStop, "Akamai Web tasks are not available now.", nextType},
	"missing_akamai_params":     {actionFix, "required Akamai Web parameters are missing or invalid.", "check material.family, page_url (or material.sec_cpt_challenge and material.sec_cpt_cookie for sec_cpt), script and challenge values, then call skipcap_solve again."},
	"unsupported_flow_family":   {actionFix, "material.family is not a supported Akamai Web family.", "set material.family to sensor_v2, sensor_v3, sbsd, interstitial or sec_cpt and pass its required fields, then call skipcap_solve again."},
	"akamai_error":              {actionFix, "the Akamai Web payload or challenge material was rejected.", "capture fresh challenge script, cookies and headers from the page and call skipcap_solve with updated material."},
	"akamai_context_expired":    {actionFix, "the material.context token expired after 180 seconds.", "start a fresh chain from step 1 with freshly captured script inputs and cookies, then call skipcap_solve again."},
	"akamai_context_invalid":    {actionFix, "material.context did not match step 1 inputs or reached the 8-step limit.", "keep page_url, script_url, profile, user_agent, accept_language and client_ip identical across steps or start from step 1 with fresh inputs, then call skipcap_solve again."},
	"akamai_script_unavailable": {actionFix, "the script referenced by script_hash or bare context is unavailable.", "send full material.script, or include material.script_units alongside material.context, then call skipcap_solve again."},
	"runtime_failed":            {actionSameOnce, "the task could not be completed due to a temporary server error.", ""},
	"solver_deadline_exceeded":  {actionSameOnce, "the task did not finish before the time limit.", ""},
	"ERROR_NO_SLOT_AVAILABLE":   {actionWait, "the task could not be completed at this moment.", ""},
	"ERROR_INTERNAL_ERROR":      {actionSameOnce, "the task failed because of a server error.", ""},
}

// errorContext is where an API code came from.
type errorContext struct {
	pause           int    // Retry-After of the answer in seconds, 0 when there was none
	captchaType     string // task type when known
	taskFailed      bool   // the task ended without an answer; asking for it again does not help
	challenge       bool   // Turnstile full-page check: its values are valid once
	awsWafChallenge bool   // AWS WAF task with key/iv/context: its values expire quickly and are single-use
	akamaiOneShot   bool   // Akamai Web task with context or sec_cpt_challenge: single-use values
}

// apiError turns a code of the API into the error of a tool. A code outside
// the catalog is not passed on: it gets a general code without advice to pay
// for another task.
func apiError(code string, ctx errorContext) *toolError {
	text, ok := apiCodes[code]
	if !ok {
		if ctx.taskFailed {
			text = codeText{actionStop, "the task ended without an answer.", "stop and tell the user that this CAPTCHA was not solved; quote the task_id if they write to support@skipcap.io."}
			code = "task_failed"
		} else {
			text = codeText{actionStop, "SkipCap refused the request.", "stop and tell the user; quote the request_id if they write to support@skipcap.io."}
			code = "request_failed"
		}
	}
	next, action := text.next, text.action
	if (code == "ERROR_BAD_PROXY" || code == "proxy_unreachable") && ctx.captchaType == "aws_waf" {
		next = nextAwsWafProxy
	}
	switch action {
	case actionSameOnce:
		if next == "" {
			next = nextSame
		}
	case actionWait:
		pause := ctx.pause
		if pause <= 0 {
			pause = defaultPause
		}
		if ctx.taskFailed {
			next = fmt.Sprintf("this task has ended, so skipcap_get_result will not help. Wait %d s, then call skipcap_solve again with the same arguments once. If you cannot wait, stop and tell the user to try again in %d s.", pause, pause)
		} else {
			next = fmt.Sprintf("wait %d s, then call the same tool again with the same arguments. If you cannot wait, stop and tell the user to try again in %d s.", pause, pause)
		}
	}
	if (ctx.challenge || ctx.awsWafChallenge || ctx.akamaiOneShot) && ctx.taskFailed && action != actionStop {
		reloadNext := nextChallenge
		switch {
		case ctx.awsWafChallenge:
			reloadNext = nextAwsWafChallenge
		case ctx.akamaiOneShot:
			reloadNext = nextAkamaiOneShot
		}
		// Single-use challenge parameters never go again with the same values.
		if action == actionFix {
			base := strings.TrimSuffix(next, " then call skipcap_solve again.")
			base = strings.TrimSuffix(base, " and call skipcap_solve again.")
			base = strings.TrimRight(base, ",;. ")
			next = base + "; then " + reloadNext
		} else {
			next = reloadNext
		}
		action = actionFix
	}
	return &toolError{Code: code, Message: text.what, Next: next, Action: action}
}

// Codes of this server: no task is created and nothing is charged.

func errMissingKey() *toolError {
	return &toolError{
		Code:    "missing_api_key",
		Message: "no API key is set.",
		Next:    "stop. Only the user can fix this: ask them to add SKIPCAP_API_KEY to the skipcap server settings in their MCP client and restart it. No tool can set the key.",
		Action:  actionStop,
	}
}

func errArguments(what string) *toolError {
	return &toolError{Code: "invalid_arguments", Message: what, Next: nextFixArgs, Action: actionFix}
}

func errForeignSiteKey() *toolError {
	return &toolError{
		Code:    "site_key_mismatch",
		Message: "this site key is not a reCAPTCHA, Cloudflare Turnstile or hCaptcha key, so no task was created and nothing was charged.",
		Next:    "do not send this widget again with another type; tell the user that SkipCap cannot solve this CAPTCHA.",
		Action:  actionStop,
	}
}

func errOtherKind(looksLike, useType string) *toolError {
	return &toolError{
		Code:    "site_key_mismatch",
		Message: "this site key looks like a " + looksLike + " key, so no task was created and nothing was charged.",
		Next:    "call skipcap_solve with type " + useType + ".",
		Action:  actionFix,
	}
}

func errImageNotFound(path string) *toolError {
	return &toolError{Code: "image_not_found", Message: "no file at " + clip(path, 300) + ".", Next: "pass the absolute path of the file.", Action: actionFix}
}

func errImageFormat() *toolError {
	return &toolError{
		Code:    "image_format",
		Message: "the file is not a PNG, JPEG or GIF picture.",
		Next:    "save the CAPTCHA as PNG (for example a screenshot of it) and pass that file.",
		Action:  actionFix,
	}
}

func errImageDownload(reason string) *toolError {
	return &toolError{
		Code:    "image_download_failed",
		Message: "the picture at image_url could not be downloaded (" + reason + ").",
		Next:    "save the picture to a file and use image_path.",
		Action:  actionFix,
	}
}

func errSessionLimit(sent int) *toolError {
	return &toolError{
		Code:    "session_limit_reached",
		Message: fmt.Sprintf("this session has sent %d tasks, the limit the user set for this server.", sent),
		Next:    "stop and ask the user whether to continue; only the user can raise SKIPCAP_MAX_TASKS in the server settings.",
		Action:  actionStop,
	}
}

// errTooManyUnread: the session keeps maxTracked tasks without a read result.
func errTooManyUnread() *toolError {
	return &toolError{
		Code:    codeTooManyUnread,
		Message: fmt.Sprintf("this session has %d tasks whose result has not been read, so no new task was sent.", maxTracked),
		Next:    "call skipcap_balance for the task_ids whose outcome is not known and read each with skipcap_get_result; a task frees its place once its result is read. Do not send CAPTCHAs again before that. If the results cannot be read, ask the user to restart the SkipCap server.",
		Action:  actionStop,
	}
}

const (
	codeTooManyUnread   = "too_many_unread_tasks"
	codeBusy            = "busy"
	codeRepeatMayCharge = "repeat_may_charge"
)

func errSameCallBusy() *toolError {
	// No promise of a safe repeat: once that task has ended, the same values
	// make a new paid task.
	return &toolError{
		Code:    codeBusy,
		Message: "the same CAPTCHA is being sent by another call right now; that call returns its answer.",
		Next:    "use the answer of that other call and do not call skipcap_solve again for this CAPTCHA. If that call ended without a task_id, call skipcap_balance to see tasks whose outcome is not known.",
		Action:  actionWait,
	}
}

// errRepeatMayCharge: the first send got no answer longer ago than the API
// keeps its Idempotency-Key, so a repeat is not promised to reuse its task.
func errRepeatMayCharge() *toolError {
	return &toolError{
		Code:    codeRepeatMayCharge,
		Message: "an earlier send of the same arguments got no answer more than 23 hours ago, so a task for them may exist and may be charged; sending them again now may create a new paid task.",
		Next:    "stop and tell the user that this CAPTCHA may have been charged without an answer and that sending it again may be charged again. Only if the user says yes, call skipcap_solve with the same arguments and new_task_ok true.",
		Action:  actionStop,
	}
}

func errCancelled(taskID string) *toolError {
	next := "call skipcap_get_result with this task_id to get the answer."
	if taskID == "" {
		// Reuse holds only while this server process runs, so it is not promised.
		next = "call skipcap_balance to see whether a task was sent without an answer and what to do with it; a new skipcap_solve may create a new task, which may be charged."
	}
	return &toolError{Code: "cancelled", Message: "the call was cancelled.", Next: next, Action: actionFix}
}

// errRefusedAfterLostAnswer: the API refused a repeat, but the first submit
// of the same call got no answer, so its task may exist.
const nextLostAnswer = "call skipcap_balance to see tasks whose outcome is not known, and tell the user that this CAPTCHA may have been charged without an answer; do not send it again with other values before that."

const lostAnswerNote = " An earlier send of the same arguments got no answer, so a task for them may exist and may be charged."

// withLostNote is e with lostAnswerNote added once.
func withLostNote(e *toolError) *toolError {
	if strings.Contains(e.Message, lostAnswerNote) {
		return e
	}
	said := *e
	said.Message += lostAnswerNote
	return &said
}

func errRefusedAfterLostAnswer(e *toolError) *toolError {
	return &toolError{
		Code:      e.Code,
		Message:   e.Message + lostAnswerNote,
		Next:      nextLostAnswer,
		Action:    actionStop,
		RequestID: e.RequestID,
	}
}

func errUnreachable(status int) *toolError {
	what := "the SkipCap API did not answer."
	if status > 0 {
		what = fmt.Sprintf("the SkipCap API answered with HTTP %d.", status)
	}
	return &toolError{
		Code:    "api_unreachable",
		Message: what,
		Next:    fmt.Sprintf("wait %d s, then call the same tool again with the same arguments. If it keeps failing, tell the user to check the internet connection of this computer.", defaultPause),
		Action:  actionWait,
	}
}

// fieldList names arguments in messages: "site_key and page_url".
func fieldList(names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// clip shortens an echo of agent input so that an answer stays small.
func clip(value string, limit int) string {
	if utf8.RuneCountInString(value) <= limit {
		return value
	}
	return string([]rune(value)[:limit]) + "..."
}

// clipBytes cuts text to at most limit bytes on a character boundary.
func clipBytes(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	cut := limit - len("...")
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut] + "..."
}
