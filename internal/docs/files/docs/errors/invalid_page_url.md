# invalid_page_url

The page address is not valid

## What it means

A reCAPTCHA, AWS WAF or hCaptcha task came with a URL field (`page_url` for reCAPTCHA, `website_url` or `page_url` for AWS WAF and hCaptcha, or `challenge_script` / `captcha_script` for AWS WAF) that is not a full address starting with `http://` or `https://`, or whose host is not public.

## What to do

Pass a full public `http://` or `https://` address for the page (and for any optional AWS WAF script URL). Addresses on `localhost`, internal domains or private IP addresses are rejected.

## Can I retry?

No. The same request gets the same error: make the changes above first.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`POST /api/submit`](https://skipcap.io/en/docs/api-reference/submit)
- HTTP status: 422

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
