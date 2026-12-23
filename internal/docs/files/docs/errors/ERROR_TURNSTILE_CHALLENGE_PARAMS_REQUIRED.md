# ERROR_TURNSTILE_CHALLENGE_PARAMS_REQUIRED

Challenge page parameters are missing

## What it means

The address returns the Cloudflare challenge page, and the task has no `options.page_data`.

The JSON API can also return this code in `error.message` of a [task that ended with an error](https://skipcap.io/docs/troubleshooting.md).

## What to do

Send the task again with the `chlPageData` value of the page in `options.page_data`, plus `data` and `action` if the page has them.

## Can I retry?

No. The same request gets the same error: make the changes above first.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`GET /api/result`](https://skipcap.io/en/docs/api-reference/getResult)
- HTTP status: 200

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
