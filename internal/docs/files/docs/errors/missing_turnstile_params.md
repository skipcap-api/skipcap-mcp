# missing_turnstile_params

Turnstile fields are missing

## What it means

A `turnstile` task needs `site_key` and `page_url`, and one of them is empty.

## What to do

Pass the `data-sitekey` value of the widget in `site_key` and the full address of the page with the widget in `page_url`.

## Can I retry?

No. The same request gets the same error: make the changes above first.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`POST /api/submit`](https://skipcap.io/en/docs/api-reference/submit)
- HTTP status: 422

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
