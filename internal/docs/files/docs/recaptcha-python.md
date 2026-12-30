# Solve reCAPTCHA in Python

A complete Python program using the official `skipcap` SDK to get a reCAPTCHA v2 or v3 token and submit it with your form. The same steps work for reCAPTCHA Enterprise checkbox, score and policy-based keys.

## What you need

- An API token. [Sign in](https://skipcap.io/en/sign-in) with Google and create a token in the [dashboard](https://skipcap.io/en/dashboard), then set `SKIPCAP_API_KEY` in your environment (or pass `SkipCap("YOUR_API_TOKEN")`).
- Python 3.11+ with the `skipcap` SDK and `requests` (used only to submit your target form).
- The address of the page with reCAPTCHA and its site key: how to find them is below.

```sh
python3 -m pip install skipcap requests
```

## Find the site key and the page address

Open the page with reCAPTCHA in a browser and look at its HTML: the signs below tell which reCAPTCHA it is and where its site key is. For `page_url`, take the full address of that page, starting with `http://` or `https://`.

- An element with the class `g-recaptcha` and a `data-sitekey` attribute. That value is the site key.
- A script from `google.com/recaptcha/api.js` or `recaptcha.net`. If `api.js?render=` is followed by a site key, the page uses reCAPTCHA v3, and that value is its site key; `render=explicit` is still v2.
- An iframe whose address contains `/recaptcha/api2/anchor` (the checkbox) and, once the grid opens, `/recaptcha/api2/bframe`.
- A `recaptcha/enterprise.js` script and iframes with `/recaptcha/enterprise/` in the address mean reCAPTCHA Enterprise. Send a checkbox key as `recaptcha_v2`, and a score or policy-based key as `recaptcha_v3`.
- A hidden `<textarea>` named `g-recaptcha-response`, empty until the check passes.

## Send the task

Call `client.recaptcha_v2(site_key=..., page_url=...)` on `SkipCap`. Under the hood the SDK sends `POST /api/solve` with your `Authorization: Bearer` token and `type: recaptcha_v2`; an Enterprise checkbox takes the same call.

The server holds the request until the token is ready and returns it in the same response: `solution.answer` holds the token and `solution.task_id` holds the task ID.

- `Authorization: Bearer` (Required: Yes): Your API token from the dashboard.
- `type: "recaptcha_v2"` (Required: Yes): Always `recaptcha_v2`.
- `site_key` (Required: Yes): The `data-sitekey` value of the widget on the page.
- `page_url` (Required: Yes): The full address of the page that shows the widget.
- `options.proxy` (Required: No): Optional. Your proxy as an object: `type` (`http`, `https`, `socks4` or `socks5`), `host` and `port`, plus `login` and `password` together if the proxy needs them.

## reCAPTCHA v3: add the action

For reCAPTCHA v3, call `client.recaptcha_v3(...)` and pass the action the page gives to `grecaptcha.execute` in `action`, exactly as written there. The rest of the program stays the same. More about the action and the score: [reCAPTCHA v3](https://skipcap.io/docs/recaptcha-v3.md).

```python
solution = client.recaptcha_v3(
    site_key="YOUR_V3_SITE_KEY",
    page_url="https://example.com/login",
    action="login",
)
```

## Wait for the token

The SDK handles waiting and retries automatically: if `POST /api/solve` returns HTTP 504 with `solve_timeout` and a `task_id`, the client immediately continues with `GET /api/result` (`wait=60`) for the same task, and retries transient errors with `Idempotency-Key` protection.

Pass `deadline=...` to bound total waiting time for your script. If you need the `task_id` before the token is ready, call `task_id = client.submit(task)` followed by `solution = client.wait(task_id)`.

## The complete program

Save the code as `solve_recaptcha.py`, export `SKIPCAP_API_KEY` (or pass your token to `SkipCap(...)`), replace the site key and page address with your own, and run `python3 solve_recaptcha.py`.

The SDK never calls `client.report()` automatically: after verifying whether the target site accepted the token, report `"good"` or `"bad"` where the comment shows, within 5 minutes of completion.

```python
"""Get a reCAPTCHA token with the SkipCap SDK and send it with a form."""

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
            solution = client.recaptcha_v2(
                site_key="6LeIxAcTAAAAAJcZVRqyHh71UMIEGNQ_MXjiZKhI",
                page_url="https://example.com/login",
            )
        except InsufficientBalanceError:
            raise SystemExit("Top up your balance in the SkipCap dashboard.")
        except TaskFailedError as error:
            if error.code == codes.ERROR_CAPTCHA_UNSOLVABLE:
                raise SystemExit(
                    "reCAPTCHA could not be solved; check the site key and page URL."
                )
            raise SystemExit(f"Task {error.task_id} failed: {error.code}")
        except SkipCapError as error:
            raise SystemExit(f"SkipCap error: {error}")

        # Send the token the way the page does: here, in the g-recaptcha-response
        # field of the form, next to the other fields of that form.
        page = requests.post(
            "https://example.com/login",
            data={"username": "demo", "g-recaptcha-response": solution.answer},
            timeout=30,
        )
        # Report only after checking the real site response (within 5 minutes):
        # client.report(solution.task_id, "good" if accepted else "bad")
        print(page.status_code)


if __name__ == "__main__":
    main()
```

## Put the token on the page

The program sends `solution.answer` in the `g-recaptcha-response` field of the form, as a browser does. If you fill in the form in a browser, the same rules apply:

1. Put `answer` into the hidden `<textarea>` named `g-recaptcha-response`, then submit the form.
2. If the widget has a `data-callback`, call that function with the token: some sites submit the form only from the callback.
3. Use the token right away. Google's documentation says a token is valid for two minutes and can be verified only once.

```js
document.getElementById("g-recaptcha-response").value = answer;
```

## Errors and what to do

The SDK raises typed subclasses of `SkipCapError`, such as `InsufficientBalanceError`, `AuthenticationError`, `RateLimitError`, and `TaskFailedError`. Compare `error.code` against constants from `skipcap.codes` (for example `codes.ERROR_CAPTCHA_UNSOLVABLE`), not the human-readable message.

Every API and task error code has a dedicated page with what to do: [Troubleshooting](https://skipcap.io/docs/troubleshooting.md).

- [`missing_recaptcha_params`](https://skipcap.io/docs/errors/missing_recaptcha_params.md): `site_key` or `page_url` is empty.
- [`invalid_page_url`](https://skipcap.io/docs/errors/invalid_page_url.md): `page_url` is not a full public address starting with `http://` or `https://`.
- [`invalid_proxy`](https://skipcap.io/docs/errors/invalid_proxy.md): `options.proxy` is not a valid proxy: a field is missing or wrong, or the host is not a public address. Send an object with `type`, `host` and `port`, not a URL string.
- [`unsupported_recaptcha_option`](https://skipcap.io/docs/errors/unsupported_recaptcha_option.md): The task has a User-Agent. reCAPTCHA tasks take none: remove `options.user_agent`.
- [`recaptcha_not_configured`](https://skipcap.io/docs/errors/recaptcha_not_configured.md): Solving reCAPTCHA is not available now; your account is not the reason. Check the [Supported CAPTCHA types](https://skipcap.io/en/capabilities) page and write to [support](mailto:support@skipcap.io) if reCAPTCHA is listed as available there.
- [`proxy_unreachable`](https://skipcap.io/docs/errors/proxy_unreachable.md): Your proxy did not respond or refused the connection, and the task ended with `failed`. Such a task is free while the free-failure allowance holds; beyond that it is charged as usual. The `billing` field of the answer shows whether the task was charged. Check the proxy, then send a new task.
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
- [Turnstile in Python](https://skipcap.io/docs/turnstile-python.md): the same SDK workflow for Cloudflare Turnstile.

Before you build, check the [Supported CAPTCHA types](https://skipcap.io/en/capabilities) page: an endpoint being documented does not mean the feature is available.
