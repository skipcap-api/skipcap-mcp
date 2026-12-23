# invalid_turnstile_params

Turnstile fields are invalid

## What it means

A Turnstile field is too long or malformed: for example, `page_url` is not a full `http` or `https` address, or `options.action` or `options.data` has characters other than Latin letters, digits, `_` and `-`.

## What to do

Copy the values from the page as they are and pass the full page address, including `https://`, without the part after `#`.

## Can I retry?

No. The same request gets the same error: make the changes above first.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`POST /api/submit`](https://skipcap.io/en/docs/api-reference/submit)
- HTTP status: 422

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
