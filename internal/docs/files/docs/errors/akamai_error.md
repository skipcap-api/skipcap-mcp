# akamai_error

The Akamai task failed

## What it means

The `akamai_web` task could not produce a usable answer from the inputs passed in `material`. Unsolved tasks are not charged (`billing.charged` is `false`).

When a task ends with an error (HTTP 200, `status: failed`), the JSON API returns this code directly in `error.code` (and `error.akamai_failure.code` for `akamai_web` tasks), with prose in `error.message` ([details](https://skipcap.io/docs/troubleshooting.md)).

## What to do

Verify that `page_url`, `material.family`, fresh scripts or challenge values, `user_agent` and `accept_language` match the target page, then send a new task.

## Can I retry?

Usually no: make the changes above first. Retry the same request only in the case described above.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`GET /api/result`](https://skipcap.io/en/docs/api-reference/getResult)
- HTTP status: 200

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
