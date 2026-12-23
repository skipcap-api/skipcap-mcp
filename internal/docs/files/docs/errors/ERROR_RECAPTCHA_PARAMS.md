# ERROR_RECAPTCHA_PARAMS

reCAPTCHA parameters are missing or invalid

## What it means

A reCAPTCHA task has an empty or malformed `site_key` or `page_url`. It also comes in `error.message` of a task that ended with `failed` when the page at `page_url` did not match the task once it was opened: its `data-sitekey` was not the `site_key` of the task, or the page led to another site. Such a task is not charged to your balance: up to 5 such tasks per `site_key` and site and up to 20 per account in the last 24 hours; beyond that it is charged as usual. The `billing` field of the answer shows whether the task was charged.

The JSON API can also return this code in `error.message` of a [task that ended with an error](https://skipcap.io/docs/troubleshooting.md).

## What to do

Pass the `data-sitekey` value from the page in `site_key` and the full page address in `page_url`.

## Can I retry?

No. The same request gets the same error: make the changes above first.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`GET /api/result`](https://skipcap.io/en/docs/api-reference/getResult)
- HTTP status: 200

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
