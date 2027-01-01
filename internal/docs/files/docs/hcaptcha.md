# Solving hCaptcha checkbox, invisible, and Enterprise

When a page renders an hCaptcha widget, send its UUID `site_key` and page URL to `POST /api/solve` — proxyless by default, or with your own `options.proxy` for Enterprise `rqdata` and strict targets.

## Checkbox, invisible, and Enterprise

All three hCaptcha modes use the same task type: `hcaptcha`. A standard checkbox challenge needs only `site_key` and `website_url` (or `page_url`). Invisible widgets add `options.is_invisible: true`, and Enterprise challenges pass `options.enterprise_payload: { "rqdata": "..." }`.

Every completed response returns the token in `answer` and the effective `User-Agent` in `metadata.user_agent`. Enterprise tasks may also return `metadata.resp_key` alongside the token.

## What to read from the target page

Inspect the page markup and script calls before submitting a task:

- The 36-character UUID in `data-sitekey` (or passed to `hcaptcha.render(...)` / `hcaptcha.execute(...)`).
- The full public `http(s)` URL of the page as `website_url` (or `page_url`); `#...` hash fragments are ignored.
- Optional `options.proxy` (`http`, `https`, `socks4` or `socks5`): proxyless is the default, and your own proxy is recommended for Enterprise `rqdata` tasks and strict targets.
- Optional `options.is_invisible: true` for invisible widgets and `options.enterprise_payload: { "rqdata": "..." }` (up to 8192 bytes) when the site supplies `rqdata`.
- Optional `options.domain` (custom API hostname up to 253 bytes), `options.user_agent` (up to 512 bytes), and `options.fallback_to_actual_ua` (defaults to `true`).

## Request and response

Send the task to `POST /api/solve`: the response returns `answer`, `metadata.user_agent`, and optional `metadata.resp_key`. If `POST /api/solve` returns HTTP 504 `solve_timeout`, immediately poll `GET /api/result` with the returned `task_id` and `wait=60` until `status` is `completed` or `failed`.

- `Authorization: Bearer` (Required: Yes): Your API token from the dashboard.
- `type: "hcaptcha"` (Required: Yes): Always `hcaptcha`.
- `site_key` (Required: Yes): Required. The hCaptcha widget site key as a 36-character UUID.
- `website_url` (Required: Yes): Required. Full public `http(s)` address of the protected page (`page_url` is accepted as an alias; `#...` fragments are ignored).
- `options.proxy` (Required: No): Optional. Your proxy as an object: `type` (`http`, `https`, `socks4` or `socks5`), `host`, and `port`, plus `login` and `password` together when needed. Recommended for Enterprise `rqdata` tasks and strict targets.
- `options.is_invisible` (Required: No): Optional. Set to `true` for invisible hCaptcha widgets.
- `options.enterprise_payload` (Required: No): Optional. Enterprise payload object, for example `{ "rqdata": "..." }` (`rqdata` up to 8192 bytes without control characters). Passing this object enables Enterprise mode.
- `options.domain` (Required: No): Optional. Custom API hostname (for example `hcaptcha.com`), up to 253 bytes.
- `options.user_agent` (Required: No): Optional. Custom `User-Agent` (up to 512 bytes, no control characters). Effective value is returned in `metadata.user_agent`.
- `options.fallback_to_actual_ua` (Required: No): Optional. Whether `metadata.user_agent` may fall back if a custom `user_agent` cannot be applied verbatim. Defaults to `true`.

### POST /api/solve

```sh
curl https://api.skipcap.io/api/solve \
  -H "Authorization: Bearer YOUR_API_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "type": "hcaptcha",
    "site_key": "10000000-ffff-ffff-ffff-000000000001",
    "website_url": "https://example.com/login"
  }'
```

```json
{
  "task_id": "20261020153045.123456789",
  "status": "completed",
  "answer": "P1_DUMMY.HCAPTCHA.TOKEN…",
  "metadata": {
    "user_agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/136.0.0.0 Safari/537.36"
  },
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
  "answer": "P1_DUMMY.HCAPTCHA.TOKEN…",
  "metadata": {
    "user_agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/136.0.0.0 Safari/537.36"
  },
  "billing": {
    "charged": true
  }
}
```

### POST /api/solve

```sh
curl https://api.skipcap.io/api/solve \
  -H "Authorization: Bearer YOUR_API_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "type": "hcaptcha",
    "site_key": "10000000-ffff-ffff-ffff-000000000001",
    "website_url": "https://example.com/login",
    "options": {
      "proxy": {
        "type": "socks5",
        "host": "proxy.example.com",
        "port": 1080,
        "login": "login",
        "password": "password"
      }
    }
  }'
```

```json
{
  "task_id": "20261020153045.123456789",
  "status": "completed",
  "answer": "P1_DUMMY.HCAPTCHA.TOKEN…",
  "metadata": {
    "user_agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/136.0.0.0 Safari/537.36"
  },
  "billing": {
    "charged": true
  }
}
```

## Apply the hCaptcha token

