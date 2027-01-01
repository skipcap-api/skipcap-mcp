# invalid_page_url

The page address is not valid

## What it means

A task came with a malformed or non-`http(s)` URL (`page_url` for reCAPTCHA, `page_url` / `material.script_url` without userinfo for `akamai_web`, `website_url` / `page_url` for AWS WAF and hCaptcha, or `challenge_script` / `captcha_script` for AWS WAF), or with a non-public host for reCAPTCHA, AWS WAF, or hCaptcha (missing URLs on `akamai_web` script flows return `missing_akamai_params`).

## What to do

Pass a full `http://` or `https://` address without embedded credentials. For reCAPTCHA, AWS WAF (including optional script URLs), and hCaptcha, `localhost`, internal domains and private IP addresses are rejected.

## Can I retry?

No. The same request gets the same error: make the changes above first.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`POST /api/submit`](https://skipcap.io/en/docs/api-reference/submit)
- HTTP status: 422

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
