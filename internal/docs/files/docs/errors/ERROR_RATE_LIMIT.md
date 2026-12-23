# ERROR_RATE_LIMIT

Too many requests

## What it means

Too many requests came in a short time.

## What to do

Pause, then retry with a longer pause after each attempt. Spread requests evenly instead of sending them in bursts. If the response has a `Retry-After` header, wait at least that many seconds.

## Can I retry?

Yes, after a pause. Make the pause longer after each failed attempt.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`POST /api/submit`](https://skipcap.io/en/docs/api-reference/submit), [`GET /api/result`](https://skipcap.io/en/docs/api-reference/getResult), [`POST /api/report`](https://skipcap.io/en/docs/api-reference/report), [`GET /api/balance`](https://skipcap.io/en/docs/api-reference/getBalance)
- HTTP status: 429

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
