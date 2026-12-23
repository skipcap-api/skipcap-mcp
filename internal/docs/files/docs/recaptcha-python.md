# Solve reCAPTCHA in Python

A complete Python program with `requests` that gets a reCAPTCHA v2 or v3 token from the API and sends it with the form. The same steps work for reCAPTCHA Enterprise checkbox and score keys (not policy-based keys).

## What you need

- An API token. [Sign in](https://skipcap.io/en/sign-in) with Google and create a token in the [dashboard](https://skipcap.io/en/dashboard); the code below has `YOUR_API_TOKEN` in its place.
- Python 3 and the `requests` library.
- The address of the page with reCAPTCHA and its site key: how to find them is below.

```sh
python3 -m pip install requests
```

## Find the site key and the page address

Open the page with reCAPTCHA in a browser and look at its HTML: the signs below tell which reCAPTCHA it is and where its site key is. For `page_url`, take the full address of that page, starting with `http://` or `https://`.

- An element with the class `g-recaptcha` and a `data-sitekey` attribute. That value is the site key.
- A script from `google.com/recaptcha/api.js` or `recaptcha.net`. If `api.js?render=` is followed by a site key, the page uses reCAPTCHA v3, and that value is its site key; `render=explicit` is still v2.
- An iframe whose address contains `/recaptcha/api2/anchor` (the checkbox) and, once the grid opens, `/recaptcha/api2/bframe`.
- A `recaptcha/enterprise.js` script and iframes with `/recaptcha/enterprise/` in the address mean reCAPTCHA Enterprise. Send a checkbox key as `recaptcha_v2` and a score key as `recaptcha_v3` (checkbox, grid and score keys; not policy-based keys).
- A hidden `<textarea>` named `g-recaptcha-response`, empty until the check passes.

## Send the task

Send `POST /api/solve` with your API token in the `Authorization: Bearer` header and the task as JSON. For the v2 checkbox the task is `type: recaptcha_v2` with `site_key` and `page_url`; an Enterprise checkbox takes the same task.

The server holds the request until the token is ready and returns it in the same response: `status: completed` and the token in `answer`.

- `Authorization: Bearer` (Required: Yes): Your API token from the dashboard.
- `type: "recaptcha_v2"` (Required: Yes): Always `recaptcha_v2`.
- `site_key` (Required: Yes): The `data-sitekey` value of the widget on the page.
- `page_url` (Required: Yes): The full address of the page that shows the widget.
- `options.proxy` (Required: No): Optional. Your proxy as an object: `type` (`http`, `https`, `socks4` or `socks5`), `host` and `port`, plus `login` and `password` together if the proxy needs them.

## reCAPTCHA v3: add the action

For reCAPTCHA v3, send `type: recaptcha_v3` and put the action the page passes to `grecaptcha.execute` into `options.action`, exactly as written there. The rest of the program stays the same. More about the action and the score: [reCAPTCHA v3](https://skipcap.io/docs/recaptcha-v3.md).

```python
task = {
    "type": "recaptcha_v3",
    "site_key": "YOUR_V3_SITE_KEY",
    "page_url": "https://example.com/login",
    "options": {
        "action": "login"
    }
}
```

## Wait for the token

If the server stops waiting first, `POST /api/solve` returns HTTP 504 with `solve_timeout` and the `task_id`. The program then requests `GET /api/result` with that `task_id` and `wait=60` right away: the server answers as soon as the task is finished, or after up to 60 seconds with `status: processing`, and the program asks again at once. When it is `completed`, the token is in `answer`. When it is `failed`, `error.code` is `solver_error` and `error.message` holds the reason, such as `ERROR_CAPTCHA_UNSOLVABLE`.

The `deadline` of the program is your own limit on waiting: pick one that suits your script. To get the `task_id` before the token, call `wait_for_result(submit(task))` instead of `solve_once(task)`: `POST /api/submit` returns the `task_id` with `status: processing` at once.

## The complete program

Save the code as `solve_recaptcha.py`, put your API token in place of `YOUR_API_TOKEN` and replace the site key and the page address with your own. Run it with `python3 solve_recaptcha.py`.

`solve()` sends the task, waits for the token and sends a new task when the error code allows it. The program does not call `report()` itself: if the site rejected the token, call it where the comment shows, within 5 minutes after the task is solved.

```python
"""Get a reCAPTCHA token from the SkipCap API and send it with a form."""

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
        "type": "recaptcha_v2",
        "site_key": "6LeIxAcTAAAAAJcZVRqyHh71UMIEGNQ_MXjiZKhI",
        "page_url": "https://example.com/login"
    }
    result = solve(task)
    token = result["answer"]

    # Send the token the way the page does: here, in the g-recaptcha-response
    # field of the form, next to the other fields of that form.
    page = requests.post(
        "https://example.com/login",
        data={"username": "demo", "g-recaptcha-response": token},
        timeout=30,
    )
    # If the site rejected the token:
    # report(result["task_id"], worked=False)
    print(page.status_code)
```

## Put the token on the page

The program sends the token in the `g-recaptcha-response` field of the form, as a browser does. If you fill in the form in a browser, the same rules apply:

1. Put `answer` into the hidden `<textarea>` named `g-recaptcha-response`, then submit the form.
2. If the widget has a `data-callback`, call that function with the token: some sites submit the form only from the callback.
3. Use the token right away. Google's documentation says a token is valid for two minutes and can be verified only once.

```js
document.getElementById("g-recaptcha-response").value = answer;
```

## Errors and what to do

A rejected request comes with an HTTP status of 400 or higher and a code in `error.code`; `check()` raises `SkipCapError` with that code. Compare the code, not `message`: the message is for people and may change. Too many requests may be answered with `ERROR_RATE_LIMIT` as plain text.

A task that ended without a token comes back with HTTP 200 and `status: failed`, from `POST /api/solve` or `GET /api/result`, and the reason is in `error.message`. Every code has a page with what to do: [Troubleshooting](https://skipcap.io/docs/troubleshooting.md).

- [`missing_recaptcha_params`](https://skipcap.io/docs/errors/missing_recaptcha_params.md): `site_key` or `page_url` is empty.
- [`invalid_page_url`](https://skipcap.io/docs/errors/invalid_page_url.md): `page_url` is not a full public address starting with `http://` or `https://`.
- [`invalid_proxy`](https://skipcap.io/docs/errors/invalid_proxy.md): `options.proxy` is not a valid proxy: a field is missing or wrong, or the host is not a public address. Send an object with `type`, `host` and `port`, not a URL string.
- [`unsupported_recaptcha_option`](https://skipcap.io/docs/errors/unsupported_recaptcha_option.md): The task has a User-Agent. reCAPTCHA tasks take none: remove `options.user_agent`.
- [`recaptcha_not_configured`](https://skipcap.io/docs/errors/recaptcha_not_configured.md): Solving reCAPTCHA is not available now; your account is not the reason. Check the [Supported CAPTCHA types](https://skipcap.io/en/capabilities) page and write to [support](mailto:support@skipcap.io) if reCAPTCHA is listed as available there.
- [`proxy_unreachable`](https://skipcap.io/docs/errors/proxy_unreachable.md): Your proxy did not respond or refused the connection, and the task ended with `failed`. Such a task is not charged to your balance: up to 5 such tasks per proxy (address and port) and up to 20 per account in the last 24 hours; beyond that it is charged as usual. The `billing` field of the answer shows whether the task was charged. Check the proxy, then send a new task.
- [`ERROR_CAPTCHA_UNSOLVABLE`](https://skipcap.io/docs/errors/ERROR_CAPTCHA_UNSOLVABLE.md): The task was not solved. Make sure the site key belongs to that page, then send a new task.
- [`invalid_recaptcha_action`](https://skipcap.io/docs/errors/invalid_recaptcha_action.md): `options.action` is missing or has characters other than letters, digits, underscores and slashes.
- [`missing_auth`](https://skipcap.io/docs/errors/missing_auth.md): The request has no `Authorization` header. Send `Authorization: Bearer YOUR_API_TOKEN` with your token from the dashboard.
- [`invalid_api_key`](https://skipcap.io/docs/errors/invalid_api_key.md): The API token is not accepted. Copy it from the dashboard again or create a new one.
- [`ERROR_RATE_LIMIT`](https://skipcap.io/docs/errors/ERROR_RATE_LIMIT.md): Too many requests. Pause, then send the request again, and make the pause longer after each attempt.
- [`no_slot_available`](https://skipcap.io/docs/errors/no_slot_available.md): The task could not be accepted right now. Send it again after a pause.
- [`internal_error`](https://skipcap.io/docs/errors/internal_error.md): Server error. Send the request again after a pause; if it repeats, write to support with the `X-Request-ID` of the response.

## Next steps

- [reCAPTCHA v3](https://skipcap.io/docs/recaptcha-v3.md): the action, the score and Enterprise score keys.
- [reCAPTCHA](https://skipcap.io/en/captcha-solver-api/recaptcha): the image grid and the v2 and v3 tokens on one page.
- [POST /api/solve](https://skipcap.io/en/docs/api-reference/solve) and [GET /api/result](https://skipcap.io/en/docs/api-reference/getResult) in the API reference: every field and response.
- [Turnstile in Python](https://skipcap.io/docs/turnstile-python.md): the same program for Cloudflare Turnstile.

Before you build, check the [Supported CAPTCHA types](https://skipcap.io/en/capabilities) page: an endpoint being documented does not mean the feature is available.
