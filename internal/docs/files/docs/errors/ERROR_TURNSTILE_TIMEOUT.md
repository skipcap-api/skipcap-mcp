# ERROR_TURNSTILE_TIMEOUT

Turnstile was not solved in time

## What it means

No Turnstile token was received before the task deadline.

The JSON API can also return this code in `error.message` of a [task that ended with an error](https://skipcap.io/docs/troubleshooting.md).

## What to do

Send the task again. Check `site_key` and `page_url`, and that your proxy works if you pass one.

## Can I retry?

Yes. Send the task again as a new task.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`GET /api/result`](https://skipcap.io/en/docs/api-reference/getResult)
- HTTP status: 200

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
