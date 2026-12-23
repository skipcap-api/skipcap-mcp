# missing_task_id

task_id is missing

## What it means

`GET /api/result` or `POST /api/report` was called without `task_id`.

## What to do

Pass the `task_id` from the `/api/submit` or `/api/solve` response: `GET /api/result?task_id=...`.

## Can I retry?

No. The same request gets the same error: make the changes above first.

## Where it comes from

- Operations: [`GET /api/result`](https://skipcap.io/en/docs/api-reference/getResult), [`POST /api/report`](https://skipcap.io/en/docs/api-reference/report)
- HTTP status: 400

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
