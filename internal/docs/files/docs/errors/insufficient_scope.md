# insufficient_scope

The API token has no right to this operation

## What it means

The token is accepted, but this operation is not allowed to it. Tokens from the dashboard may both send tasks and read the balance; this code comes to a token issued with fewer rights.

## What to do

Create a token on the Tokens page of the [dashboard](https://skipcap.io/en/dashboard) and send the request with it. If support issued your token, write to support@skipcap.io with the request ID.

## Can I retry?

No. The same request gets the same error: make the changes above first.

## Where it comes from

- Operations: [`GET /api/balance`](https://skipcap.io/en/docs/api-reference/getBalance)
- HTTP status: 403

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
