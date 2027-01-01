# proxy_unreachable

The proxy did not respond

## What it means

The task ended with `failed`: the proxy in `options.proxy` did not respond or refused the connection. Such a task is free while the free-failure allowance holds; beyond that it is charged as usual. The `billing` field of the answer shows whether the task was charged. If the task was not charged, `billing` has `charged: false` and `reason: client_proxy_failure`; over the limit it has `reason: client_proxy_failure_limit` and `charged: true`.

When a task ends because the supplied proxy failed (HTTP 200, `status: failed`), `error.code` is `proxy_unreachable` — carrying `ERROR_BAD_PROXY` in `error.message` for CAPTCHA tasks, or explanatory prose and `error.akamai_failure.code` (`proxy_unreachable`) for `akamai_web` ([details](https://skipcap.io/docs/troubleshooting.md)).

## What to do

Check that the proxy is running and accepts this login and password, or pass another proxy, then send a new task. If the proxy was down only for a moment, the same task may go through when sent again.

## Can I retry?

Usually no: make the changes above first. Retry the same request only in the case described above.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`GET /api/result`](https://skipcap.io/en/docs/api-reference/getResult)
- HTTP status: 200

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
