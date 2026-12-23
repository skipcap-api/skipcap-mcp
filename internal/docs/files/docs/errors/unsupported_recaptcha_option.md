# unsupported_recaptcha_option

This reCAPTCHA task option is not accepted

## What it means

A reCAPTCHA task came with `options.user_agent`, or a `recaptcha_v3` task came with `options.proxy`. reCAPTCHA tasks take no User-Agent, and `recaptcha_v3` tasks take no proxy.

## What to do

Remove `options.user_agent`, and `options.proxy` from a `recaptcha_v3` task, then send the task again. A `recaptcha_v2` task accepts a proxy in `options.proxy`.

## Can I retry?

No. The same request gets the same error: make the changes above first.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`POST /api/submit`](https://skipcap.io/en/docs/api-reference/submit)
- HTTP status: 422

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
