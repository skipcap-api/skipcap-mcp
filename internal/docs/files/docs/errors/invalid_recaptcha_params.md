# invalid_recaptcha_params

reCAPTCHA site_key has an invalid format

## What it means

`site_key` must be 1–256 ASCII letters, digits, underscores or hyphens and must not start with a hyphen.

## What to do

Copy the `data-sitekey` value from the page exactly, without spaces, quotes or extra characters.

## Can I retry?

No. The same request gets the same error: make the changes above first.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`POST /api/submit`](https://skipcap.io/en/docs/api-reference/submit)
- HTTP status: 422

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
