# idempotency_unavailable

The Idempotency-Key cannot be checked right now

## What it means

The server could not check the `Idempotency-Key` at this moment, or the first request with this `Idempotency-Key` is still being accepted. No new task was created.

## What to do

Wait a few seconds and send the same request with the same `Idempotency-Key` again. The task is created only once.

## Can I retry?

Yes, after a pause. Make the pause longer after each failed attempt.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`POST /api/submit`](https://skipcap.io/en/docs/api-reference/submit)
- HTTP status: 503

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
