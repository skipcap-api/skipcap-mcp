# reCAPTCHA v3 solver API

reCAPTCHA v3 shows the visitor nothing to click. Send the site key, the page address and the action, and get a token to send where the page sends its own. reCAPTCHA Enterprise score keys work the same way.

## What reCAPTCHA v3 is

There is no checkbox and no picture: at most a small badge in a corner of the page. The page calls `grecaptcha.execute` with its site key and an action, such as `login`, and gets a token. The site's server sends the token to Google and gets back a score and the action the token was issued for.

So a v3 task takes three things from the page: the site key, the page address and the action.

## How to find the site key and the action

Look in the HTML and the scripts of the page:

- A script from `google.com/recaptcha/api.js?render=` or `recaptcha.net` followed by a key. That value is the site key; `render=explicit` means reCAPTCHA v2.
- For reCAPTCHA Enterprise the script is `recaptcha/enterprise.js?render=` with the key, and the page calls `grecaptcha.enterprise.execute`.
- The call `grecaptcha.execute(key, {action: 'login'})`: the first argument is the same site key, and `action` is the action. Copy it exactly as written: letters, digits, underscores and slashes, up to 100 characters.
- A page may use several actions, such as `login` when signing in and `submit` on a form. Take the one of the step you need.
- `page_url` is the full address of the page that loads reCAPTCHA v3 with this key, starting with `http://` or `https://`.

## Request and response

Send the task to `POST /api/solve`: the same response returns the token in `answer`. If it returns HTTP 504 with `solve_timeout`, request `GET /api/result` with the `task_id` and `wait=60` until `status` is `completed` or `failed`.

- `Authorization: Bearer` (Required: Yes): Your API token from the dashboard.
- `type: "recaptcha_v3"` (Required: Yes): Always `recaptcha_v3`.
- `site_key` (Required: Yes): The key after `api.js?render=` (for Enterprise, after `enterprise.js?render=`) in the script address; the same key is the first argument of `grecaptcha.execute` or `grecaptcha.enterprise.execute`.
- `page_url` (Required: Yes): The full address of the page that loads reCAPTCHA v3 with this key, starting with `http://` or `https://`.
- `options.action` (Required: Yes): The action the page passes to `grecaptcha.execute`, exactly as written there: letters, digits, underscores and slashes, up to 100 characters.

### POST /api/solve

```sh
curl https://api.skipcap.io/api/solve \
  -H "Authorization: Bearer YOUR_API_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "type": "recaptcha_v3",
    "site_key": "6LeIxAcTAAAAAJcZVRqyHh71UMIEGNQ_MXjiZKhI",
    "page_url": "https://example.com/login",
    "options": {
      "action": "login"
    }
  }'
```

```json
{
  "task_id": "20261020153045.123456789",
  "status": "completed",
  "answer": "03AFcWeA4mR9xQeT2…",
  "billing": {
    "charged": true
  }
}
```

### GET /api/result

```sh
curl "https://api.skipcap.io/api/result?task_id=20261020153045.123456789&wait=60" \
  -H "Authorization: Bearer YOUR_API_TOKEN"
```

```json
{
  "task_id": "20261020153045.123456789",
  "status": "completed",
  "answer": "03AFcWeA4mR9xQeT2…",
  "billing": {
    "charged": true
  }
}
```

## Where the token goes

Use the token the way the page uses its own:

1. Send `answer` wherever the page sends its own token: usually a form field or a request field named `g-recaptcha-response`.
2. Use the token right away. Google's documentation says a token is valid for two minutes and can be verified only once.
3. The site's server checks the action and the score when it verifies the token. The site may reject a token issued for another action.

## The score is not guaranteed

The token does not guarantee a minimum score. Send `options.action` exactly as the page passes it and use the token right away.

If the site rejected the token, send `POST /api/report` with `result: bad` within 5 minutes after the task is solved. Reports show us answers that sites reject.

## reCAPTCHA Enterprise score keys

Send an Enterprise score key as `recaptcha_v3` with the same fields: the key after `enterprise.js?render=`, the page address and the action of `grecaptcha.enterprise.execute` (checkbox, grid and score keys are covered; policy-based keys are separate). No extra parameters are needed.

An Enterprise key with a checkbox is sent as `recaptcha_v2`, as in [reCAPTCHA in Python](https://skipcap.io/docs/recaptcha-python.md).

## reCAPTCHA v3 errors

Every code has a page with what it means and what to do: [Troubleshooting](https://skipcap.io/docs/troubleshooting.md).

- [`invalid_recaptcha_action`](https://skipcap.io/docs/errors/invalid_recaptcha_action.md): `options.action` is missing or has characters other than letters, digits, underscores and slashes.
- [`missing_recaptcha_params`](https://skipcap.io/docs/errors/missing_recaptcha_params.md): `site_key` or `page_url` is empty.
- [`invalid_page_url`](https://skipcap.io/docs/errors/invalid_page_url.md): `page_url` is not a full public address starting with `http://` or `https://`.
- [`unsupported_recaptcha_option`](https://skipcap.io/docs/errors/unsupported_recaptcha_option.md): The task has a proxy or a User-Agent. reCAPTCHA v3 tasks take neither: remove `options.proxy` and `options.user_agent`.
- [`ERROR_CAPTCHA_UNSOLVABLE`](https://skipcap.io/docs/errors/ERROR_CAPTCHA_UNSOLVABLE.md): The task was not solved. Make sure the site key and the action belong to that page, then send a new task.
- [`recaptcha_not_configured`](https://skipcap.io/docs/errors/recaptcha_not_configured.md): Solving reCAPTCHA is not available now; your account is not the reason. Check the [Supported CAPTCHA types](https://skipcap.io/en/capabilities) page and write to [support](mailto:support@skipcap.io) if reCAPTCHA is listed as available there.

## reCAPTCHA v3 questions

### How is reCAPTCHA v3 different from v2?

v2 shows a checkbox and sometimes a photo grid, and its token goes into `g-recaptcha-response`. v3 shows nothing and needs the action the page passes to `grecaptcha.execute`. Send v2 as `recaptcha_v2` and v3 as `recaptcha_v3` with `options.action`.

### Which action do I send?

The one the page passes to `grecaptcha.execute` at the step you need, exactly as written. The site may reject a token issued for another action.

### Is the reCAPTCHA v3 score guaranteed?

No, the score is not guaranteed. Send `options.action` exactly as the page passes it and use the token right away.

### Does it work with reCAPTCHA Enterprise?

Yes, for checkbox, image grid and score keys (not policy-based keys). Send an Enterprise score key as `recaptcha_v3` with the action, and an Enterprise checkbox as `recaptcha_v2`. No extra parameters are needed.

### How do I get a v3 token in Python?

Take the program from [reCAPTCHA in Python](https://skipcap.io/docs/recaptcha-python.md) and send a `recaptcha_v3` task with `options.action`; the rest stays the same. Every example on this page also has a Python tab.

## Related pages

- [reCAPTCHA in Python](https://skipcap.io/docs/recaptcha-python.md): a complete program with `requests`.
- [reCAPTCHA](https://skipcap.io/en/captcha-solver-api/recaptcha): the image grid and the v2 and v3 tokens on one page.
- [POST /api/solve](https://skipcap.io/en/docs/api-reference/solve) and [GET /api/result](https://skipcap.io/en/docs/api-reference/getResult) in the API reference: every field and response.

Before you build, check the [Supported CAPTCHA types](https://skipcap.io/en/capabilities) page: an endpoint being documented does not mean the feature is available.
