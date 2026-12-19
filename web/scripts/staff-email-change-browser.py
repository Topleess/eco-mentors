"""Chromium leg of TestStaffEmailChangeThroughNextBFF, with synthetic data on stdin."""

import json
import sys
from urllib.parse import urlsplit

from playwright.sync_api import expect, sync_playwright


def main():
    fixture = json.load(sys.stdin)
    origin = fixture["origin"]
    with sync_playwright() as playwright:
        browser = playwright.chromium.launch()
        try:
            context = browser.new_context()
            context.add_cookies([
                {"name": "admin_session", "value": fixture["session"], "url": origin, "httpOnly": True}
            ])
            page = context.new_page()
            page.route("**/*", lambda route: route.continue_() if route.request.url.startswith(origin + "/") else route.abort())
            confirmation = origin + "/en/admin/staff/confirm-email"
            page.goto(confirmation)
            code = page.get_by_label("Confirmation code")
            expect(code).to_have_attribute("type", "password")
            code.fill(fixture["code"])
            with page.expect_response(lambda response: response.url.endswith("/api/admin/staff/email-change/confirm")) as call:
                page.get_by_role("button", name="Confirm email").click()
            response = call.value
            assert response.status == 200, f"browser confirmation returned HTTP {response.status}"
            expect(page.get_by_text("Your email has changed. Sign in using the new address.")).to_be_visible()
            page_url = urlsplit(page.url)
            assert not page_url.query and not page_url.fragment
            assert page_url.path.endswith("/admin/staff/confirm-email")
            assert all(cookie.get("name") != "admin_session" for cookie in context.cookies())
        finally:
            browser.close()


if __name__ == "__main__":
    main()