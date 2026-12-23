# invalid_auth_format

The Authorization header is not in the Bearer format

## What it means

The `Authorization` header is present, but it does not start with `Bearer` and a space.

## What to do

Write the header exactly as `Authorization: Bearer YOUR_API_TOKEN`: `Bearer` with a capital B, one space, then the token without quotes.

## Can I retry?

No. The same request gets the same error: make the changes above first.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`POST /api/submit`](https://skipcap.io/en/docs/api-reference/submit), [`GET /api/result`](https://skipcap.io/en/docs/api-reference/getResult), [`POST /api/report`](https://skipcap.io/en/docs/api-reference/report), [`GET /api/balance`](https://skipcap.io/en/docs/api-reference/getBalance)
- HTTP status: 401

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
