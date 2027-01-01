package main

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Public MCP tool descriptions tested against testdata/tools.golden.json.

const instructions = `SkipCap solves CAPTCHAs: reCAPTCHA v2/v3 (also Enterprise), Cloudflare Turnstile and full-page check, AWS WAF, hCaptcha (also Enterprise), Akamai Web, image text, grids and text questions. Flow: skipcap_solve with type and page values (waits for answer), use it at once, then skipcap_report good or bad. If rejected: report bad, then call skipcap_solve for the current check. Each call makes at most one paid task.`

const solveDescription = `Solve one CAPTCHA and return the answer. Use it when a page shows reCAPTCHA, Cloudflare Turnstile, AWS WAF, hCaptcha or Akamai Web, or when you have a CAPTCHA image or question. A call makes at most one paid task: none when it gets the task of the same CAPTCHA already sent, or ends before sending.

Pick ` + "`type`" + `:
- recaptcha_v2: the reCAPTCHA checkbox ("I'm not a robot"), its image challenge, or invisible reCAPTCHA v2 (data-size="invisible"), also reCAPTCHA Enterprise. Marks: class g-recaptcha, a script or iframe from google.com/recaptcha or recaptcha.net. Needs site_key and page_url.
- recaptcha_v3: reCAPTCHA without a checkbox; the page loads api.js?render=KEY and calls grecaptcha.execute(KEY, {action}), and the site checks that token when the form is sent. Solve it when you send such a form yourself or the site rejected your browser's token. Needs site_key, page_url and action.
- turnstile: a Cloudflare Turnstile widget (class cf-turnstile, script from challenges.cloudflare.com), or the full-page Cloudflare check ("Just a moment..."). Needs site_key and page_url. For the full-page check also pass page_data, and data and action if the page has them.
- aws_waf: AWS WAF silent JS challenge (HTTP 202, x-amzn-waf-action: challenge) or interactive CAPTCHA (HTTP 405, x-amzn-waf-action: captcha, window.gokuProps). Needs page_url and proxy; pass user_agent when known. Pass key, iv and context (all three together) only when opening page_url directly does not show the check.
- hcaptcha: hCaptcha checkbox, invisible (data-size="invisible"), or Enterprise (rqdata). Marks: class h-captcha, a script or iframe from hcaptcha.com, UUID site_key. Needs site_key and page_url; proxy is optional (recommended with rqdata).
- akamai_web: Akamai Web challenge payload (sensor_v2, sensor_v3, sbsd, interstitial or sec_cpt). Marks: _abck, bm_sz or ak_bmsc cookies, Akamai sensor script, /_sec/cp_challenge or sbsd challenge. Needs material (with family), plus page_url and material.script_url for script flows (or sec_cpt_challenge and sec_cpt_cookie for sec_cpt). Pass user_agent, accept_language and cookies from your client when available.
- image: distorted text in a picture. Pass the picture in image_path, image_url or image_base64.
- grid: a picture of tiles to select. Pass the picture and instructions.
- text: a question in words. Pass it in text.
Use a type only when you see its marks. A widget from another vendor is none of these types, even if it looks alike: do not send it, call skipcap_list_types or tell the user.

site_key is the data-sitekey attribute of the widget, or the k= / sitekey= / render= parameter of its script or iframe URL. page_url is the full address of the page with the widget or check.

Waits up to {WAIT} s. If the answer is not ready, the result has status "processing" and a task_id: call skipcap_get_result with it. Do not call skipcap_solve again for the same CAPTCHA.

Returns the answer: text for image and text, tiles such as click:1/4/7 for grid, an aws-waf-token cookie value for aws_waf, a JSON payload string for akamai_web, or a token for the others (and resp_key when present for Enterprise hCaptcha). A token expires soon: reCAPTCHA after 2 minutes, Turnstile after 5. If the result has user_agent, send the token with that User-Agent. After the site accepts or rejects the answer, call skipcap_report.`

const getResultDescription = `Get the answer of a task that skipcap_solve returned with status "processing". Waits up to {WAIT} s and returns as soon as the answer is ready. If it is still "processing", call it again with the same task_id. Free: it does not create a task.`

const reportDescription = `Tell SkipCap whether an answer worked on the site. Call it once per solved task after you use the answer: "good" if the site accepted it, "bad" if the site rejected it. Only for completed tasks, within 5 minutes after solving. Free.
It does not solve again. A token works only once: after a "bad" report, if the page shows a CAPTCHA again, call skipcap_solve for it.`

const balanceDescription = `Show the account balance and what this session has spent: tasks sent, solved, failed and charged, tasks whose outcome is not known yet, and the session task limit. If the balance cannot be read, it gives the link to the SkipCap dashboard instead. Free. Use it before many tasks in a row, or when the user asks about the balance or spending. In a very long session the session counters are a lower bound; the exact sums are in the account balance.`

