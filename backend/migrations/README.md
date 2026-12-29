# Migrations

Database migrations for the Go backend live here. Money is integer kobo and
every business-owned row carries `business_id` for tenant isolation. Full
schema: `../../docs/SCHEMA.md`.

## Baseline

`0001_baseline.sql` is the Sprint 0 baseline (IFE-58), modeled from
`docs/SCHEMA.md` and the live Neon table inventory, including subscription,
Voxy points, Bachs payment events, and Igbo/Yoruba voice tables.

**Do not run it against the live Neon database yet.** The connected database
name looks like a Prisma shadow database even though it contains live-looking
data. Confirm whether it is truly production, take a backup/branch first, and
only then decide whether the Go backend adopts those tables in place or
migrates data into this snake_case baseline.

Apply to a fresh/local database with:

```bash
psql "$DATABASE_URL" -f backend/migrations/0001_baseline.sql
```

The baseline uses `CREATE TABLE IF NOT EXISTS` and never drops data, but
`IF NOT EXISTS` also means it will not reshape a table that already exists
with different columns — that reconciliation is a separate, reviewed step.

## Sprint 1

`0002_sprint1_business_setup.sql` adds auth token revocation
(`users.token_version`), email verification, an OTP lookup index, and
inventory reservation integrity. Apply after `0001_baseline.sql`, under the
same confirm-and-backup rule for the live Neon database. It was not run
against live Neon as part of Sprint 1.
