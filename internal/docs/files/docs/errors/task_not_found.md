# task_not_found

No task with this task_id

## What it means

Your account has no task with this `task_id`: the id is wrong, the task belongs to another account, or its result was deleted after the storage period.

## What to do

Use the `task_id` from the `/api/submit` or `/api/solve` response with a token of the same account. If the result was deleted, send the task again.

## Can I retry?

No. The same request gets the same error: make the changes above first.

## Where it comes from

- Operations: [`GET /api/result`](https://skipcap.io/en/docs/api-reference/getResult), [`POST /api/report`](https://skipcap.io/en/docs/api-reference/report)
- HTTP status: 404

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
