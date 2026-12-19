# Staff sign-in email change

1. In **Administrators and moderators**, an administrator selects **Change email** on a different active staff account. The administrator must have signed in from their own mailbox in the last 15 minutes. Demo or legacy sessions and self-approval cannot authorize a change.
2. The staff member opens the confirmation page linked in the message sent to the proposed mailbox. They sign in with the current address and enter the code from the new mailbox. If needed, use the fresh sign-in link on the confirmation page without signing out; signing out revokes the pending approval for either participant.
3. The current address remains the sign-in address until confirmation. On success, the code is spent, the address changes and all of the staff member's existing sessions and pending sign-in links become invalid. A separate active administrator remains able to sign in. This is not a recovery workflow for someone who has lost the old mailbox.

Both browser writes are same-origin JSON POSTs. The database serializes staff writes and rechecks the live roles, addresses and revocation versions. Addresses are unique across staff accounts, including revoked accounts. The code never appears in a URL; the only persisted copy is a SHA-256 digest. An approval is valid for at most 15 minutes and at most five incorrect code attempts. Sends are limited to one per minute per target/proposed address, three per hour per target, and five per hour per approving administrator. A new request replaces the prior code.

The API waits up to eight seconds for acknowledgment from the authenticated worker before enabling the code. Provider errors, timeouts, ambiguous acknowledgments, and conflicting recipient overrides fail closed. Retry by issuing a new request after the cooldown. The worker cannot redirect the code to an override address. Transport acceptance is not proof of delivery; only the staff member's confirmation proves control of the proposed mailbox. An expired row is inert and is purged on the next accepted request.

## Release prerequisites

- Apply migration `000034`; follow the scoped `REFERENCES` grant/revoke procedure in `docs/runbooks/database-identities.md` if needed. Release the matching API, worker and web together. The legacy staff `PUT` still cannot update email.
- Reuse `MODERATOR_LOGIN_EMAIL_TRIGGER_URL` pointing to the internal worker's `/jobs/moderator-login-email`, with matching `WORKER_AUTH_TOKEN` on both services. The API and worker must use the same public `BASE_URL` (HTTPS outside loopback); include that origin in the API's `ALLOWED_CORS_ORIGINS`. No new configuration variables are needed. Do not use `DEV_EMAIL_OVERRIDE` for real staff mail.
- After an authorized cutover, verify receipt and sign-in on an approved non-critical staff account before relying on production delivery. Local tests use a fake SES client, not a real mailbox provider. A down migration drops outstanding challenges, not confirmed address changes.

## Tests

Use only a disposable PostgreSQL instance on `127.0.0.1:5548/openmentor_test` or the guarded CI database. Existing staff tests also permit the dedicated `5547/om_staff_test` fixture. Never use the editing database.

```sh
cd api
GOTOOLCHAIN=go1.26.5 go test -race ./internal/handlers -run 'TestStaff(VerifiedEmailChange|EmailChange)' -count=1 -v
```

Set `OPENMENTOR_TEST_DATABASE_URL` to the disposable fixture before running the command. Set `OPENMENTOR_STAFF_NEXT_DIR` to a scratch copy of `web` with installed `node_modules`, without `.env*` or `.next`, to run the real Next BFF integration. It starts the production Go route handlers and authenticated worker routes on loopback with separate runtime identities and a fake SES transport. Optionally set `OPENMENTOR_STAFF_TEST_PYTHON` to a Python executable with Playwright and Chromium installed to submit the actual confirmation form in Chromium.