# Cloudflare challenge page API

When a site answers with “Just a moment…” instead of its page, the token has to go back into the browser that opened it. Send the parameters of the page's `turnstile.render` call as a `turnstile` task with `options.page_data`, and get a token for that page.

## What the challenge page is

Instead of the site, the browser shows a nearly empty “Just a moment…” page, sometimes with a Turnstile checkbox in the middle. It is the same Cloudflare Turnstile, only in front of the whole site instead of inside a form.

So the token does not go into a form: it goes back to the widget on the open page, and Cloudflare checks it there.

## What to take from the page

Open the address in your own browser and capture the parameters of the `turnstile.render` call, together with its callback. The complete example below does it in Playwright:

- `sitekey` goes into `site_key`.
- `chlPageData` goes into `options.page_data`. This value is what makes the task a challenge page task.
- `action` and `cData`, if the call has them, go into `options.action` and `options.data` as they are.
- `options.user_agent` is `navigator.userAgent` of this browser.
- `callback` is the function the token goes back to: keep it in the page.
- `page_url` is the address that returns the challenge.

## Request and response

The task type is `turnstile`, as for the widget: one type covers both, and `options.page_data` tells them apart. Send the task to `POST /api/solve`: the same response returns the token. If it returns HTTP 504 with `solve_timeout`, request `GET /api/result` with the `task_id` and `wait=60` until `status` is `completed` or `failed`.

`answer` holds the token and `metadata.user_agent` the User-Agent to use when applying the token. There is no cookie in the answer.

- `Authorization: Bearer` (Required: Yes): Your API token from the dashboard.
- `type: "turnstile"` (Required: Yes): Always `turnstile`: one task type covers the widget and the challenge page.
- `site_key` (Required: Yes): The `sitekey` from the captured `turnstile.render` call.
- `page_url` (Required: Yes): The address that returns the challenge.
- `options.page_data` (Required: Yes): The `chlPageData` from `turnstile.render`. This value is what makes the task a challenge page task.
- `options.action` (Required: No): The `action` from `turnstile.render`, if the call has one.
- `options.data` (Required: No): The `cData` from `turnstile.render`, if the call has one.
- `options.user_agent` (Required: No): Optional: `navigator.userAgent` of your browser. It does not change the User-Agent the token is obtained with; the answer carries `metadata.user_agent` — use that User-Agent when applying the token.
- `options.proxy` (Required: No): Optional. The proxy your browser works through: with it the token is obtained from the same address. An object with `type` (`http`, `https`, `socks4` or `socks5`), `host` and `port`, plus `login` and `password` together if needed.

### POST /api/solve

```sh
curl https://api.skipcap.io/api/solve \
  -H "Authorization: Bearer YOUR_API_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "type": "turnstile",
    "site_key": "1x00000000000000000000AA",
    "page_url": "https://example.com/login",
    "options": {
      "page_data": "8b6e4a71c2d94f03a5e6b7c8d9e0f1a2",
      "action": "managed",
      "data": "3f1c9d2a5b7e4c10",
      "user_agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/142.0.0.0 Safari/537.36"
    }
  }'
```

```json
{
  "task_id": "20261020153045.123456789",
  "status": "completed",
  "answer": "XXXX.DUMMY.TOKEN.XXXX",
  "billing": {
    "charged": true
  },
  "metadata": {
    "user_agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/142.0.0.0 Safari/537.36"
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
  "answer": "XXXX.DUMMY.TOKEN.XXXX",
  "billing": {
    "charged": true
  },
  "metadata": {
    "user_agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/142.0.0.0 Safari/537.36"
  }
}
```

## Return the token to the page

Return the token in the same browser, on the same open page:

1. Call the callback you saved while capturing `turnstile.render` with the returned token.
2. Do not write the token into the `cf-turnstile-response` field and do not fire `input` or `change` events before calling the callback: the challenge page rejects such a token and returns 403 again. The widget fills the field itself.
3. The answer carries `metadata.user_agent`: the User-Agent to use when applying the token. If the site does not accept the token, add the browser's proxy to the task.
4. After a successful check, Cloudflare itself sets the `cf_clearance` cookie in your browser.

```js
// The callback kept by the capture of turnstile.render
window.__turnstileCallback(answer);
```

## Complete example in Playwright

