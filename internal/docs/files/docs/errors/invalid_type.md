# invalid_type

Unknown task type

## What it means

The `type` value is not a task type of the API. The value is case-sensitive.

## What to do

Use `image`, `text`, `grid`, `recaptcha_v2`, `recaptcha_v3`, `turnstile`, `aws_waf`, `hcaptcha` or `akamai_web` in lowercase, with the fields that type needs (see the API reference). What is available now is on the [Supported CAPTCHA types](https://skipcap.io/en/capabilities) page.

## Can I retry?

No. The same request gets the same error: make the changes above first.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`POST /api/submit`](https://skipcap.io/en/docs/api-reference/submit)
- HTTP status: 400

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