Place the token into the widget field (or invoke its callback) and keep `User-Agent` aligned when sending it over HTTP:

1. Write `answer` into the form's `h-captcha-response` field (and `g-recaptcha-response` if the page reads that alias).
2. If the widget specifies `data-callback`, invoke that callback with `answer` instead of double-submitting the form.
3. When sending the token over HTTP, use the exact `User-Agent` from `metadata.user_agent` and the same proxy if you passed `options.proxy`.
4. For Enterprise flows that expect a response key alongside the token, forward `metadata.resp_key` when present.

```js
// Place the token in the widget response field and match User-Agent
document.querySelector('[name="h-captcha-response"]').value = answer;
headers = { "User-Agent": metadata.user_agent };
```

## Complete example in Python and Playwright

The REST example below calls `POST /api/solve` with `requests`, falls back to `GET /api/result?wait=60` on HTTP 504 `solve_timeout`, and prints the token length, effective `User-Agent`, and whether Enterprise `resp_key` was returned.

Save it as `solve_hcaptcha.py`, export `SKIPCAP_API_KEY`, replace `SITE_KEY` and `TARGET_URL` with your target values, and run `python3 solve_hcaptcha.py`. Uncomment `PROXY`, `is_invisible`, or `enterprise_payload` as needed.

```sh
python3 -m pip install requests
```

```python
"""Solve an hCaptcha challenge over REST with optional proxy and Enterprise rqdata."""

import os
import requests

API_BASE = "https://api.skipcap.io"
API_TOKEN = os.environ["SKIPCAP_API_KEY"]

SITE_KEY = "10000000-ffff-ffff-ffff-000000000001"
TARGET_URL = "https://example.com/login"
USER_AGENT = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/136.0.0.0 Safari/537.36"

# Optional: recommended for Enterprise rqdata tasks and strict targets.
PROXY = None
# PROXY = {
#     "type": "http",
#     "host": "proxy.example.com",
#     "port": 8080,
#     "login": "login",
#     "password": "password",
# }


def wait_for_result(session: requests.Session, task_id: str) -> dict[str, object]:
    while True:
        res = session.get(
            f"{API_BASE}/api/result",
            params={"task_id": task_id, "wait": 60},
            timeout=75,
        )
        data = res.json()
        if data.get("status") != "processing":
            return data


def main() -> None:
    options: dict[str, object] = {
        "user_agent": USER_AGENT,
        "fallback_to_actual_ua": True,
        # "is_invisible": True,
        # "enterprise_payload": {"rqdata": "RQDATA_FROM_TARGET_PAGE"},
        # "domain": "hcaptcha.com",
    }
    if PROXY is not None:
        options["proxy"] = PROXY

    payload = {
        "type": "hcaptcha",
        "site_key": SITE_KEY,
        "website_url": TARGET_URL,
        "options": options,
    }

    with requests.Session() as session:
        session.headers["Authorization"] = f"Bearer {API_TOKEN}"
        res = session.post(f"{API_BASE}/api/solve", json=payload, timeout=75)
        data = res.json()
        if res.status_code == 504 and data.get("task_id"):
            data = wait_for_result(session, str(data["task_id"]))

        if data.get("status") != "completed":
            err = data.get("error") or {}
            raise RuntimeError(
                f"Task failed ({err.get('code') or data.get('status')}, task_id={data.get('task_id')})"
            )

        token = str(data["answer"])
        task_id = str(data["task_id"])
        metadata = data.get("metadata") if isinstance(data.get("metadata"), dict) else {}
        effective_ua = str(metadata.get("user_agent") or USER_AGENT)
        resp_key = metadata.get("resp_key")

        print("Solved token length:", len(token))
        print("User-Agent:", effective_ua)
        if resp_key:
            print("Enterprise resp_key present:", len(str(resp_key)))

        # Submit token (and resp_key if required by the target form) with effective_ua,
        # then report the outcome within 5 minutes:
        # session.post(
        #     f"{API_BASE}/api/report",
        #     json={"task_id": task_id, "result": "good"},
        #     timeout=15,
        # )


if __name__ == "__main__":
    main()
```

### Applying the hCaptcha token in Playwright

When automating a browser with Playwright, read `data-sitekey` from `.h-captcha[data-sitekey]`, request the token using `navigator.userAgent`, write it into `h-captcha-response` (and `g-recaptcha-response` if present), and invoke `data-callback` when defined:

