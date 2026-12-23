# ERROR_BAD_PROXY

The proxy did not work

## What it means

Comes in `error.message` of a task that ended with `failed`, together with `error.code` set to `proxy_unreachable`: the proxy in `options.proxy` did not respond or refused the connection. Such a task is not charged to your balance: up to 5 such tasks per proxy (address and port) and up to 20 per account in the last 24 hours; beyond that it is charged as usual. The `billing` field of the answer shows whether the task was charged. A wrong proxy format or an address that is not public is refused when the task is sent, with [invalid_proxy](https://skipcap.io/docs/errors/invalid_proxy.md).

The JSON API can also return this code in `error.message` of a [task that ended with an error](https://skipcap.io/docs/troubleshooting.md).

## What to do

Check that the proxy is running and accepts this login and password, or pass another proxy, then send a new task. More on this failure: [proxy_unreachable](https://skipcap.io/docs/errors/proxy_unreachable.md).

## Can I retry?

No. The same request gets the same error: make the changes above first.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`GET /api/result`](https://skipcap.io/en/docs/api-reference/getResult)
- HTTP status: 200

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
