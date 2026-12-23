# invalid_wait

The wait value is not valid

## What it means

`GET /api/result` got a `wait` that is not a whole number of seconds from 0 to 60.

## What to do

Send `wait` as a whole number from `0` to `60`, for example `GET /api/result?task_id=...&wait=60`, or leave it out to get the current state at once.

## Can I retry?

No. The same request gets the same error: make the changes above first.

## Where it comes from

- Operations: [`GET /api/result`](https://skipcap.io/en/docs/api-reference/getResult)
- HTTP status: 400

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
