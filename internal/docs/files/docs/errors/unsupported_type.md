# unsupported_type

This task type is not accepted now

## What it means

Rare: tasks of this type are not accepted now. A type that is turned off usually gets `solver_not_configured`, `recaptcha_not_configured`, `turnstile_not_configured`, `aws_waf_not_configured`, `hcaptcha_not_configured` or `akamai_not_configured` instead.

## What to do

Check the [Supported CAPTCHA types](https://skipcap.io/en/capabilities) page. If the type is listed as available there, write to support with the request ID.

## Can I retry?

Not until this type is available: until then the same request gets the same error.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`POST /api/submit`](https://skipcap.io/en/docs/api-reference/submit)
- HTTP status: 422

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
