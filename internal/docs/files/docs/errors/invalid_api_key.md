# invalid_api_key

The API token is not accepted

## What it means

The token after `Bearer` is empty, unknown, revoked or no longer active, or its account is not active. Rarely, a working token gets this code during a short server failure.

## What to do

If the token worked a moment ago, retry once after a pause. Otherwise copy the token from the dashboard again or create a new one. If it repeats with a token you are sure is active, write to support with the request ID.

## Can I retry?

Usually no: make the changes above first. Retry the same request only in the case described above.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`POST /api/submit`](https://skipcap.io/en/docs/api-reference/submit), [`GET /api/result`](https://skipcap.io/en/docs/api-reference/getResult), [`POST /api/report`](https://skipcap.io/en/docs/api-reference/report), [`GET /api/balance`](https://skipcap.io/en/docs/api-reference/getBalance)
- HTTP status: 401

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
