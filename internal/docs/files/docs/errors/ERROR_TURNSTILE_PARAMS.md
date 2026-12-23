# ERROR_TURNSTILE_PARAMS

Turnstile parameters are missing or invalid

## What it means

A Turnstile task has no `site_key` or `page_url`, a parameter is too long or malformed, or `page_url` is not a public `http` or `https` address.

The JSON API can also return this code in `error.message` of a [task that ended with an error](https://skipcap.io/docs/troubleshooting.md).

## What to do

Pass the `data-sitekey` value of the widget in `site_key` and the full public page address in `page_url`. Copy `options.action` and `options.data` from the page as they are.

## Can I retry?

No. The same request gets the same error: make the changes above first.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`GET /api/result`](https://skipcap.io/en/docs/api-reference/getResult)
- HTTP status: 200

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
