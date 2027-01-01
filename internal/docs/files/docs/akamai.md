# Solving Akamai Web checks in your HTTP session

When your HTTP client encounters Akamai Bot Manager checks (`sensor_v3`, `sensor_v2`, `sbsd`, `interstitial`, or `sec_cpt`), pass the captured scripts or challenge parameters to `POST /api/solve` with type `akamai_web` while keeping requests, proxies, and cookies under your control.

## Supported families and session model

`akamai_web` generates the next challenge payload from the inputs your HTTP client captured for the current step. Set `material.family` to `sensor_v3`, `sensor_v2`, `sbsd`, `interstitial`, or `sec_cpt`.

Every completed task returns a JSON-encoded string in `answer` carrying `payload`, `cookies`, optional `removed_cookies`, `next_context`, and `captured_posts`. Your client applies those updates and sends follow-up requests through its own proxy and exact headers.

## What to capture from your session

Keep the request headers consistent with what the target site saw:

- The full `http(s)` target `page_url` and exact session `user_agent`, `accept_language`, and domain `cookies`.
- For script-driven flows (`sensor_v3`, `sensor_v2`, `sbsd`, `interstitial`): pass `material.script_url` and ordered `{ src, code }` objects in `material.script_units` (or `material.script` / `material.script_hash` / `material.context` for subsequent steps).
- When a script calls auxiliary same-session subresources, pass up to 32 `{ url_contains, status, body, content_type? }` local HTTP responses in `material.xhr_overrides`.
- Optional `material.profile` (`mac159`, `mac154`, `win152`, `mac146`, `win146`, etc.). Script flows default to `mac154` when omitted; if you also send `user_agent` or `accept_language`, it must match that `profile` (or omit both headers to use the profile defaults).
- For HTTP 428 `sec_cpt` responses: set `material.family: "sec_cpt"` and pass `token`, `nonce`, `timestamp`, `difficulty`, and `count` in `material.sec_cpt_challenge` plus `material.sec_cpt_cookie` (`cpu` in `sec_cpt_challenge` must be omitted or `false`).
- Rate limits return `HTTP 429` (`ERROR_RATE_LIMIT`, without `Retry-After` on `POST /api/solve` and `POST /api/submit`, or with `Retry-After` on `GET /api/result`). Reduce concurrency, back off before retrying, and honor `Retry-After` when present.
- Keep `page_url`, `material.script_url`, `material.profile`, `user_agent`, `accept_language`, and `material.client_ip` (present or omitted) identical across every `material.context` step (`180 s` lifetime, up to `8` steps), and include `material.script_units` alongside `material.context` so continuation stays self-contained.

## Request and response

Send `akamai_web` tasks to `POST /api/solve` for a direct `completed` or `failed` response, or submit via `POST /api/submit` and poll `GET /api/result` with `task_id` and `wait=60` until `status` is `completed` or `failed`.

