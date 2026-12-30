# API error codes: what they mean and what to do

Find the code from the response below: each one has a page with what it means, what to do and whether to retry. If the code is not listed, follow the general steps.

## How to read an error

An HTTP status of 400 or higher and the body `{"error": {"code": "...", "message": "..."}}`. Check `error.code` in your code; `message` is a hint for people and may change. The exception is `ERROR_RATE_LIMIT` on `POST` requests and `GET /api/balance`: HTTP 429 with the code as plain text. `GET /api/result` answers it as JSON with the `Retry-After` header.

## A task that ended with an error

When an accepted task is not solved, the JSON API answers HTTP 200 with `status: failed`. Then `error.code` is `solver_error` (or `proxy_unreachable` if the proxy you passed did not work), and the reason is in `error.message`: one of the codes below, such as `ERROR_CAPTCHA_UNSOLVABLE`. Open the page of that code. The `billing` field of a finished task shows whether it was charged to your balance: `charged: true` if it was, `false` if not.

```json
{
  "task_id": "20261020153045.123456789",
  "status": "failed",
  "error": {
    "code": "solver_error",
    "message": "ERROR_CAPTCHA_UNSOLVABLE"
  },
  "billing": {
    "charged": false
  }
}
```

### Reasons that come in `error.message`

- [`ERROR_CAPTCHA_UNSOLVABLE`](https://skipcap.io/docs/errors/ERROR_CAPTCHA_UNSOLVABLE.md): The task could not be solved
- [`ERROR_TURNSTILE_TIMEOUT`](https://skipcap.io/docs/errors/ERROR_TURNSTILE_TIMEOUT.md): Turnstile was not solved in time
- [`ERROR_NO_SLOT_AVAILABLE`](https://skipcap.io/docs/errors/ERROR_NO_SLOT_AVAILABLE.md): The task was not completed this time
- [`ERROR_INTERNAL_ERROR`](https://skipcap.io/docs/errors/ERROR_INTERNAL_ERROR.md): Server error
- [`solve_timeout`](https://skipcap.io/docs/errors/solve_timeout.md): The answer was not ready in time
- [`ERROR_TURNSTILE_PARAMS`](https://skipcap.io/docs/errors/ERROR_TURNSTILE_PARAMS.md): Turnstile parameters are missing or invalid
- [`ERROR_RECAPTCHA_PARAMS`](https://skipcap.io/docs/errors/ERROR_RECAPTCHA_PARAMS.md): reCAPTCHA parameters are missing or invalid
- [`ERROR_TURNSTILE_CHALLENGE_PARAMS_REQUIRED`](https://skipcap.io/docs/errors/ERROR_TURNSTILE_CHALLENGE_PARAMS_REQUIRED.md): Challenge page parameters are missing
- [`ERROR_BAD_PROXY`](https://skipcap.io/docs/errors/ERROR_BAD_PROXY.md): The proxy did not work
- [`proxy_unreachable`](https://skipcap.io/docs/errors/proxy_unreachable.md): The proxy did not respond

## Access and token

- [`missing_auth`](https://skipcap.io/docs/errors/missing_auth.md): The request has no API token
- [`invalid_auth_format`](https://skipcap.io/docs/errors/invalid_auth_format.md): The Authorization header is not in the Bearer format
- [`invalid_api_key`](https://skipcap.io/docs/errors/invalid_api_key.md): The API token is not accepted
- [`ip_not_allowed`](https://skipcap.io/docs/errors/ip_not_allowed.md): The API token is not accepted from this address
- [`insufficient_scope`](https://skipcap.io/docs/errors/insufficient_scope.md): The API token has no right to this operation

## Request format

- [`invalid_json`](https://skipcap.io/docs/errors/invalid_json.md): The request body is not valid JSON
- [`missing_type`](https://skipcap.io/docs/errors/missing_type.md): The task type is missing
- [`invalid_type`](https://skipcap.io/docs/errors/invalid_type.md): Unknown task type
- [`unsupported_type`](https://skipcap.io/docs/errors/unsupported_type.md): This task type is not accepted now
- [`empty_image`](https://skipcap.io/docs/errors/empty_image.md): The image is empty
- [`empty_text`](https://skipcap.io/docs/errors/empty_text.md): The question or the grid task is empty
- [`invalid_image`](https://skipcap.io/docs/errors/invalid_image.md): The image cannot be read
- [`image_too_large`](https://skipcap.io/docs/errors/image_too_large.md): The image is too large
- [`missing_recaptcha_params`](https://skipcap.io/docs/errors/missing_recaptcha_params.md): reCAPTCHA fields are missing
- [`invalid_recaptcha_action`](https://skipcap.io/docs/errors/invalid_recaptcha_action.md): Invalid reCAPTCHA action
- [`invalid_recaptcha_params`](https://skipcap.io/docs/errors/invalid_recaptcha_params.md): reCAPTCHA site_key has an invalid format
- [`invalid_page_url`](https://skipcap.io/docs/errors/invalid_page_url.md): The page address is not valid
- [`unsupported_recaptcha_option`](https://skipcap.io/docs/errors/unsupported_recaptcha_option.md): This reCAPTCHA task option is not accepted
- [`missing_turnstile_params`](https://skipcap.io/docs/errors/missing_turnstile_params.md): Turnstile fields are missing
- [`invalid_turnstile_params`](https://skipcap.io/docs/errors/invalid_turnstile_params.md): Turnstile fields are invalid
- [`invalid_params`](https://skipcap.io/docs/errors/invalid_params.md): Required fields are missing or invalid
- [`forbidden_turnstile_destination`](https://skipcap.io/docs/errors/forbidden_turnstile_destination.md): The page address is not public
- [`invalid_proxy`](https://skipcap.io/docs/errors/invalid_proxy.md): The proxy is invalid
- [`missing_task_id`](https://skipcap.io/docs/errors/missing_task_id.md): task_id is missing
- [`invalid_wait`](https://skipcap.io/docs/errors/invalid_wait.md): The wait value is not valid
- [`invalid_idempotency_key`](https://skipcap.io/docs/errors/invalid_idempotency_key.md): The Idempotency-Key header is not valid
- [`idempotency_conflict`](https://skipcap.io/docs/errors/idempotency_conflict.md): The Idempotency-Key was used for another request
- [`invalid_report_result`](https://skipcap.io/docs/errors/invalid_report_result.md): Unknown report result
- [`ERROR_RECAPTCHA_PARAMS`](https://skipcap.io/docs/errors/ERROR_RECAPTCHA_PARAMS.md): reCAPTCHA parameters are missing or invalid
- [`ERROR_TURNSTILE_PARAMS`](https://skipcap.io/docs/errors/ERROR_TURNSTILE_PARAMS.md): Turnstile parameters are missing or invalid

## Task and result

- [`task_not_found`](https://skipcap.io/docs/errors/task_not_found.md): No task with this task_id
- [`solve_timeout`](https://skipcap.io/docs/errors/solve_timeout.md): The answer was not ready in time
- [`ERROR_CAPTCHA_UNSOLVABLE`](https://skipcap.io/docs/errors/ERROR_CAPTCHA_UNSOLVABLE.md): The task could not be solved
- [`ERROR_TURNSTILE_TIMEOUT`](https://skipcap.io/docs/errors/ERROR_TURNSTILE_TIMEOUT.md): Turnstile was not solved in time
- [`ERROR_BAD_PROXY`](https://skipcap.io/docs/errors/ERROR_BAD_PROXY.md): The proxy did not work
- [`proxy_unreachable`](https://skipcap.io/docs/errors/proxy_unreachable.md): The proxy did not respond
- [`ERROR_TURNSTILE_CHALLENGE_PARAMS_REQUIRED`](https://skipcap.io/docs/errors/ERROR_TURNSTILE_CHALLENGE_PARAMS_REQUIRED.md): Challenge page parameters are missing
- [`task_not_completed`](https://skipcap.io/docs/errors/task_not_completed.md): The task has no answer to report on
- [`report_window_expired`](https://skipcap.io/docs/errors/report_window_expired.md): Too late to report on this answer

## Limits and request rate

- [`quota_exceeded`](https://skipcap.io/docs/errors/quota_exceeded.md): The account request limit is used up
- [`ERROR_RATE_LIMIT`](https://skipcap.io/docs/errors/ERROR_RATE_LIMIT.md): Too many requests
- [`quota_unavailable`](https://skipcap.io/docs/errors/quota_unavailable.md): The account request limit cannot be checked
- [`insufficient_balance`](https://skipcap.io/docs/errors/insufficient_balance.md): The balance is too low
- [`balance_unavailable`](https://skipcap.io/docs/errors/balance_unavailable.md): The balance is temporarily unavailable

## Temporary unavailability

- [`no_slot_available`](https://skipcap.io/docs/errors/no_slot_available.md): The task could not be accepted right now
- [`idempotency_unavailable`](https://skipcap.io/docs/errors/idempotency_unavailable.md): The Idempotency-Key cannot be checked right now
- [`internal_error`](https://skipcap.io/docs/errors/internal_error.md): Server error
- [`unknown_status`](https://skipcap.io/docs/errors/unknown_status.md): The task state is unknown
- [`solver_not_configured`](https://skipcap.io/docs/errors/solver_not_configured.md): This task type is not available now
- [`recaptcha_not_configured`](https://skipcap.io/docs/errors/recaptcha_not_configured.md): reCAPTCHA solving is not available now
- [`turnstile_not_configured`](https://skipcap.io/docs/errors/turnstile_not_configured.md): Turnstile solving is not available now
- [`aws_waf_not_configured`](https://skipcap.io/docs/errors/aws_waf_not_configured.md): AWS WAF solving is not available now
- [`hcaptcha_not_configured`](https://skipcap.io/docs/errors/hcaptcha_not_configured.md): hCaptcha solving is not available now
- [`ERROR_NO_SLOT_AVAILABLE`](https://skipcap.io/docs/errors/ERROR_NO_SLOT_AVAILABLE.md): The task was not completed this time
- [`ERROR_INTERNAL_ERROR`](https://skipcap.io/docs/errors/ERROR_INTERNAL_ERROR.md): Server error

## Unknown error code

Check the endpoint and HTTP status, retry only if the response allows it, and keep the request ID for support.

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.
