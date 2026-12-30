# Solving AWS WAF challenges and CAPTCHAs

When a site protected by AWS WAF answers with HTTP 202 or HTTP 405 instead of its content, obtain an `aws-waf-token` cookie through `POST /api/solve` with your own proxy and apply it with the matching `User-Agent`.

## Silent challenge vs. interactive CAPTCHA

AWS WAF uses two responses in front of protected routes. A silent JavaScript challenge returns HTTP 202 with `x-amzn-waf-action: challenge`; an interactive CAPTCHA returns HTTP 405 with `x-amzn-waf-action: captcha` and shows a visual task.

Both modes produce the same `aws-waf-token` cookie. You send one task type, `aws_waf`, and SkipCap returns the cookie value in `answer` along with the effective `User-Agent` in `metadata.user_agent`.

## What to check on the target response

Inspect the first response from the target URL through your proxy before creating a task:

- Response header `x-amzn-waf-action: challenge` (usually HTTP 202) or `x-amzn-waf-action: captcha` (usually HTTP 405).
- Your own proxy in `options.proxy` (`http`, `https`, `socks4` or `socks5`): required because many AWS WAF rules bind `aws-waf-token` to the client exit IP.
- `options.user_agent`: optional; when passed, it is applied while obtaining the token. Always send the returned `metadata.user_agent` on follow-up requests.
- Optional `options.key`, `options.iv`, and `options.context` from `window.gokuProps`: pass all three together only when freshly captured (they expire in roughly 30 seconds), or omit all three and let the task load `website_url` directly.
- Optional `options.challenge_script` and `options.captcha_script` public URLs when the page serves custom script locations.

## Request and response

Send the task to `POST /api/solve`: the same response returns `answer` (the `aws-waf-token` value) and `metadata.user_agent`. If `POST /api/solve` answers with HTTP 504 `solve_timeout`, immediately poll `GET /api/result` with the returned `task_id` and `wait=60` until `status` is `completed` or `failed`.

- `Authorization: Bearer` (Required: Yes): Your API token from the dashboard.
- `type: "aws_waf"` (Required: Yes): Always `aws_waf`.
- `website_url` (Required: Yes): Full public `http(s)` address of the protected page (`page_url` is accepted as an alias).
- `options.proxy` (Required: Yes): Required. Your proxy as an object: `type` (`http`, `https`, `socks4` or `socks5`), `host`, and `port`, plus `login` and `password` together when needed. Use the same proxy when applying the cookie.
- `options.user_agent` (Required: No): Optional. Applied when obtaining the token. Send the same `User-Agent` (or `metadata.user_agent` from the answer) with the `aws-waf-token` cookie.
- `options.key` (Required: No): Optional challenge `key` from `window.gokuProps`. Send together with `iv` and `context`, or omit all three.
- `options.iv` (Required: No): Optional one-time `iv` from `window.gokuProps`. Send together with `key` and `context`, or omit all three.
- `options.context` (Required: No): Optional one-time `context` from `window.gokuProps`. Send together with `key` and `iv`, or omit all three.
- `options.challenge_script` (Required: No): Optional public URL of the page's `challenge.js` script.
- `options.captcha_script` (Required: No): Optional public URL of the page's `captcha.js` script.

### POST /api/solve

```sh
curl https://api.skipcap.io/api/solve \
  -H "Authorization: Bearer YOUR_API_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "type": "aws_waf",
    "website_url": "https://example.com/login",
    "options": {
      "proxy": {
        "type": "socks5",
        "host": "proxy.example.com",
        "port": 1080,
        "login": "login",
        "password": "password"
      },
      "user_agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/136.0.0.0 Safari/537.36"
    }
  }'
```

```json
{
  "task_id": "20261020153045.123456789",
  "status": "completed",
  "answer": "00000000-0000-0000-0000-000000000000:EXAMPLE…",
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
  "answer": "00000000-0000-0000-0000-000000000000:EXAMPLE…",
  "metadata": {
    "user_agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/136.0.0.0 Safari/537.36"
  },
  "billing": {
    "charged": true
  }
}
```

## Apply the cookie with the same proxy and User-Agent

An `aws-waf-token` cookie can be rejected if the next request comes from a different IP address or User-Agent. Follow these four steps:

