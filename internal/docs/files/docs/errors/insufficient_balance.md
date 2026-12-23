# insufficient_balance

The balance is too low

## What it means

The balance does not have enough money for this task, so the task was not created and nothing was charged.

## What to do

Top up the balance on the Balance page of the [dashboard](https://skipcap.io/en/dashboard), then send the task again. `GET /api/balance` shows how much is left.

## Can I retry?

No. The same request gets the same error: make the changes above first.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`POST /api/submit`](https://skipcap.io/en/docs/api-reference/submit)
- HTTP status: 402

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
