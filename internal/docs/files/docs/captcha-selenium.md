# Solve CAPTCHA in Selenium

A Python program for a page open in Selenium: it takes the site key of reCAPTCHA v2 or Turnstile from the page, gets a token through the API, puts it where the widget puts it and submits the form.

## What you need

- An API token. [Sign in](https://skipcap.io/en/sign-in) with Google and create a token in the [dashboard](https://skipcap.io/en/dashboard).
- Python 3, Selenium 4 and Chrome. Selenium 4.6 and newer finds the driver for Chrome itself.
- The programs of [reCAPTCHA in Python](https://skipcap.io/docs/recaptcha-python.md) and [Turnstile in Python](https://skipcap.io/docs/turnstile-python.md), saved as `solve_recaptcha.py` and `solve_turnstile.py` in the same folder, with your API token in them. This program takes `solve()` from them.

```sh
python3 -m pip install requests selenium
```

## Find the widget and its site key

The program looks for the widget on the open page: `.g-recaptcha` for reCAPTCHA and `.cf-turnstile` for Turnstile, and reads its `data-sitekey`. `page_url` is the address of the open page.

If the site draws the widget from a script, take the key from the `grecaptcha.render` or `turnstile.render` call instead, and change the `[data-sitekey]` selector in `WIDGETS` to the element the widget is drawn in.

## The complete program

Save the code as `selenium_captcha.py` next to the two programs, replace the sample address with your page and run `python3 selenium_captcha.py`.

`solve_widget()` finds the widget, builds the task from it, gets the token with `solve()` of the Python guide and gives it to the page; if the page has neither the field nor the callback, it stops with an error. Then the program clicks the submit button, waits for the next page and prints its address and title. The browser is closed even when something fails.

```python
"""Solve reCAPTCHA v2 or Turnstile on a page open in Selenium."""

from selenium import webdriver
from selenium.webdriver.common.by import By
from selenium.webdriver.support import expected_conditions
from selenium.webdriver.support.ui import WebDriverWait

# The programs of the "reCAPTCHA in Python" and "Turnstile in Python" guides,
# saved next to this file: they send the task and wait for the token.
import solve_recaptcha
import solve_turnstile

# The widget, the field where the widget keeps its token, and solve().
WIDGETS = {
    "recaptcha_v2": (
        ".g-recaptcha[data-sitekey]",
        "g-recaptcha-response",
        solve_recaptcha.solve,
    ),
    "turnstile": (
        ".cf-turnstile[data-sitekey]",
        "cf-turnstile-response",
        solve_turnstile.solve,
    ),
}

PUT_TOKEN = """
const [name, token, callback] = arguments;
const fields = document.getElementsByName(name);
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


def warn_user_agent(task, result):
    """Say so when the answer names a User-Agent other than the one sent."""
    sent = task.get("options", {}).get("user_agent")
    user_agent = result.get("metadata", {}).get("user_agent")
    if sent and user_agent and user_agent != sent:
        print(f"Warning: apply the token with the User-Agent {user_agent}")


def solve_widget(driver, kind):
    """Get a token for the widget of the page and give it to the page."""
    selector, field, solve = WIDGETS[kind]
    widget = WebDriverWait(driver, 30).until(
        expected_conditions.presence_of_element_located((By.CSS_SELECTOR, selector))
    )
    task = {
        "type": kind,
        "site_key": widget.get_attribute("data-sitekey"),
        "page_url": driver.current_url,
    }
    if kind == "turnstile":
        options = {"user_agent": driver.execute_script("return navigator.userAgent")}
        for attribute, key in (("data-action", "action"), ("data-cdata", "data")):
            value = widget.get_attribute(attribute)
            if value:
                options[key] = value
        task["options"] = options
    result = solve(task)
    warn_user_agent(task, result)
    callback = widget.get_attribute("data-callback")
    filled, called = driver.execute_script(PUT_TOKEN, field, result["answer"], callback)
    if not filled and not called:
        raise RuntimeError(f"the page has no {field} field and no callback")
    return result


if __name__ == "__main__":
    driver = webdriver.Chrome()
    try:
        driver.get("https://example.com/login")
        solve_widget(driver, "recaptcha_v2")
        button = driver.find_element(By.CSS_SELECTOR, "form [type=submit]")
        button.click()
        WebDriverWait(driver, 30).until(expected_conditions.staleness_of(button))
        print(driver.current_url, driver.title)
    finally:
        driver.quit()
```

## How the token gets onto the page

The widget keeps its token in a hidden field: `g-recaptcha-response` for reCAPTCHA, `cf-turnstile-response` for Turnstile. The program writes the token into every field with that name.

If the widget has a `data-callback` attribute, the page waits for that function to be called with the token, and the program calls it. When the callback sends the form itself, the click is not needed.

Use the token soon: it is valid for a short time and only once. How long, is on the [reCAPTCHA](https://skipcap.io/en/captcha-solver-api/recaptcha) and [Cloudflare Turnstile](https://skipcap.io/en/captcha-solver-api/turnstile) pages.

## Turnstile

For Turnstile, call `solve_widget(driver, "turnstile")`. The token is used in this browser, so the task carries its User-Agent in `options.user_agent`, and the widget's `data-action` and `data-cdata` go into `options.action` and `options.data`. If `metadata.user_agent` in the answer names another User-Agent, the program prints a warning: apply the token with that one.

## reCAPTCHA v3 and the challenge page

reCAPTCHA v3 has no widget on the page: take the key and the action from the `grecaptcha.execute` call and send a `recaptcha_v3` task, as on [reCAPTCHA v3](https://skipcap.io/docs/recaptcha-v3.md).

On the Cloudflare “Just a moment…” page the token goes back through the callback of `turnstile.render`: see [the Cloudflare challenge page](https://skipcap.io/docs/cloudflare-challenge.md).

API errors come from `solve()`; what each code means is in [Troubleshooting](https://skipcap.io/docs/troubleshooting.md).

## Next steps

- [CAPTCHA in Playwright](https://skipcap.io/docs/captcha-playwright.md): the same program for Playwright.
- [reCAPTCHA in Python](https://skipcap.io/docs/recaptcha-python.md) and [Turnstile in Python](https://skipcap.io/docs/turnstile-python.md): the task, the result and the errors step by step.
- [CAPTCHA in Node.js](https://skipcap.io/docs/captcha-nodejs.md): the same API from Node.js.

Before you build, check the [Supported CAPTCHA types](https://skipcap.io/en/capabilities) page: an endpoint being documented does not mean the feature is available.