1. Set the `aws-waf-token` cookie to `answer` on the target host in your HTTP client or browser context.
2. Send the follow-up request through the same proxy you passed in `options.proxy`: AWS WAF frequently binds the token to the exit IP.
3. Send the exact `User-Agent` returned in `metadata.user_agent` (or the one you passed in `options.user_agent`).
4. Apply the cookie promptly. If you pass `key`, `iv`, and `context`, send the task right after loading the challenge page because those values expire quickly.

```js
// Send the cookie through the same proxy and with the same User-Agent
headers = {
  "Cookie": `aws-waf-token=${answer}`,
  "User-Agent": metadata.user_agent,
};
```

## Complete example in Python and Playwright

The script below checks the target page through your proxy with `requests`, solves AWS WAF through `client.aws_waf(...)` from the official `skipcap` SDK when `x-amzn-waf-action` appears, attaches `aws-waf-token` and `solution.user_agent`, and replays the request through the same proxy.

Save the script as `solve_aws_waf.py`, export `SKIPCAP_API_KEY`, replace `TARGET_URL` and `PROXY` with your own values, and run `python3 solve_aws_waf.py`. The script sends `client.report(..., "good")` or `"bad"` only after verifying the replay response.

```sh
python3 -m pip install skipcap requests
```

```python
"""Obtain an aws-waf-token cookie and fetch a protected page with requests."""

from urllib.parse import urlparse

import requests
from skipcap import SkipCap, TaskProxy

TARGET_URL = "https://example.com/login"
USER_AGENT = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/136.0.0.0 Safari/537.36"

PROXY = TaskProxy(
    type="http",
    host="proxy.example.com",
    port=8080,
    login="login",
    password="password",
)
PROXY_URL = f"{PROXY.type}://{PROXY.login}:{PROXY.password}@{PROXY.host}:{PROXY.port}"


def main() -> None:
    session = requests.Session()
    session.proxies = {"http": PROXY_URL, "https": PROXY_URL}
    session.headers["User-Agent"] = USER_AGENT

    first = session.get(TARGET_URL, timeout=30)
    action = first.headers.get("x-amzn-waf-action", "").lower()
    if first.status_code == 200 and action not in ("challenge", "captcha"):
        print("Page opened directly:", first.status_code)
        return

    with SkipCap() as client:
        solution = client.aws_waf(
            website_url=TARGET_URL,
            task_proxy=PROXY,
            user_agent=USER_AGENT,
        )

        effective_ua = solution.user_agent or USER_AGENT
        session.headers["User-Agent"] = effective_ua
        host = urlparse(TARGET_URL).hostname or ""
        session.cookies.set("aws-waf-token", solution.answer, domain=host, path="/")

        response = session.get(TARGET_URL, timeout=30)
        next_action = response.headers.get("x-amzn-waf-action", "").lower()
        if response.status_code == 200 and next_action not in ("challenge", "captcha"):
            client.report(solution.task_id, "good")
            print("Unlocked:", response.status_code, len(response.text))
        elif response.status_code < 500 and (response.status_code in (202, 405) or next_action in ("challenge", "captcha")):
            client.report(solution.task_id, "bad")
            raise RuntimeError(f"Challenge returned again: HTTP {response.status_code}")
        else:
            print("Unexpected status (not reported):", response.status_code)


if __name__ == "__main__":
    main()
```

### Applying aws-waf-token in Playwright

If your workflow runs inside Chromium, configure the browser context with the same proxy and `solution.user_agent`, add the `aws-waf-token` cookie before navigation, and then open `TARGET_URL`:

