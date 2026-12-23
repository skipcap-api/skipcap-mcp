# forbidden_turnstile_destination

The page address is not public

## What it means

The host in `page_url` is a local or private network address, or the domain does not exist.

## What to do

Pass the public address of the page with the widget. Addresses on `localhost`, internal domains and private IP addresses are not accepted. If the domain is public, send the task again after a pause.

## Can I retry?

Usually no: make the changes above first. Retry the same request only in the case described above.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`POST /api/submit`](https://skipcap.io/en/docs/api-reference/submit)
- HTTP status: 422

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
