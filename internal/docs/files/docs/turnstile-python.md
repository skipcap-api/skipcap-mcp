# Solve Cloudflare Turnstile in Python

A complete Python program with `requests` that gets a Cloudflare Turnstile token from the API and sends it with the form, and what to do on the “Just a moment…” challenge page.

## What you need

- An API token. [Sign in](https://skipcap.io/en/sign-in) with Google and create a token in the [dashboard](https://skipcap.io/en/dashboard); the code below has `YOUR_API_TOKEN` in its place.
- Python 3 and the `requests` library.
- The address of the page with the widget and its sitekey: how to find them is below.

```sh
python3 -m pip install requests
```

## Find the sitekey and the page address

Open the page with the widget in a browser and look at its HTML. For `page_url`, take the full address of that page, starting with `http://` or `https://`. If the widget sets `action` or `cData`, copy them into `options.action` and `options.data` as they are.

- An iframe loaded from `challenges.cloudflare.com`.
- An element with the class `cf-turnstile` and a `data-sitekey` attribute, or a script that calls `turnstile.render()` with a `sitekey` option. That value is the site key; real ones usually start with `0x4AAAA`.
- A hidden input named `cf-turnstile-response`, empty until the widget passes.
- Optional `data-action` and `data-cdata` attributes, or `action` and `cData` in `turnstile.render()`. Copy them into the task as they are.

## Send the task

Send `POST /api/solve` with your API token in the `Authorization: Bearer` header and the task as JSON: `type: turnstile`, `site_key` and `page_url`. The other fields are optional.

The server holds the request until the token is ready and returns it in the same response: `status: completed` and the token in `answer`.

- `Authorization: Bearer` (Required: Yes): Your API token from the dashboard.
- `type: "turnstile"` (Required: Yes): Always `turnstile`.
- `site_key` (Required: Yes): The site key from `data-sitekey` or `turnstile.render()`.
- `page_url` (Required: Yes): The full address of the page with the widget.
- `options.action` (Required: No): The widget's `action`, if the page sets one.
- `options.data` (Required: No): The widget's `cData`, if the page sets one.
- `options.user_agent` (Required: No): Optional. Does not change the User-Agent the token is obtained with; the answer returns that User-Agent in `metadata.user_agent` — use it when applying the token.
- `options.proxy` (Required: No): Optional. Your proxy as an object: `type` (`http`, `https`, `socks4` or `socks5`), `host` and `port`, plus `login` and `password` together if the proxy needs them.

## Wait for the token

If the server stops waiting first, `POST /api/solve` returns HTTP 504 with `solve_timeout` and the `task_id`; the program then requests `GET /api/result` with that `task_id` and `wait=60`, without a pause between requests, until `status` is `completed` or `failed`. A completed task has the token in `answer`, and `metadata.user_agent` holds the User-Agent to use when applying the token: send the token with it.

A failed task has `error.code` `solver_error` and the reason in `error.message`. The `deadline` of the program is your own limit on waiting.

## The complete program

Save the code as `solve_turnstile.py`, put your API token in place of `YOUR_API_TOKEN` and replace the sitekey and the page address with your own. Run it with `python3 solve_turnstile.py`. The sample sitekey is Cloudflare's public test key: it always passes and returns a dummy token.

`solve()` sends the task, waits for the token and sends a new task when the error code allows it. The program does not call `report()` itself: if the site rejected the token, call it where the comment shows, within 5 minutes after the task is solved.

```python
"""Get a Turnstile token from the SkipCap API and send it with a form."""

import time

import requests

API = "https://api.skipcap.io"
API_TOKEN = "YOUR_API_TOKEN"  # the API token of your dashboard
HEADERS = {"Authorization": f"Bearer {API_TOKEN}"}

# Codes after which GET /api/result is asked again for the same task.
POLL_AGAIN_CODES = {
    "ERROR_RATE_LIMIT",
    "internal_error",
    "unknown_status",
}

# Codes after which a new task is sent after a pause.
RETRY_CODES = {
    "ERROR_CAPTCHA_UNSOLVABLE",
    "ERROR_TURNSTILE_TIMEOUT",
    "ERROR_RATE_LIMIT",
    "quota_unavailable",
    "balance_unavailable",
    "no_slot_available",
    "idempotency_unavailable",
    "internal_error",
    "unknown_status",
    "ERROR_NO_SLOT_AVAILABLE",
    "ERROR_INTERNAL_ERROR",
}


class SkipCapError(Exception):
    def __init__(self, code, message=""):
        super().__init__(f"{code}: {message}" if message else code)
        self.code = code


def check(response):
    """Return the JSON body, or raise SkipCapError with the error code."""
    try:
        body = response.json()
    except ValueError:
        # Too many requests may come as plain text: ERROR_RATE_LIMIT.
        if response.text.strip() == "ERROR_RATE_LIMIT":
            raise SkipCapError("ERROR_RATE_LIMIT") from None
        raise SkipCapError(str(response.status_code), "not JSON") from None
    if response.ok:
        return body
    error = body.get("error") or {}
    # {"status": 0, "request": "ERROR_RATE_LIMIT"} is the JSON form of it.
    code = error.get("code") or body.get("request")
    message = error.get("message", "")
    raise SkipCapError(code or str(response.status_code), message)


def finished(result):
    """Return a completed task; raise SkipCapError for a failed one."""
    if result["status"] == "failed":
        # error.code is solver_error; error.message names the reason.
        raise SkipCapError(result["error"]["message"])
    return result


def wait_for_result(task_id, deadline=180):
    """GET /api/result with wait: the server answers as soon as the task is
    finished, or after up to 60 seconds with the status processing."""
    give_up = time.monotonic() + deadline
    while True:
        left = int(give_up - time.monotonic())
        if left < 1:
            raise TimeoutError(f"task {task_id} is still processing")
        try:
            response = requests.get(
                f"{API}/api/result",
                params={"task_id": task_id, "wait": min(60, left)},
                headers=HEADERS,
                timeout=75,
            )
            result = check(response)
        except requests.RequestException:
            # A lost connection or a timeout: the task goes on, wait again.
            time.sleep(2)
            continue
        except SkipCapError as error:
            # HTTP 5xx with an answer that is not JSON is temporary too.
            again = error.code in POLL_AGAIN_CODES
            if not again and not error.code.startswith("5"):
                raise
            time.sleep(int(response.headers.get("Retry-After", 2)))
            continue
        if result["status"] != "processing":
            return finished(result)


def solve_once(task):
    """POST /api/solve: the server holds the request until the answer is
    ready. If it stops waiting first, HTTP 504 solve_timeout brings the
    task_id: then wait for the same task, without a pause."""
    response = requests.post(
        f"{API}/api/solve", json=task, headers=HEADERS, timeout=75
    )
    try:
        result = check(response)
    except SkipCapError as error:
        if response.status_code != 504 or error.code != "solve_timeout":
            raise
        return wait_for_result(response.json()["task_id"])
    return finished(result)


def submit(task):
    """POST /api/submit: only the task_id, at once. When you need it before
    the answer, use wait_for_result(submit(task)) instead of solve_once()."""
    response = requests.post(
        f"{API}/api/submit", json=task, headers=HEADERS, timeout=30
    )
    return check(response)["task_id"]


def solve(task, attempts=2):
    """Get the answer; send the task again where it helps."""
    for attempt in range(1, attempts + 1):
        try:
            return solve_once(task)
        except SkipCapError as error:
            if error.code not in RETRY_CODES or attempt == attempts:
                raise
            time.sleep(10)


def report(task_id, worked):
    """POST /api/report within 5 minutes: did the site accept the answer?"""
    response = requests.post(
        f"{API}/api/report",
        json={"task_id": task_id, "result": "good" if worked else "bad"},
        headers=HEADERS,
        timeout=30,
    )
    check(response)


if __name__ == "__main__":
    task = {
        "type": "turnstile",
        "site_key": "1x00000000000000000000AA",
        "page_url": "https://example.com/login"
    }
    result = solve(task)
    token = result["answer"]
    # The User-Agent to use when applying the token, when the answer has one.
    user_agent = result.get("metadata", {}).get("user_agent")

    # Send the token the way the page does: here, in the cf-turnstile-response
    # field of the form, with the same User-Agent.
    page = requests.post(
        "https://example.com/login",
        data={"username": "demo", "cf-turnstile-response": token},
        headers={"User-Agent": user_agent} if user_agent else {},
        timeout=30,
    )
    # If the site rejected the token:
    # report(result["task_id"], worked=False)
    print(page.status_code)
```

## Put the token on the page

The program sends the token in the `cf-turnstile-response` field of the form, with the User-Agent from the answer. In a browser, the same rules apply:

1. Put `answer` into the hidden `cf-turnstile-response` input of the form, or pass it to the widget's callback if the site uses one.
2. Submit soon. Cloudflare's documentation says a token is valid for 300 seconds and can be verified once.
3. Send `action` and `cData` exactly as the page has them: the site may reject a token issued for another action or hostname.

```js
document.querySelector('[name="cf-turnstile-response"]').value = answer;
```

## The “Just a moment…” challenge page

When a site answers with “Just a moment…” instead of its page, the token goes back to the widget on the page open in your browser, not into a form. How to capture the parameters of `turnstile.render` and return the token, with a complete Playwright program: [the Cloudflare challenge page](https://skipcap.io/docs/cloudflare-challenge.md).

The task differs in one field: `chlPageData` goes into `options.page_data`, and that makes it a challenge page task. The rest of the program stays the same:

```python
task = {
    "type": "turnstile",
    "site_key": "1x00000000000000000000AA",
    "page_url": "https://example.com/login",
    "options": {
        "page_data": "8b6e4a71c2d94f03a5e6b7c8d9e0f1a2",
        "action": "managed",
        "data": "3f1c9d2a5b7e4c10",
        "user_agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/142.0.0.0 Safari/537.36"
    }
}
```

## Errors and what to do

A rejected request comes with an HTTP status of 400 or higher and a code in `error.code`; `check()` raises `SkipCapError` with that code. Compare the code, not `message`: the message is for people and may change. Too many requests may be answered with `ERROR_RATE_LIMIT` as plain text.

A task that ended without a token comes back with HTTP 200 and `status: failed`, from `POST /api/solve` or `GET /api/result`, and the reason is in `error.message`. Every code has a page with what to do: [Troubleshooting](https://skipcap.io/docs/troubleshooting.md).

- [`missing_turnstile_params`](https://skipcap.io/docs/errors/missing_turnstile_params.md): `site_key` or `page_url` is empty.
- [`invalid_proxy`](https://skipcap.io/docs/errors/invalid_proxy.md): `options.proxy` is not a valid proxy: a field is missing or wrong, or the host is not a public address. Send an object with `type`, `host` and `port`, not a URL string.
- [`proxy_unreachable`](https://skipcap.io/docs/errors/proxy_unreachable.md): Your proxy did not respond or refused the connection, and the task ended with `failed`. Such a task is not charged to your balance: up to 5 such tasks per proxy (address and port) and up to 20 per account in the last 24 hours; beyond that it is charged as usual. The `billing` field of the answer shows whether the task was charged. Check the proxy, then send a new task.
- [`ERROR_CAPTCHA_UNSOLVABLE`](https://skipcap.io/docs/errors/ERROR_CAPTCHA_UNSOLVABLE.md): The task was not solved. Check the site key and the page address, then send a new task.
- [`invalid_turnstile_params`](https://skipcap.io/docs/errors/invalid_turnstile_params.md): A field is too long or malformed, for example `options.action` or `options.data` has characters other than Latin letters, digits, `_` and `-`.
- [`ERROR_TURNSTILE_CHALLENGE_PARAMS_REQUIRED`](https://skipcap.io/docs/errors/ERROR_TURNSTILE_CHALLENGE_PARAMS_REQUIRED.md): The address returns the challenge page, and the task had no `options.page_data`. Capture the widget parameters and send a new task.
- [`ERROR_TURNSTILE_TIMEOUT`](https://skipcap.io/docs/errors/ERROR_TURNSTILE_TIMEOUT.md): Turnstile was not solved in time. Send the task again as a new task.
- [`missing_auth`](https://skipcap.io/docs/errors/missing_auth.md): The request has no `Authorization` header. Send `Authorization: Bearer YOUR_API_TOKEN` with your token from the dashboard.
- [`invalid_api_key`](https://skipcap.io/docs/errors/invalid_api_key.md): The API token is not accepted. Copy it from the dashboard again or create a new one.
- [`ERROR_RATE_LIMIT`](https://skipcap.io/docs/errors/ERROR_RATE_LIMIT.md): Too many requests. Pause, then send the request again, and make the pause longer after each attempt.
- [`no_slot_available`](https://skipcap.io/docs/errors/no_slot_available.md): The task could not be accepted right now. Send it again after a pause.
- [`internal_error`](https://skipcap.io/docs/errors/internal_error.md): Server error. Send the request again after a pause; if it repeats, write to support with the `X-Request-ID` of the response.

## Next steps

- [Cloudflare Turnstile](https://skipcap.io/en/captcha-solver-api/turnstile): the widget, the challenge page and how to tell them apart.
- [Cloudflare challenge page](https://skipcap.io/docs/cloudflare-challenge.md): the “Just a moment…” page step by step.
- [POST /api/solve](https://skipcap.io/en/docs/api-reference/solve) and [GET /api/result](https://skipcap.io/en/docs/api-reference/getResult) in the API reference: every field and response.
- [reCAPTCHA in Python](https://skipcap.io/docs/recaptcha-python.md): the same program for reCAPTCHA v2 and v3.

Before you build, check the [Supported CAPTCHA types](https://skipcap.io/en/capabilities) page: an endpoint being documented does not mean the feature is available.