const listTypesDescription = `List the CAPTCHA types SkipCap solves, the fields each one needs and where to find them on a page. Free, works without an API key.`

const solveInputSchema = `{
  "type": "object",
  "properties": {
    "type": {"type": "string", "enum": ["recaptcha_v2", "recaptcha_v3", "turnstile", "aws_waf", "hcaptcha", "akamai_web", "image", "grid", "text"]},
    "site_key": {"type": "string", "description": "recaptcha_v2, recaptcha_v3, turnstile, hcaptcha: the site key of the widget (UUID for hcaptcha)."},
    "page_url": {"type": "string", "description": "recaptcha_v2, recaptcha_v3, turnstile, aws_waf, hcaptcha, akamai_web (required unless material.family is sec_cpt): full http(s) address of the page with the widget or check."},
    "action": {"type": "string", "description": "recaptcha_v3: required, the action passed to grecaptcha.execute, such as login. turnstile: optional data-action."},
    "data": {"type": "string", "description": "turnstile: the cData value, if the page has one."},
    "page_data": {"type": "string", "description": "turnstile on the full-page Cloudflare check: the chlPageData value."},
    "key": {"type": "string", "description": "aws_waf, optional: window.gokuProps.key. Pass key, iv and context all together only when opening page_url directly does not show the check."},
    "iv": {"type": "string", "description": "aws_waf, optional: window.gokuProps.iv. Must be passed together with key and context."},
    "context": {"type": "string", "description": "aws_waf, optional: window.gokuProps.context. Must be passed together with key and iv."},
    "challenge_script": {"type": "string", "description": "aws_waf, optional: full http(s) URL of challenge.js when needed for an embedded integration."},
    "captcha_script": {"type": "string", "description": "aws_waf, optional: full http(s) URL of captcha.js when needed for an embedded integration."},
    "is_invisible": {"type": "boolean", "description": "hcaptcha, optional: set to true for invisible hCaptcha widgets."},
    "rqdata": {"type": "string", "description": "hcaptcha, optional: Enterprise rqdata challenge string when present on the page."},
    "domain": {"type": "string", "description": "hcaptcha, optional: custom API hostname, up to 253 bytes."},
    "fallback_to_actual_ua": {"type": "boolean", "description": "hcaptcha, optional: whether user_agent may fall back when it cannot be applied verbatim (default true)."},
    "user_agent": {"type": "string", "description": "turnstile, aws_waf, hcaptcha and akamai_web, optional: the exact User-Agent of the browser or client that will use the answer. Leave it out if you do not know it; never make one up."},
    "accept_language": {"type": "string", "description": "akamai_web, optional: exact Accept-Language header of the HTTP client."},
    "cookies": {"type": "object", "additionalProperties": {"type": "string"}, "description": "akamai_web, optional: current site cookies keyed by cookie name."},
    "material": {
      "type": "object",
      "description": "akamai_web, required: client-captured Akamai challenge inputs (family is required; script flows require page_url, script_url and script/script_hash/script_units on Step 1 or context; sec_cpt requires sec_cpt_cookie and sec_cpt_challenge).",
      "properties": {
        "family": {"type": "string", "enum": ["sensor_v2", "sensor_v3", "sbsd", "interstitial", "sec_cpt"]},
        "profile": {"type": "string", "maxLength": 64},
        "script_url": {"type": "string", "description": "Required for script flows (sensor_v2, sensor_v3, sbsd, interstitial): full http(s) URL of the challenge script without userinfo."},
        "client_ip": {"type": "string"},
        "abck": {"type": "string"},
        "bmsz": {"type": "string"},
        "sbsd_o": {"type": "string"},
        "uuid": {"type": "string"},
        "script": {"type": "string"},
        "script_hash": {"type": "string", "pattern": "^[0-9a-f]{64}$"},
        "context": {"type": "string"},
        "script_units": {
          "type": "array",
          "maxItems": 32,
          "items": {
            "type": "object",
            "properties": {"src": {"type": "string", "maxLength": 4096}, "code": {"type": "string"}},
            "required": ["src", "code"]
          }
        },
        "xhr_overrides": {
          "type": "array",
          "maxItems": 32,
          "items": {
            "type": "object",
            "properties": {
              "url_contains": {"type": "string", "minLength": 1, "maxLength": 2048},
              "status": {"type": "integer", "minimum": 100, "maximum": 599},
              "body": {"type": "string"},
              "content_type": {"type": "string", "maxLength": 256}
            },
            "required": ["url_contains", "status", "body"]
          }
        },
        "sec_cpt_challenge": {
          "type": "object",
          "properties": {
            "token": {"type": "string", "minLength": 1, "maxLength": 8192},
            "timestamp": {"type": "integer", "minimum": 1},
            "nonce": {"type": "string", "minLength": 1, "maxLength": 8192},
            "difficulty": {"type": "integer", "minimum": 1, "maximum": 50000},
            "count": {"type": "integer", "minimum": 1, "maximum": 4},
            "timeout_ms": {"type": "integer", "minimum": 0, "maximum": 5000},
            "duration_sec": {"type": "integer", "minimum": 0, "maximum": 30},
            "cpu": {"type": "boolean", "const": false, "description": "Must be omitted or false."}
          },
          "required": ["token", "timestamp", "nonce", "difficulty", "count"]
        },
        "sec_cpt_cookie": {"type": "string", "maxLength": 65536},
        "timer_ticks": {"type": "integer", "minimum": 0},
        "mouse_rounds": {"type": "integer", "minimum": 0},
        "interaction_rounds": {"type": "integer", "minimum": 0},
        "capture_aux_xhr": {"type": "boolean"},
        "emit_judge_probe": {"type": "boolean"}
      },
      "required": ["family"]
    },
    "proxy": {
      "type": "object",
      "description": "aws_waf: required. recaptcha_v2, turnstile and hcaptcha: optional (recommended for hcaptcha Enterprise rqdata), when the site must see the same IP address as your browser.",
      "properties": {
        "type": {"type": "string", "enum": ["http", "https", "socks4", "socks5"]},
        "host": {"type": "string"},
        "port": {"type": "integer", "minimum": 1, "maximum": 65535},
        "login": {"type": "string"},
        "password": {"type": "string"}
      },
      "required": ["type", "host", "port"]
    },
    "image_path": {"type": "string", "description": "image and grid: absolute path to a PNG, JPEG or GIF file on this computer, such as /home/me/project/captcha.png. Turn ./captcha.png into an absolute path first: the server may run in another folder."},
    "image_url": {"type": "string", "description": "image and grid: http(s) address of the picture. If the picture only loads with the page's cookies, save it to a file and use image_path."},
    "image_base64": {"type": "string", "description": "image and grid: the whole picture in Base64, or the whole data:image/... URI from the page as is. Never shorten it. For a file on disk use image_path instead."},
    "instructions": {"type": "string", "maxLength": 140, "description": "grid: what to select, such as 'Select all images with a bus'. image and text: optional hint. Up to 140 characters."},
    "rows": {"type": "integer", "minimum": 1, "description": "grid: number of tile rows, if known."},
    "cols": {"type": "integer", "minimum": 1, "description": "grid: number of tile columns, if known."},
    "text": {"type": "string", "description": "text: the question."},
    "case_sensitive": {"type": "boolean", "description": "image: the answer is case-sensitive."},
    "new_task_ok": {"type": "boolean", "description": "Leave it out. Set it to true only when a SkipCap result says that these arguments need new_task_ok for a new task, and only after the user has said yes to a new task that may be charged."}
  },
  "required": ["type"]
}`

