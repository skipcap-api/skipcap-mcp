# quota_exceeded

The account request limit is used up

## What it means

Your account has reached its request limit. Another token of the same account does not help.

## What to do

Stop sending tasks: unlike `ERROR_RATE_LIMIT`, a short pause does not help. To continue, write to support at support@skipcap.io.

## Can I retry?

Not until the account limit changes: until then every new task gets the same answer.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`POST /api/submit`](https://skipcap.io/en/docs/api-reference/submit)
- HTTP status: 429

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
