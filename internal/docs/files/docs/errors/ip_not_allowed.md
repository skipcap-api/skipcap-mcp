# ip_not_allowed

The API token is not accepted from this address

## What it means

The token has a list of trusted addresses in the dashboard, and the request came from an address outside the list.

## What to do

On the Tokens page of the dashboard, add the address your server sends requests from, or clear the list so the token is accepted from any address. The change applies from the next request.

## Can I retry?

No. The same request gets the same error: make the changes above first.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`POST /api/submit`](https://skipcap.io/en/docs/api-reference/submit), [`GET /api/result`](https://skipcap.io/en/docs/api-reference/getResult), [`POST /api/report`](https://skipcap.io/en/docs/api-reference/report), [`GET /api/balance`](https://skipcap.io/en/docs/api-reference/getBalance)
- HTTP status: 403

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
