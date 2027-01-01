# solver_deadline_exceeded

Challenge solving timed out

## What it means

The task did not finish within the task time limit. Unsolved tasks are not charged.

When a task ends with an error (HTTP 200, `status: failed`), the JSON API returns this code directly in `error.code` (and `error.akamai_failure.code` for `akamai_web` tasks), with prose in `error.message` ([details](https://skipcap.io/docs/troubleshooting.md)).

## What to do

Send a new task with fresh page inputs; if `429` (`ERROR_RATE_LIMIT`) is returned, back off briefly before you retry (on `GET /api/result`, respect `Retry-After`). If the timeout persists for the same URL, check script sizes, response overrides, and challenge inputs before contacting support.

## Can I retry?

Yes. Send the task again as a new task.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`GET /api/result`](https://skipcap.io/en/docs/api-reference/getResult)
- HTTP status: 200

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
