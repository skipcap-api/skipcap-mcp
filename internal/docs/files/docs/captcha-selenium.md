# Solve CAPTCHA in Selenium

A standalone Python program for a page open in Selenium using the official `skipcap` SDK: it reads the site key of reCAPTCHA v2 or Turnstile from the page, gets a token, injects it into the widget's form, and submits.

## What you need

- An API token. [Sign in](https://skipcap.io/en/sign-in) with Google, create a token in the [dashboard](https://skipcap.io/en/dashboard), and set `SKIPCAP_API_KEY` (or pass `SkipCap("YOUR_API_TOKEN")`).
- Python 3.11+, the `skipcap` SDK, Selenium 4, and Chrome. Selenium 4.6 and newer finds the driver for Chrome itself.
- The address of the page containing the widget — this script is self-contained and needs no extra helper files.

```sh
python3 -m pip install skipcap selenium
```

## Find the widget and its site key

The program looks for the widget on the open page: `.g-recaptcha` for reCAPTCHA and `.cf-turnstile` for Turnstile, and reads its `data-sitekey`. `page_url` is the address of the open page.

If the site draws the widget from a script, take the key from the `grecaptcha.render` or `turnstile.render` call instead, and change the `[data-sitekey]` selector in `WIDGETS` to the element the widget is drawn in.

## The complete program

Save the code as `selenium_captcha.py`, export `SKIPCAP_API_KEY`, replace the sample address with your page, and run `python3 selenium_captcha.py`.

`solve_widget()` finds the widget, solves it through `SkipCap`, writes the token into the widget's enclosing `<form>`, and invokes `data-callback` if present. If the callback was not called, the script clicks the submit button and waits for navigation; if the callback already submits the form, clicking is skipped to prevent a double submit. The browser is closed even when something fails.

```python
"""Solve reCAPTCHA v2 or Turnstile on a page open in Selenium."""

from selenium import webdriver
from selenium.webdriver.common.by import By
from selenium.webdriver.support import expected_conditions
from selenium.webdriver.support.ui import WebDriverWait
from skipcap import SkipCap

# Map each task type to its widget selector and hidden response field.
WIDGETS = {
    "recaptcha_v2": (".g-recaptcha[data-sitekey]", "g-recaptcha-response"),
    "turnstile": (".cf-turnstile[data-sitekey]", "cf-turnstile-response"),
}

PUT_TOKEN = """
const [widget, name, token, callback] = arguments;
const form = widget && typeof widget.closest === "function"
  ? widget.closest("form")
  : null;
const allFields = Array.from(document.getElementsByName(name));
const scoped = form ? allFields.filter((el) => form.contains(el)) : [];
const fields = scoped.length ? scoped : allFields;
for (const field of fields) field.value = token;
let owner = window;
let handler = window;
for (const part of callback ? callback.split(".") : []) {
  owner = handler;
  handler = handler == null ? undefined : handler[part];
}
const called = Boolean(callback) && typeof handler === "function";
if (called) handler.call(owner, token);
return [fields.length, called];
"""


def warn_user_agent(sent, solution):
    """Say so when the answer names a User-Agent other than the one sent."""
    if sent and solution.user_agent and solution.user_agent != sent:
        print(f"Warning: apply the token with the User-Agent {solution.user_agent}")


def solve_widget(client, driver, kind):
    """Get a token for the widget of the page and give it to the page."""
    selector, field = WIDGETS[kind]
    widget = WebDriverWait(driver, 30).until(
        expected_conditions.presence_of_element_located((By.CSS_SELECTOR, selector))
    )
    site_key = widget.get_attribute("data-sitekey")
    if kind == "turnstile":
        user_agent = driver.execute_script("return navigator.userAgent")
        solution = client.turnstile(
            site_key=site_key,
            page_url=driver.current_url,
            action=widget.get_attribute("data-action") or None,
            data=widget.get_attribute("data-cdata") or None,
            user_agent=user_agent,
        )
        warn_user_agent(user_agent, solution)
    else:
        solution = client.recaptcha_v2(
            site_key=site_key,
            page_url=driver.current_url,
        )
    callback = widget.get_attribute("data-callback")
    filled, called = driver.execute_script(PUT_TOKEN, widget, field, solution.answer, callback)
    if not filled and not called:
        raise RuntimeError(f"the page has no {field} field and no callback")
    return solution, called


if __name__ == "__main__":
    # Reads SKIPCAP_API_KEY from the environment, or pass SkipCap("YOUR_API_TOKEN").
    with SkipCap() as client:
        driver = webdriver.Chrome()
        try:
            driver.get("https://example.com/login")
            solution, called = solve_widget(client, driver, "recaptcha_v2")
            # Skip clicking if data-callback already submits the form.
            if not called:
                button = driver.find_element(By.CSS_SELECTOR, "form [type=submit]")
                button.click()
                WebDriverWait(driver, 30).until(expected_conditions.staleness_of(button))
            print(driver.current_url, driver.title)
        finally:
            driver.quit()
```

## How the token gets onto the page

The widget keeps its token in a hidden field: `g-recaptcha-response` for reCAPTCHA, `cf-turnstile-response` for Turnstile. The script scopes injection to the widget's enclosing `<form>` (falling back to document-wide fields if the widget is outside a form).

If the widget has a `data-callback` attribute, the script calls that function with the token and skips the extra submit click when the callback already handles submission.

Use the token soon: it is valid for a short time and only once. How long, is on the [reCAPTCHA](https://skipcap.io/en/captcha-solver-api/recaptcha) and [Cloudflare Turnstile](https://skipcap.io/en/captcha-solver-api/turnstile) pages.

## Turnstile

For Turnstile, call `solve_widget(client, driver, "turnstile")`. The script passes the browser's `navigator.userAgent` as `user_agent` and forwards `data-action` and `data-cdata` as `action` and `data`. If `solution.user_agent` differs from the browser User-Agent, it prints a warning.

## reCAPTCHA v3 and the challenge page

reCAPTCHA v3 has no widget on the page: take the key and the action from `grecaptcha.execute` and call `client.recaptcha_v3(...)`, as on [reCAPTCHA v3](https://skipcap.io/docs/recaptcha-v3.md).

On the Cloudflare “Just a moment…” page the token goes back through the callback of `turnstile.render`: see [the Cloudflare challenge page](https://skipcap.io/docs/cloudflare-challenge.md).

For AWS WAF HTTP 202 challenges or HTTP 405 CAPTCHAs, obtain `aws-waf-token` through the same proxy and add it to the browser context with `solution.user_agent`: see the [AWS WAF guide](https://skipcap.io/docs/aws-waf.md).

For hCaptcha checkbox, invisible, and Enterprise widgets, see the [hCaptcha guide](https://skipcap.io/docs/hcaptcha.md).

SDK errors inherit from `SkipCapError`; what each error code means is in [Troubleshooting](https://skipcap.io/docs/troubleshooting.md).

## Next steps

- [CAPTCHA in Playwright](https://skipcap.io/docs/captcha-playwright.md): the same standalone SDK program for Playwright, plus Puppeteer, Patchright, and Nodriver.
- [reCAPTCHA in Python](https://skipcap.io/docs/recaptcha-python.md) and [Turnstile in Python](https://skipcap.io/docs/turnstile-python.md): the SDK calls, parameters, and errors step by step.
- [CAPTCHA in Node.js](https://skipcap.io/docs/captcha-nodejs.md): the official `skipcap` SDK in Node.js.

Before you build, check the [Supported CAPTCHA types](https://skipcap.io/en/capabilities) page: an endpoint being documented does not mean the feature is available.
