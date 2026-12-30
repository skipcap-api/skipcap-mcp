# Solve Cloudflare Turnstile in Python

A complete Python program using the official `skipcap` SDK to get a Cloudflare Turnstile token and submit it with your form, plus what to pass on the “Just a moment…” challenge page.

## What you need

- An API token. [Sign in](https://skipcap.io/en/sign-in) with Google and create a token in the [dashboard](https://skipcap.io/en/dashboard), then set `SKIPCAP_API_KEY` in your environment (or pass `SkipCap("YOUR_API_TOKEN")`).
- Python 3.11+ with the `skipcap` SDK and `requests` (used only to submit your target form).
- The address of the page with the widget and its sitekey: how to find them is below.

```sh
python3 -m pip install skipcap requests
```

## Find the sitekey and the page address

Open the page with the widget in a browser and look at its HTML. For `page_url`, take the full address of that page, starting with `http://` or `https://`. If the widget sets `action` or `cData`, pass them as `action=...` and `data=...`.

- An iframe loaded from `challenges.cloudflare.com`.
- An element with the class `cf-turnstile` and a `data-sitekey` attribute, or a script that calls `turnstile.render()` with a `sitekey` option. That value is the site key; real ones usually start with `0x4AAAA`.
- A hidden input named `cf-turnstile-response`, empty until the widget passes.
- Optional `data-action` and `data-cdata` attributes, or `action` and `cData` in `turnstile.render()`. Copy them into the task as they are.

## Send the task

Call `client.turnstile(site_key=..., page_url=...)` on `SkipCap`. The SDK sends `POST /api/solve` with `type: turnstile`, your `site_key`, and `page_url`; `action`, `data`, `page_data`, and `user_agent` are optional.

The server holds the request until the token is ready and returns a `Solution` with `solution.answer`, `solution.user_agent`, and `solution.task_id`.

- `Authorization: Bearer` (Required: Yes): Your API token from the dashboard.
- `type: "turnstile"` (Required: Yes): Always `turnstile`.
- `site_key` (Required: Yes): The site key from `data-sitekey` or `turnstile.render()`.
- `page_url` (Required: Yes): The full address of the page with the widget.
- `options.action` (Required: No): The widget's `action`, if the page sets one.
- `options.data` (Required: No): The widget's `cData`, if the page sets one.
- `options.user_agent` (Required: No): Optional. Does not change the User-Agent the token is obtained with; the answer returns that User-Agent in `metadata.user_agent` — use it when applying the token.
- `options.proxy` (Required: No): Optional. Your proxy as an object: `type` (`http`, `https`, `socks4` or `socks5`), `host` and `port`, plus `login` and `password` together if the proxy needs them.

## Wait for the token

The SDK automatically continues with `GET /api/result` (`wait=60`) after HTTP 504 `solve_timeout` and retries transient failures. When the task completes, `solution.answer` holds the token and `solution.user_agent` holds the User-Agent to send when applying the token.

If the task fails, the SDK raises `TaskFailedError` with the reason in `error.code`. Pass `deadline=...` to set your own waiting budget.

## The complete program

Save the code as `solve_turnstile.py`, export `SKIPCAP_API_KEY` (or pass your token to `SkipCap(...)`), replace the sitekey and page address with your own, and run `python3 solve_turnstile.py`. The sample sitekey is Cloudflare's public test key: it always passes and returns a dummy token.

The SDK never calls `client.report()` automatically: after verifying whether the target site accepted the token, report `"good"` or `"bad"` where the comment shows, within 5 minutes of completion.

```python
"""Get a Turnstile token with the SkipCap SDK and send it with a form."""

import requests
from skipcap import (
    InsufficientBalanceError,
    SkipCap,
    SkipCapError,
    TaskFailedError,
    codes,
)


def main():
    # Reads SKIPCAP_API_KEY from the environment, or pass SkipCap("YOUR_API_TOKEN").
    with SkipCap() as client:
        try:
            solution = client.turnstile(
                site_key="1x00000000000000000000AA",
                page_url="https://example.com/login",
            )
        except InsufficientBalanceError:
            raise SystemExit("Top up your balance in the SkipCap dashboard.")
        except TaskFailedError as error:
            if error.code == codes.ERROR_TURNSTILE_TIMEOUT:
                raise SystemExit("Turnstile timed out; try again.")
            raise SystemExit(f"Task {error.task_id} failed: {error.code}")
        except SkipCapError as error:
            raise SystemExit(f"SkipCap error: {error}")

        # Send the token the way the page does: here, in the cf-turnstile-response
        # field of the form, with the User-Agent returned in solution.user_agent.
        headers = {"User-Agent": solution.user_agent} if solution.user_agent else {}
        page = requests.post(
            "https://example.com/login",
            data={"username": "demo", "cf-turnstile-response": solution.answer},
            headers=headers,
            timeout=30,
        )
        # Report only after checking the real site response (within 5 minutes):
        # client.report(solution.task_id, "good" if accepted else "bad")
        print(page.status_code)


if __name__ == "__main__":
    main()
```

## Put the token on the page

The program sends `solution.answer` in the `cf-turnstile-response` field of the form, with `solution.user_agent` in the `User-Agent` header. In a browser, the same rules apply:

1. Put `answer` into the hidden `cf-turnstile-response` input of the form, or pass it to the widget's callback if the site uses one.
2. Submit soon. Cloudflare's documentation says a token is valid for 300 seconds and can be verified once.
3. Send `action` and `cData` exactly as the page has them: the site may reject a token issued for another action or hostname.

```js
document.querySelector('[name="cf-turnstile-response"]').value = answer;
```

## The “Just a moment…” challenge page

When a site answers with “Just a moment…” instead of its page, the token goes back to the widget on the page open in your browser, not into a form. How to capture the parameters of `turnstile.render` and return the token, with a complete Playwright program: [the Cloudflare challenge page](https://skipcap.io/docs/cloudflare-challenge.md).

In the SDK, pass `chlPageData` as `page_data=...` (along with `action`, `data`, and `user_agent`). That single argument marks the call as a challenge page task:

```python
solution = client.turnstile(
    site_key="1x00000000000000000000AA",
    page_url="https://example.com/login",
    page_data="8b6e4a71c2d94f03a5e6b7c8d9e0f1a2",
    action="managed",
    data="3f1c9d2a5b7e4c10",
    user_agent="Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/142.0.0.0 Safari/537.36",
)
```

## Errors and what to do

The SDK raises typed subclasses of `SkipCapError`, such as `InsufficientBalanceError`, `AuthenticationError`, `RateLimitError`, and `TaskFailedError`. Compare `error.code` against constants from `skipcap.codes` (for example `codes.ERROR_TURNSTILE_TIMEOUT`), not the human-readable message.

Every API and task error code has a dedicated page with what to do: [Troubleshooting](https://skipcap.io/docs/troubleshooting.md).

- [`missing_turnstile_params`](https://skipcap.io/docs/errors/missing_turnstile_params.md): `site_key` or `page_url` is empty.
- [`invalid_proxy`](https://skipcap.io/docs/errors/invalid_proxy.md): `options.proxy` is not a valid proxy: a field is missing or wrong, or the host is not a public address. Send an object with `type`, `host` and `port`, not a URL string.
- [`proxy_unreachable`](https://skipcap.io/docs/errors/proxy_unreachable.md): Your proxy did not respond or refused the connection, and the task ended with `failed`. Such a task is free while the free-failure allowance holds; beyond that it is charged as usual. The `billing` field of the answer shows whether the task was charged. Check the proxy, then send a new task.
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
- [reCAPTCHA in Python](https://skipcap.io/docs/recaptcha-python.md): the same SDK workflow for reCAPTCHA v2 and v3.

Before you build, check the [Supported CAPTCHA types](https://skipcap.io/en/capabilities) page: an endpoint being documented does not mean the feature is available.