The program opens the address with a capture of `turnstile.render` that runs before the scripts of the page, builds the task from the captured `chlPageData`, `action` and `cData`, gets the token with `solve()` of [Turnstile in Python](https://skipcap.io/docs/turnstile-python.md) and calls the captured callback with it. Then it waits for the next page and prints its address and title.

Save the program as `challenge_playwright.py` next to `solve_turnstile.py`, replace the sample address with your page and run `python3 challenge_playwright.py`. The browser starts with a window (`headless=False`). Without a window the challenge page may not show the widget; then the program stops after 30 s without the parameters. If `metadata.user_agent` in the answer names another User-Agent, the program prints a warning.

```sh
python3 -m pip install requests playwright
python3 -m playwright install chromium
```

```python
"""Solve the Cloudflare challenge page in a page open in Playwright."""

from playwright.sync_api import TimeoutError as PlaywrightTimeout
from playwright.sync_api import sync_playwright

# The program of the "Turnstile in Python" guide, saved next to this file.
import solve_turnstile

# Runs before the scripts of the page: keeps the parameters of
# turnstile.render and its callback, then lets the widget render as usual.
CAPTURE = """
(() => {
  const started = Date.now();
  const timer = setInterval(() => {
    if (Date.now() - started > 30000) return clearInterval(timer);
    const turnstile = window.turnstile;
    if (!turnstile || typeof turnstile.render !== "function") return;
    clearInterval(timer);
    const render = turnstile.render;
    turnstile.render = function (container, options = {}) {
      window.__turnstileParams = {
        sitekey: options.sitekey,
        page_data: options.chlPageData,
        action: options.action,
        data: options.cData,
      };
      window.__turnstileCallback = options.callback;
      return render.apply(this, arguments);
    };
  }, 20);
})();
"""


def warn_user_agent(task, result):
    """Say so when the answer names a User-Agent other than the one sent."""
    sent = task.get("options", {}).get("user_agent")
    user_agent = result.get("metadata", {}).get("user_agent")
    if sent and user_agent and user_agent != sent:
        print(f"Warning: apply the token with the User-Agent {user_agent}")


def challenge_task(page):
    """The turnstile task from the captured parameters of turnstile.render."""
    try:
        page.wait_for_function("window.__turnstileParams !== undefined", timeout=30_000)
    except PlaywrightTimeout:
        raise RuntimeError("turnstile.render was not called within 30 seconds") from None
    params = page.evaluate("window.__turnstileParams")
    if not params.get("page_data"):
        raise RuntimeError("the address does not answer with the challenge page")
    options = {
        "page_data": params["page_data"],
        "user_agent": page.evaluate("navigator.userAgent"),
    }
    for key in ("action", "data"):
        if params.get(key):
            options[key] = params[key]
    return {
        "type": "turnstile",
        "site_key": params["sitekey"],
        "page_url": page.url,
        "options": options,
    }


if __name__ == "__main__":
    with sync_playwright() as playwright:
        browser = playwright.chromium.launch(headless=False)
        try:
            page = browser.new_page()
            page.add_init_script(CAPTURE)
            page.goto("https://example.com/")
            task = challenge_task(page)
            result = solve_turnstile.solve(task)
            warn_user_agent(task, result)
            with page.expect_navigation():
                page.evaluate(
                    "token => window.__turnstileCallback(token)", result["answer"]
                )
            print(page.url, page.title())
        finally:
            browser.close()
```

## Challenge page errors

Every code has a page with what to do: [Troubleshooting](https://skipcap.io/docs/troubleshooting.md).

- [`missing_turnstile_params`](https://skipcap.io/docs/errors/missing_turnstile_params.md): `site_key` or `page_url` is empty.
- [`invalid_proxy`](https://skipcap.io/docs/errors/invalid_proxy.md): `options.proxy` is not a valid proxy object.
- [`invalid_turnstile_params`](https://skipcap.io/docs/errors/invalid_turnstile_params.md): A field is too long or malformed, for example `options.action` or `options.data` has characters other than Latin letters, digits, `_` and `-`.
- [`ERROR_TURNSTILE_CHALLENGE_PARAMS_REQUIRED`](https://skipcap.io/docs/errors/ERROR_TURNSTILE_CHALLENGE_PARAMS_REQUIRED.md): The address returns the challenge page, and the task had no `options.page_data`. Capture the widget parameters and send a new task.
- [`proxy_unreachable`](https://skipcap.io/docs/errors/proxy_unreachable.md): Your proxy did not respond or refused the connection. Such a task is not charged to your balance: up to 5 such tasks per proxy (address and port) and up to 20 per account in the last 24 hours; beyond that it is charged as usual. The `billing` field of the answer shows whether the task was charged. Check the proxy, then send a new task.
- [`ERROR_CAPTCHA_UNSOLVABLE`](https://skipcap.io/docs/errors/ERROR_CAPTCHA_UNSOLVABLE.md): The task was not solved. Capture the widget parameters again, check the address, then send a new task.
- [`missing_auth`](https://skipcap.io/docs/errors/missing_auth.md): The request has no `Authorization` header. Send `Authorization: Bearer YOUR_API_TOKEN` with your token from the dashboard.
- [`invalid_api_key`](https://skipcap.io/docs/errors/invalid_api_key.md): The API token is not accepted. Copy it from the dashboard again or create a new one.
- [`ERROR_RATE_LIMIT`](https://skipcap.io/docs/errors/ERROR_RATE_LIMIT.md): Too many requests. Pause, then send the request again, and make the pause longer after each attempt.
- [`no_slot_available`](https://skipcap.io/docs/errors/no_slot_available.md): The task could not be accepted right now. Send it again after a pause.
- [`internal_error`](https://skipcap.io/docs/errors/internal_error.md): Server error. Send the request again after a pause; if it repeats, write to support with the `X-Request-ID` of the response.

## Related pages

- [Cloudflare Turnstile](https://skipcap.io/en/captcha-solver-api/turnstile): the widget and the challenge page side by side.
- [Turnstile in Python](https://skipcap.io/docs/turnstile-python.md): a complete program with `requests`.
- [POST /api/solve](https://skipcap.io/en/docs/api-reference/solve) and [GET /api/result](https://skipcap.io/en/docs/api-reference/getResult) in the API reference: every field and response.

Before you build, check the [Supported CAPTCHA types](https://skipcap.io/en/capabilities) page: an endpoint being documented does not mean the feature is available.
