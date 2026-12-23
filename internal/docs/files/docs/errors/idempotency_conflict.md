# idempotency_conflict

The Idempotency-Key was used for another request

## What it means

In the last 24 hours this `Idempotency-Key` came with a different request body or to a different endpoint. No task was created.

## What to do

Repeat a request only with the same body and the same `Idempotency-Key`. For a new task, send a new value, such as a new UUID.

## Can I retry?

No. The same request gets the same error: make the changes above first.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`POST /api/submit`](https://skipcap.io/en/docs/api-reference/submit)
- HTTP status: 409

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