```python
"""Read data-sitekey from Playwright, solve hCaptcha via REST, and apply the token."""

import os
import requests
from playwright.sync_api import sync_playwright

API_BASE = "https://api.skipcap.io"
API_TOKEN = os.environ["SKIPCAP_API_KEY"]
TARGET_URL = "https://example.com/login"


def solve_hcaptcha(site_key: str, website_url: str, user_agent: str) -> dict[str, object]:
    headers = {"Authorization": f"Bearer {API_TOKEN}"}
    body = {
        "type": "hcaptcha",
        "site_key": site_key,
        "website_url": website_url,
        "options": {"user_agent": user_agent},
    }
    res = requests.post(f"{API_BASE}/api/solve", headers=headers, json=body, timeout=75)
    data = res.json()
    if res.status_code == 504 and data.get("task_id"):
        task_id = data["task_id"]
        while True:
            res = requests.get(
                f"{API_BASE}/api/result",
                headers=headers,
                params={"task_id": task_id, "wait": 60},
                timeout=75,
            )
            data = res.json()
            if data.get("status") != "processing":
                break
    if data.get("status") != "completed":
        err = data.get("error") or {}
        raise RuntimeError(
            f"hCaptcha task failed ({err.get('code') or data.get('status')}, task_id={data.get('task_id')})"
        )
    return data


with sync_playwright() as p:
    browser = p.chromium.launch()
    try:
        context = browser.new_context()
        page = context.new_page()
        page.goto(TARGET_URL, wait_until="domcontentloaded")
        widget = page.locator(".h-captcha[data-sitekey]").first
        site_key = widget.get_attribute("data-sitekey")
        if not site_key:
            raise RuntimeError("No .h-captcha[data-sitekey] found on the page")

        ua = page.evaluate("() => navigator.userAgent")
        result = solve_hcaptcha(site_key, page.url, ua)
        token = str(result["answer"])
        callback_name = widget.get_attribute("data-callback")

        page.evaluate(
            """({ token, callbackName }) => {
                const widget = document.querySelector(".h-captcha[data-sitekey]");
                const scope = widget?.closest("form") || document;
                for (const name of ["h-captcha-response", "g-recaptcha-response"]) {
                    const field = scope.querySelector(`[name="${name}"]`);
                    if (field) field.value = token;
                }
                const cb = callbackName && window[callbackName];
                if (typeof cb === "function") cb(token);
            }""",
            {"token": token, "callbackName": callback_name},
        )
    finally:
        browser.close()
```

## Errors and what to do

Validation issues (such as a non-UUID `site_key` or malformed `options.proxy`) return HTTP 422 before creating a task. Every error code is documented in [Troubleshooting](https://skipcap.io/docs/troubleshooting.md).

- [`invalid_page_url`](https://skipcap.io/docs/errors/invalid_page_url.md): `website_url` (or `page_url`) is missing, malformed, or points to a non-public address.
- [`invalid_proxy`](https://skipcap.io/docs/errors/invalid_proxy.md): `options.proxy` is malformed or uses a non-public host. Send an object with `type`, `host`, and `port`, not a URL string.
- [`invalid_params`](https://skipcap.io/docs/errors/invalid_params.md): A required field is missing or invalid (for example a non-UUID `site_key`, oversized `rqdata` or `user_agent`, or an invalid `domain`).
- [`proxy_unreachable`](https://skipcap.io/docs/errors/proxy_unreachable.md): Your proxy did not respond or refused the connection. Check the proxy and credentials or try another working proxy. Check the `billing` field of the response to see whether the task was charged.
- [`hcaptcha_not_configured`](https://skipcap.io/docs/errors/hcaptcha_not_configured.md): hCaptcha solving is currently unavailable. Check [Supported CAPTCHA types](https://skipcap.io/en/capabilities) or contact support with the request ID.
- [`ERROR_CAPTCHA_UNSOLVABLE`](https://skipcap.io/docs/errors/ERROR_CAPTCHA_UNSOLVABLE.md): The challenge could not be solved. Verify the `site_key`, URL, proxy reachability, and freshness of any `rqdata` value, then send a new task.
- [`missing_auth`](https://skipcap.io/docs/errors/missing_auth.md): The request has no `Authorization` header. Send `Authorization: Bearer YOUR_API_TOKEN` with your token from the dashboard.
- [`invalid_api_key`](https://skipcap.io/docs/errors/invalid_api_key.md): The API token is not accepted. Copy it from the dashboard again or create a new one.
- [`ERROR_RATE_LIMIT`](https://skipcap.io/docs/errors/ERROR_RATE_LIMIT.md): Too many requests. Pause, then send the request again, and make the pause longer after each attempt.
- [`no_slot_available`](https://skipcap.io/docs/errors/no_slot_available.md): The task could not be accepted right now. Send it again after a pause.
- [`internal_error`](https://skipcap.io/docs/errors/internal_error.md): Server error. Send the request again after a pause; if it repeats, write to support with the `X-Request-ID` of the response.

## Related pages

- [hCaptcha](https://skipcap.io/en/captcha-solver-api/hcaptcha): field reference, FAQ, and examples in cURL, Python, JavaScript, Go, and Rust.
- [POST /api/solve](https://skipcap.io/en/docs/api-reference/solve) and [GET /api/result](https://skipcap.io/en/docs/api-reference/getResult) in the API reference.
- [AWS WAF guide](https://skipcap.io/docs/aws-waf.md): obtaining `aws-waf-token` with your proxy and matching `User-Agent`.

Before you build, check the [Supported CAPTCHA types](https://skipcap.io/en/capabilities) page: an endpoint being documented does not mean the feature is available.