- `Authorization: Bearer` (Required: Yes): Your API token from the dashboard.
- `type: "akamai_web"` (Required: Yes): Always `akamai_web`.
- `page_url` (Required: Yes for script flows; optional for `sec_cpt`): Full `http(s)` address of the protected page.
- `material.family` (Required: Yes): Required. Flow family: `sensor_v3`, `sensor_v2`, `sbsd`, `interstitial` or `sec_cpt`.
- `user_agent` (Required: No): Optional, recommended. Exact `User-Agent` header of your HTTP client session.
- `accept_language` (Required: No): Optional, recommended. Exact `Accept-Language` header of your HTTP client session.
- `cookies` (Required: No): Optional. Object of current cookie name/value pairs held by your client for the domain.
- `material.profile` (Required: No): Optional. Supported preset browser header profile (`mac159`, `win152`, `mac146`, `win146`, etc.); must match `user_agent` and `accept_language` if set.
- `material.script_units` (Required: No): Optional. Ordered array of `{ src, code }` script units captured from the page when scripts span multiple tags or dynamic chunks.
- `material.xhr_overrides` (Required: No): Optional. Up to 32 `{ url_contains, status, body, content_type? }` local HTTP responses when the script expects a synchronous or subresource endpoint response.
- `material.script` (Required: No): Optional. Raw inline/external JavaScript source when sending a single script instead of `script_units`, `script_hash` or `context`.
- `material.script_hash` (Required: No): Optional. 64-character lowercase SHA-256 digest returned by an earlier step to reuse the same script source.
- `material.script_url` (Required: Yes for script flows): Required for script flows. Full `http(s)` URL of the challenge script.
- `material.context` (Required: No): Optional. Opaque continuation token (`next_context`) returned by the previous step of the same flow.
- `material.abck` (Required: No): Optional. Current `_abck` cookie value (or empty string to signal removal).
- `material.bmsz` (Required: No): Optional. Current `bm_sz` cookie value (or empty string to signal removal).
- `material.sbsd_o` (Required: No): Optional. Current `sbsd_o` cookie value (or empty string to signal removal).
- `material.uuid` (Required: No): Optional. Script UUID parameter captured from the page.
- `material.client_ip` (Required: No): Optional. Client egress IPv4 or IPv6 address associated with your session.

### POST /api/solve

```sh
curl https://api.skipcap.io/api/solve \
  -H "Authorization: Bearer YOUR_API_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "type": "akamai_web",
    "page_url": "https://example.com/login",
    "user_agent": "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/159.0.0.0 Safari/537.36",
    "accept_language": "en-US,en;q=0.9",
    "cookies": {
      "bm_sz": "example-bm-sz"
    },
    "material": {
      "family": "sensor_v3",
      "profile": "mac159",
      "script_url": "https://example.com/akam/sensor.js",
      "script_units": [
        {
          "src": "https://example.com/akam/sensor.js",
          "code": "/* site challenge script */"
        }
      ],
      "xhr_overrides": [
        {
          "url_contains": "/aux/config",
          "status": 200,
          "body": "ok",
          "content_type": "text/plain"
        }
      ]
    }
  }'
```

```json
{
  "task_id": "20261020153045.123456789",
  "status": "completed",
  "answer": "{\"payload\":\"2;1;0;...sensor-payload...\",\"next_context\":\"step-context-token\",\"step\":1,\"cookies\":{\"_abck\":\"updated-abck-cookie\"}}",
  "billing": {
    "charged": true
  }
}
```

### GET /api/result

```sh
curl "https://api.skipcap.io/api/result?task_id=20261020153045.123456789&wait=60" \
  -H "Authorization: Bearer YOUR_API_TOKEN"
```

```json
{
  "task_id": "20261020153045.123456789",
  "status": "completed",
  "answer": "{\"payload\":\"2;1;0;...sensor-payload...\",\"next_context\":\"step-context-token\",\"step\":1,\"cookies\":{\"_abck\":\"updated-abck-cookie\"}}",
  "billing": {
    "charged": true
  }
}
```

## Apply the step answer

Parse `answer` from JSON, update your session cookie jar from `cookies` (and drop `removed_cookies`), and POST `payload` with the same `User-Agent`, `Accept-Language`, and exit IP:

1. Parse `answer` as JSON to inspect `payload`, `cookies`, `next_context`, and `captured_posts`.
2. Update your HTTP client cookie jar with any values returned in `cookies` (and drop any named in `removed_cookies`).
3. POST `payload` (or follow the requests listed in `captured_posts`) to the target endpoint using your own HTTP session, proxy, `user_agent` and `accept_language`.
4. If the target requires multiple follow-up requests, pass `next_context` as `material.context` alongside updated cookies, keep `page_url`, `script_url`, `profile`, `user_agent`, `accept_language` and `client_ip` identical across steps (each `next_context` lives 180 s, up to 8 steps), and include `material.script_units` when using split scripts.

```js
// Parse answer JSON, store updated cookies, and post sensor_data with the same headers
const result = JSON.parse(answer);
postBody = { sensor_data: result.payload };
nextContext = result.next_context;
```

