# invalid_page_url

The page address is not valid

## What it means

A reCAPTCHA task came with a `page_url` that is not a full address starting with `http://` or `https://`, or whose host is not public.

## What to do

Pass the full public address of the page with the widget. Pages on `localhost`, internal domains or private IP addresses cannot be solved.

## Can I retry?

No. The same request gets the same error: make the changes above first.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`POST /api/submit`](https://skipcap.io/en/docs/api-reference/submit)
- HTTP status: 422

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
