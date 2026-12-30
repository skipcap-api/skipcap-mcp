# invalid_proxy

The proxy is invalid

## What it means

`options.proxy` of a `recaptcha_v2`, `turnstile`, `aws_waf` or `hcaptcha` task is not a valid proxy: it is not an object, a field is missing or wrong, or the proxy host is not a public address.

## What to do

Pass `options.proxy` as an object: `type` (`http`, `https`, `socks4` or `socks5`), `host`, `port` from 1 to 65535, plus `login` and `password` if the proxy needs them, both or neither. A URL string such as `socks5://login:password@proxy.example.com:1080` is not accepted. Addresses on `localhost`, internal domains and private IP addresses are not accepted either.

## Can I retry?

No. The same request gets the same error: make the changes above first.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`POST /api/submit`](https://skipcap.io/en/docs/api-reference/submit)
- HTTP status: 422

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
