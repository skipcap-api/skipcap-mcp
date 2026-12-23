# missing_recaptcha_params

reCAPTCHA fields are missing

## What it means

A `recaptcha_v2` or `recaptcha_v3` task needs `site_key` and `page_url`, and one of them is empty.

## What to do

Pass the `data-sitekey` value from the page in `site_key` and the full page address in `page_url`.

## Can I retry?

No. The same request gets the same error: make the changes above first.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`POST /api/submit`](https://skipcap.io/en/docs/api-reference/submit)
- HTTP status: 422

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