## Complete examples in Python

The first program fetches the target script in a `requests.Session`, sends a `sensor_v3` step with `script_units` and `xhr_overrides` via `SkipCap().akamai_web(...)`, and applies the returned cookies back to the session.

Export `SKIPCAP_API_KEY`, adapt the script capture to your target page, and pass `answer['next_context']` as `material.context` on multi-step flows:

```sh
python3 -m pip install skipcap requests
```

```python
"""Solve an Akamai Web sensor step (with optional xhr_overrides) using the Python SDK."""

import json
import requests
from skipcap import AkamaiMaterial, AkamaiScriptUnit, AkamaiXhrOverride, SkipCap

TARGET_URL = "https://example.com/login"
USER_AGENT = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/159.0.0.0 Safari/537.36"
ACCEPT_LANGUAGE = "en-US,en;q=0.9"


def main() -> None:
    session = requests.Session()
    session.headers.update(
        {"User-Agent": USER_AGENT, "Accept-Language": ACCEPT_LANGUAGE}
    )

    session.get(TARGET_URL, timeout=30)  # initialize session cookies
    script_url = "https://example.com/akam/sensor.js"
    script_res = session.get(script_url, timeout=30)
    # Capture ordered script units (and any auxiliary subresource bodies) from the session:
    script_units = [AkamaiScriptUnit(src=script_url, code=script_res.text)]
    xhr_overrides = [
        AkamaiXhrOverride(
            url_contains="/aux/config",
            status=200,
            body='{"ok":true}',
            content_type="application/json",
        )
    ]

    with SkipCap() as client:  # reads SKIPCAP_API_KEY from the environment
        solution = client.akamai_web(
            page_url=TARGET_URL,
            user_agent=USER_AGENT,
            accept_language=ACCEPT_LANGUAGE,
            cookies=session.cookies.get_dict(),
            material=AkamaiMaterial(
                family="sensor_v3",
                profile="mac159",
                script_url=script_url,
                script_units=script_units,
                xhr_overrides=xhr_overrides,
            ),
        )

    answer = json.loads(solution.answer)
    for name, value in (answer.get("cookies") or {}).items():
        session.cookies.set(name, value)

    print("Step payload ready, bytes:", len(answer.get("payload", "")))
    print("Next context present:", bool(answer.get("next_context")))


if __name__ == "__main__":
    main()
```

### Solving HTTP 428 sec_cpt proof-of-work

When the target responds with HTTP 428 containing a `sec_cpt` challenge object (`token`, `nonce`, `timestamp`, `difficulty`, `count`) and `sec_cpt` cookie, send `family: "sec_cpt"` and submit the solved `payload` to `/_sec/verify`:

```python
"""Solve an HTTP 428 sec_cpt proof-of-work challenge using the Python SDK."""

import json
from skipcap import AkamaiMaterial, AkamaiSecCptChallenge, SkipCap

TARGET_URL = "https://example.com/login"

challenge = AkamaiSecCptChallenge(
    token="sec-cpt-token",
    nonce="sec-cpt-nonce",
    timestamp=1700000000,
    difficulty=1000,
    count=1,
)

with SkipCap() as client:  # reads SKIPCAP_API_KEY from the environment
    solution = client.akamai_web(
        page_url=TARGET_URL,
        material=AkamaiMaterial(
            family="sec_cpt",
            sec_cpt_challenge=challenge,
            sec_cpt_cookie="example-seed~sig",
        ),
    )

solved = json.loads(solution.answer)
verify_body = json.loads(solved["payload"])
print("Ready for /_sec/verify:", list(verify_body.keys()))
```

## Errors and what to do

