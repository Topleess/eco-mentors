# Reassignment proposal for local vacancy fixtures

This is a **local review proposal**, not a production migration. The preview is read-only. The separate disposable rehearsal changes rows inside a transaction and always rolls back. Neither command changes the editing database or any deployed database.

## Proposed assignments

The source taxonomy is the 12 exact client spreadsheet headers represented by `sheet_name` in `api/migrations/000033_vacancy_industry_choices.up.sql`. Resolve a destination to exactly one active choice with that `sheet_name` and a matching normalized display label. Do not copy IDs from a different database, use display-name similarity, or fall back to an administrator-added direction.

| Synthetic fixture from `infra/local/vacancies-seed.sql` | Checked local state | Proposed sheet direction | Evidence |
| --- | --- | --- | --- |
| `demo-vacancy-01` | `consulting`, published, version 14 | `Услуги для бизнеса` | Environmental consultant reviewing environmental documentation for industrial sites; the existing ecological consulting category and the work described both support a business service. The local fixture has edits, but its title, company, description, and responsibilities still match the seed. |
| `demo-vacancy-05` | `energy`, published, version 1 | `Энергетика, ЖКХ` | Energy-efficiency internship performing building energy assessments; the existing category explicitly says energy. |
| `demo-vacancy-10` | `energy`, draft, version 1 | `Энергетика, ЖКХ` | Renewable energy analyst assessing energy generation in renewable-energy projects; the existing category explicitly says energy. Leave it a draft. |

### Leave other rows unchanged

Local `openmentor_local` on port `5544` was read in a read-only session at schema version 33, clean. It had 17 vacancies: 13 marked synthetic (9 published, 2 archived, 2 drafts) and 4 Telegram-sourced drafts outside that marker, with no assigned industry. All 17 lacked a selectable industry assignment, and each of the 12 spreadsheet directions had one active, matching choice. The three proposed changes cover two published items and one draft; 14 rows remain as they are. Once the two published changes are actually approved and applied, nine listed published/archived rows still will not appear under an approved industry filter; they remain discoverable without that filter. Public filtering matches the vacancy's `industryId`, not its name or text.

| Seed IDs left unchanged | Reason |
| --- | --- |
| `demo-vacancy-02`, `demo-vacancy-11` | Climate research and environmental report editing do not by themselves establish corporate ESG scope. A fixture URL slug is not evidence of the employer's industry or the scope of its work. |
| `demo-vacancy-03`, `demo-vacancy-08` | Waste handling and separate collection do not by themselves establish a municipal utility or logistics role. |
| `demo-vacancy-04`, `demo-vacancy-09` | Biodiversity and field conservation duties do not identify a government, education, or other spreadsheet sector. |
| `demo-vacancy-06` | The legacy consulting label is a clue, but managing environmental studies does not identify an external business-service client. |
| `demo-vacancy-07`, `demo-vacancy-12` | Water sampling and environmental laboratory work do not establish a utility, chemical manufacturer, or medical employer. |

The other synthetic row is outside the source seed and has no established destination. The four Telegram drafts are not on the fixture allowlist. Sustainability keywords alone are not evidence that each is a test record or belongs in an ESG industry; review their source and employer separately in the authorized editor. No imported text, private contacts, non-fixture identifiers, or URLs are part of this proposal.

## Commands

From the repository root, read only from the named editing container:

```sh
test "$(docker port openmentor-local-edit-postgres-1 5432/tcp)" = '127.0.0.1:5544' &&
  docker exec -i -e 'PGOPTIONS=-c default_transaction_read_only=on' \
  openmentor-local-edit-postgres-1 sh -c \
  'exec psql -X -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" -P pager=off -f -' \
  < infra/local/vacancy-industry-reassignment.sql
```

Expected for the reviewed local snapshot: the three rows above report `eligible`. `review_required` means the row is missing or its identity, origin, industry, or expected version changed. `target_unavailable` means no unique, active, label-matching sheet choice. `already_assigned` is a no-op. Do not broaden eligibility to make a mismatch pass.

Run the reproducible rehearsal with Docker and Python 3:

```sh
python3 infra/local/test_vacancy_industry_reassignment.py
```

The harness creates and removes its own PostgreSQL container with no networking or published ports, applies the actual migration files through 33, and uses source fixtures plus explicitly synthetic test-only records. It checks exact assignment and JSON/FK consistency, version and timestamp changes, preservation of other fields and related data after rollback, stale/missing/linked rows, bad targets, reruns, and rejection on the wrong database, role, or connection type. This is SQL verification, not a browser or production run.

## Before any separately authorized persistent update

1. Confirm the exact environment and clean schema, pause vacancy and dictionary writers, and verify a private backup is restorable. Never infer that production data is synthetic because the local data is.
2. Run the read-only preview. In the target environment, approve each exact test fixture and old assignment independently. Record the old and destination IDs, expected version, status, evidence decision, and target label in a restricted audit artifact; do not log payloads or linked contacts. Abort on any unexplained drift or missing target. Leave unresolved rows out of the batch rather than inventing a catch-all category.
3. For three rows, prefer the authorized admin editor after reviewing the current record and its allowed choice; its versioned save also preserves the slug. If an atomic batch is required, obtain separate approval and prepare a target-specific operator command: lock and recheck destination choices and the exact rows, compare-and-set each expected version and old assignment, update `vacancies.industry_id` and `payload.industryId` together, and increment version and update timestamp. Require the affected count and exact readback to match the newly approved manifest before committing. The rehearsal file intentionally contains no commit path.
4. Read the saved records back and verify the published cards under the new filter, the draft remains private, and no unrelated rows or dictionary entries changed. If reversal is authorized, restore only recorded old assignments where the exact post-update version and destination still match, bumping the version again; do not undo a newer editor change or reverse by category.

No migration `000035` is needed. This proposal leaves the schema and the migration 34 staff work alone.