```python
"""Solve AWS WAF and apply aws-waf-token inside a Playwright browser context."""

from playwright.sync_api import sync_playwright
from skipcap import SkipCap, TaskProxy

TARGET_URL = "https://example.com/login"
USER_AGENT = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/136.0.0.0 Safari/537.36"
PROXY = TaskProxy(
    type="http",
    host="proxy.example.com",
    port=8080,
    login="login",
    password="password",
)

with SkipCap() as client, sync_playwright() as p:
    solution = client.aws_waf(
        website_url=TARGET_URL,
        task_proxy=PROXY,
        user_agent=USER_AGENT,
    )
    browser = p.chromium.launch(
        proxy={
            "server": f"{PROXY.type}://{PROXY.host}:{PROXY.port}",
            "username": PROXY.login,
            "password": PROXY.password,
        },
    )
    try:
        context = browser.new_context(
            user_agent=solution.user_agent or USER_AGENT,
        )
        context.add_cookies([
            {
                "name": "aws-waf-token",
                "value": solution.answer,
                "url": TARGET_URL,
                "secure": TARGET_URL.startswith("https://"),
            }
        ])
        page = context.new_page()
        response = page.goto(TARGET_URL, wait_until="domcontentloaded")
        action = (response.headers.get("x-amzn-waf-action") or "").lower() if response else ""
        print(page.title(), response.status if response else None)
        if response is not None and response.status == 200 and action not in ("challenge", "captcha"):
            client.report(solution.task_id, "good")
        elif response is not None and response.status < 500 and (response.status in (202, 405) or action in ("challenge", "captcha")):
            client.report(solution.task_id, "bad")
    finally:
        browser.close()
```

## Errors and what to do

Validation issues (such as a missing proxy or partial `key`/`iv`/`context`) return HTTP 422 before creating a task. Every code has a dedicated page in [Troubleshooting](https://skipcap.io/docs/troubleshooting.md).

- [`invalid_page_url`](https://skipcap.io/docs/errors/invalid_page_url.md): `website_url` (or an optional script URL) is missing, malformed, or points to a non-public address.
- [`invalid_proxy`](https://skipcap.io/docs/errors/invalid_proxy.md): `options.proxy` is missing, malformed, or uses a non-public host. Send an object with `type`, `host`, and `port`, not a URL string.
- [`invalid_params`](https://skipcap.io/docs/errors/invalid_params.md): A field has an invalid value, or only part of `key`, `iv`, and `context` was sent. Send all three together or omit all three.
- [`proxy_unreachable`](https://skipcap.io/docs/errors/proxy_unreachable.md): Your proxy did not respond or refused the connection. Check the proxy and credentials or try another working proxy. Check the `billing` field of the response to see whether the task was charged.
- [`aws_waf_not_configured`](https://skipcap.io/docs/errors/aws_waf_not_configured.md): AWS WAF solving is currently unavailable. Check [Supported CAPTCHA types](https://skipcap.io/en/capabilities) or contact support with the request ID.
- [`ERROR_CAPTCHA_UNSOLVABLE`](https://skipcap.io/docs/errors/ERROR_CAPTCHA_UNSOLVABLE.md): The challenge could not be solved. Verify the URL, proxy reachability, and freshness of any `iv`/`context` values, then send a new task.
- [`missing_auth`](https://skipcap.io/docs/errors/missing_auth.md): The request has no `Authorization` header. Send `Authorization: Bearer YOUR_API_TOKEN` with your token from the dashboard.
- [`invalid_api_key`](https://skipcap.io/docs/errors/invalid_api_key.md): The API token is not accepted. Copy it from the dashboard again or create a new one.
- [`ERROR_RATE_LIMIT`](https://skipcap.io/docs/errors/ERROR_RATE_LIMIT.md): Too many requests. Pause, then send the request again, and make the pause longer after each attempt.
- [`no_slot_available`](https://skipcap.io/docs/errors/no_slot_available.md): The task could not be accepted right now. Send it again after a pause.
- [`internal_error`](https://skipcap.io/docs/errors/internal_error.md): Server error. Send the request again after a pause; if it repeats, write to support with the `X-Request-ID` of the response.

## Related pages

- [AWS WAF](https://skipcap.io/en/captcha-solver-api/aws-waf): field reference, FAQ, and examples in cURL, Python, JavaScript, Go, and Rust.
- [POST /api/solve](https://skipcap.io/en/docs/api-reference/solve) and [GET /api/result](https://skipcap.io/en/docs/api-reference/getResult) in the API reference.
- [Cloudflare challenge page](https://skipcap.io/docs/cloudflare-challenge.md): handling full-page Cloudflare checks in Playwright.

Before you build, check the [Supported CAPTCHA types](https://skipcap.io/en/capabilities) page: an endpoint being documented does not mean the feature is available.
