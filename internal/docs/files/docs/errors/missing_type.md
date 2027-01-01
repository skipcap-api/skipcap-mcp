# missing_type

The task type is missing

## What it means

The body has no `type` field, or it is empty.

## What to do

Add `type`: `image`, `text`, `grid`, `recaptcha_v2`, `recaptcha_v3`, `turnstile`, `aws_waf`, `hcaptcha` or `akamai_web`, with the fields that type needs.

## Can I retry?

No. The same request gets the same error: make the changes above first.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`POST /api/submit`](https://skipcap.io/en/docs/api-reference/submit)
- HTTP status: 400

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