// endedTaskLine heads the result of a call that got a task of the same
// arguments which has ended (stateEnded): repeating does not make a new one.
const endedTaskLine = "This CAPTCHA already has task %s, which has ended; this is its result. A new task for the same arguments needs new_task_ok true: set it only after the user has said yes to a new task that may be charged.\n"

// The same output schema for every task tool; an error result fills error.
const taskOutputSchema = `{
  "type": "object",
  "properties": {
    "status": {"type": "string", "enum": ["completed", "processing"]},
    "task_id": {"type": "string"},
    "type": {"type": "string"},
    "answer": {"type": "string"},
    "user_agent": {"type": "string"},
    "resp_key": {"type": "string"},
    "solve_time_ms": {"type": "integer"},
    "charged": {"type": "boolean"},
    "next": {"type": "string"},
    "error": {"$ref": "#/$defs/error"}
  },
  "$defs": {
    "error": {
      "type": "object",
      "properties": {
        "code": {"type": "string"},
        "message": {"type": "string"},
        "next": {"type": "string"},
        "action": {"type": "string", "enum": ["fix", "same_once", "wait", "stop"]},
        "request_id": {"type": "string"}
      },
      "required": ["code", "message", "next", "action"]
    }
  }
}`

const getResultInputSchema = `{
  "type": "object",
  "properties": {
    "task_id": {"type": "string", "description": "task_id from skipcap_solve."}
  },
  "required": ["task_id"]
}`

const reportInputSchema = `{
  "type": "object",
  "properties": {
    "task_id": {"type": "string", "description": "task_id from skipcap_solve."},
    "result": {"type": "string", "enum": ["good", "bad"]}
  },
  "required": ["task_id", "result"]
}`

const reportOutputSchema = `{
  "type": "object",
  "properties": {
    "task_id": {"type": "string"},
    "result": {"type": "string"},
    "next": {"type": "string"},
    "error": {"type": "object"}
  }
}`