Invalid fields (such as missing `material`, missing `page_url` / `material.script_url` on script flows, unknown `material.family`, or mismatched `profile`) return HTTP 422 before creating a task. Failed solves return structured details without charging your balance; every code is in [Troubleshooting](https://skipcap.io/docs/troubleshooting.md).

- [`missing_akamai_params`](https://skipcap.io/docs/errors/missing_akamai_params.md): `material` (`family` and its matching inputs) is missing, or `page_url` / `material.script_url` is missing for a script flow.
- [`unsupported_flow_family`](https://skipcap.io/docs/errors/unsupported_flow_family.md): `material.family` is not one of `sensor_v3`, `sensor_v2`, `sbsd`, `interstitial` or `sec_cpt`.
- [`invalid_params`](https://skipcap.io/docs/errors/invalid_params.md): A field in the request or `material` failed validation (for example mismatched `profile`, malformed `xhr_overrides` or oversized input).
- [`akamai_not_configured`](https://skipcap.io/docs/errors/akamai_not_configured.md): Akamai Web solving is currently unavailable. Check [Supported CAPTCHA types](https://skipcap.io/en/capabilities) or contact support with the request ID.
- [`akamai_error`](https://skipcap.io/docs/errors/akamai_error.md): The task failed to build an answer from the supplied inputs. Unsolved tasks are not charged (`billing.charged` is `false`).
- [`solver_deadline_exceeded`](https://skipcap.io/docs/errors/solver_deadline_exceeded.md): Solving exceeded the step time limit before finishing. Trim or verify inputs and send a new task.
- [`invalid_page_url`](https://skipcap.io/docs/errors/invalid_page_url.md): `page_url` or `material.script_url` is malformed or not a valid `http(s)` URL without userinfo.
- [`akamai_context_expired`](https://skipcap.io/docs/errors/akamai_context_expired.md): The `material.context` token expired after its 180 s lifetime. Start a new chain from step 1.
- [`akamai_context_invalid`](https://skipcap.io/docs/errors/akamai_context_invalid.md): The `material.context` token failed session checks (`page_url`, `script_url`, `profile`, `user_agent`, `accept_language`, `client_ip`) or reached 8 steps. Keep fields identical or restart from step 1.
- [`akamai_script_unavailable`](https://skipcap.io/docs/errors/akamai_script_unavailable.md): The script for `material.script_hash` or bare `material.context` is unavailable. Send `material.script` or include `material.script_units` with `material.context`.
- [`runtime_failed`](https://skipcap.io/docs/errors/runtime_failed.md): The task did not produce an answer for this input set; send a new task. Unsolved tasks are not charged.
- [`missing_auth`](https://skipcap.io/docs/errors/missing_auth.md): The request has no `Authorization` header. Send `Authorization: Bearer YOUR_API_TOKEN` with your token from the dashboard.
- [`invalid_api_key`](https://skipcap.io/docs/errors/invalid_api_key.md): The API token is not accepted. Copy it from the dashboard again or create a new one.
- [`ERROR_RATE_LIMIT`](https://skipcap.io/docs/errors/ERROR_RATE_LIMIT.md): Too many requests. Pause, then send the request again, and make the pause longer after each attempt.
- [`no_slot_available`](https://skipcap.io/docs/errors/no_slot_available.md): The task could not be accepted right now. Send it again after a pause.
- [`internal_error`](https://skipcap.io/docs/errors/internal_error.md): Server error. Send the request again after a pause; if it repeats, write to support with the `X-Request-ID` of the response.

## Related pages

- [Akamai Bot Manager](https://skipcap.io/en/captcha-solver-api/akamai): field tables for sensor and sec_cpt, FAQ, and examples in cURL, Python, JavaScript, Go, and Rust.
- [POST /api/solve](https://skipcap.io/en/docs/api-reference/solve) and [GET /api/result](https://skipcap.io/en/docs/api-reference/getResult) in the API reference.
- [AWS WAF guide](https://skipcap.io/docs/aws-waf.md): handling `aws-waf-token` with your proxy and matching `User-Agent`.

Before you build, check the [Supported CAPTCHA types](https://skipcap.io/en/capabilities) page: an endpoint being documented does not mean the feature is available.
