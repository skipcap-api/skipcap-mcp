# invalid_idempotency_key

The Idempotency-Key header is not valid

## What it means

`POST /api/submit` or `POST /api/solve` got an `Idempotency-Key` that is empty, longer than 255 characters or has control characters, or the header came more than once. No task was created.

## What to do

Send one `Idempotency-Key` header of 1 to 255 characters, for example a UUID, or leave it out.

## Can I retry?

No. The same request gets the same error: make the changes above first.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`POST /api/submit`](https://skipcap.io/en/docs/api-reference/submit)
- HTTP status: 400

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
