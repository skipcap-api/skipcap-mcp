# task_not_completed

The task has no answer to report on

## What it means

`POST /api/report` was sent for a task that is still being solved or ended with an error.

## What to do

Report only on a task with the status `completed`. A task that ended with an error needs no report.

## Can I retry?

Yes, once the task has an answer. A task that ended with an error needs no report.

## Where it comes from

- Operations: [`POST /api/report`](https://skipcap.io/en/docs/api-reference/report)
- HTTP status: 409

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
