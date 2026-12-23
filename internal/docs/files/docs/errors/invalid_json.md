# invalid_json

The request body is not valid JSON

## What it means

The body could not be read: a JSON syntax error, a field of the wrong type (for example, a number sent as a string) or no `Content-Type: application/json` header.

## What to do

Check the JSON with a validator, compare field types with the API reference and send the `Content-Type: application/json` header.

## Can I retry?

No. The same request gets the same error: make the changes above first.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`POST /api/submit`](https://skipcap.io/en/docs/api-reference/submit), [`POST /api/report`](https://skipcap.io/en/docs/api-reference/report)
- HTTP status: 400

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