const listTypesOutputSchema = `{
  "type": "object",
  "properties": {
    "types": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "type": {"type": "string"},
          "name": {"type": "string"},
          "status": {"type": "string"},
          "needs": {"type": "string"},
          "optional": {"type": "string"},
          "marks": {"type": "string"},
          "values": {"type": "string"},
          "answer": {"type": "string"}
        },
        "required": ["type", "name", "status", "needs", "marks", "values", "answer"]
      }
    },
    "documentation": {"type": "string"}
  },
  "required": ["types", "documentation"]
}`

const emptyInputSchema = `{"type": "object", "properties": {}}`

const balanceOutputSchema = `{
  "type": "object",
  "properties": {
    "balance": {
      "type": "object",
      "properties": {
        "limited": {"type": "boolean"},
        "currency": {"type": "string"},
        "available": {"type": "string"},
        "real": {"type": "string"},
        "bonus": {"type": "string"},
        "frozen": {"type": "string"},
        "bonus_expires_at": {"type": "string", "description": "When the part of the bonus in bonus_expiring expires (RFC 3339, UTC)."},
        "bonus_expiring": {"type": "string", "description": "The part of the bonus, in USD, that expires at bonus_expires_at; the rest of the bonus does not expire then."}
      },
      "required": ["limited"]
    },
    "session": {
      "type": "object",
      "properties": {
        "sent": {"type": "integer"},
        "completed": {"type": "integer"},
        "failed": {"type": "integer"},
        "charged": {"type": "integer"},
        "unknown": {"type": "integer"},
        "unknown_task_ids": {"type": "array", "items": {"type": "string"}},
        "unknown_without_task_id": {"type": "integer"},
        "limit": {"type": "integer"},
        "left": {"type": "integer"}
      },
      "required": ["sent", "completed", "failed", "charged", "unknown"]
    },
    "next": {"type": "string"}
  },
  "required": ["session", "next"]
}`

func withWindow(text string, window time.Duration) string {
	return strings.ReplaceAll(text, "{WAIT}", strconv.Itoa(int(window/time.Second)))
}

func boolPtr(v bool) *bool { return &v }

// toolDefinitions returns the tools in the order of tools.md.
func toolDefinitions(window time.Duration) []*mcp.Tool {
	return []*mcp.Tool{
		{
			Name:         "skipcap_solve",
			Title:        "Solve a CAPTCHA",
			Description:  withWindow(solveDescription, window),
			InputSchema:  json.RawMessage(solveInputSchema),
			OutputSchema: json.RawMessage(taskOutputSchema),
			Annotations: &mcp.ToolAnnotations{
				Title:           "Solve a CAPTCHA",
				ReadOnlyHint:    false,
				DestructiveHint: boolPtr(false),
				IdempotentHint:  false,
				OpenWorldHint:   boolPtr(true),
			},
		},
		{
			Name:         "skipcap_get_result",
			Title:        "Get a task result",
			Description:  withWindow(getResultDescription, window),
			InputSchema:  json.RawMessage(getResultInputSchema),
			OutputSchema: json.RawMessage(taskOutputSchema),
			Annotations: &mcp.ToolAnnotations{
				Title:         "Get a task result",
				ReadOnlyHint:  true,
				OpenWorldHint: boolPtr(true),
			},
		},
		{
			Name:         "skipcap_report",
			Title:        "Report whether an answer worked",
			Description:  reportDescription,
			InputSchema:  json.RawMessage(reportInputSchema),
			OutputSchema: json.RawMessage(reportOutputSchema),
			Annotations: &mcp.ToolAnnotations{
				Title:           "Report whether an answer worked",
				ReadOnlyHint:    false,
				DestructiveHint: boolPtr(false),
				IdempotentHint:  true,
				OpenWorldHint:   boolPtr(true),
			},
		},
		{
			Name:         "skipcap_balance",
			Title:        "Show balance and session spending",
			Description:  balanceDescription,
			InputSchema:  json.RawMessage(emptyInputSchema),
			OutputSchema: json.RawMessage(balanceOutputSchema),
			Annotations: &mcp.ToolAnnotations{
				Title:         "Show balance and session spending",
				ReadOnlyHint:  true,
				OpenWorldHint: boolPtr(true),
			},
		},
		{
			Name:         "skipcap_list_types",
			Title:        "List CAPTCHA types",
			Description:  listTypesDescription,
			InputSchema:  json.RawMessage(emptyInputSchema),
			OutputSchema: json.RawMessage(listTypesOutputSchema),
			Annotations: &mcp.ToolAnnotations{
				Title:         "List CAPTCHA types",
				ReadOnlyHint:  true,
				OpenWorldHint: boolPtr(false),
			},
		},
	}
}
