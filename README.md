# ms-go-help

Help Catalog owner for [HELP-74](https://github.com/bemulima/learning-platform-business/issues/74). Source-only candidate; tests and migrations have not been executed.

## Commands

- go run ./cmd/ms-go-help
- go run ./cmd/ms-go-help-migrate status
- go run ./cmd/ms-go-help-migrate up
- go run ./cmd/ms-go-help-cli --help
- go run ./cmd/ms-go-help-cli search --query "password" --locale ru
- go run ./cmd/ms-go-help-cli seed validate --file db/seeds/test/help-catalog.json

Configuration: DATABASE_URL, HTTP_ADDR (default :8080), HELP_AUTH_ENABLED (default false), HELP_AUTH_ORIGIN, HELP_RBAC_ORIGIN, RBAC_HELP_ACCESS_TOKEN, HELP_TEACHER_TOKEN, HELP_MCP_TOKEN. CLI uses HELP_API_ORIGIN (loopback HTTP or HTTPS) and HELP_ACCESS_TOKEN (existing Auth access bearer). Credentials are supplied by the operator; no fixture or role flag grants access.

Public reads use /api/v1. Admin uses /admin/v1 with a live Auth session and exact RBAC Help permissions. Private /internal/help/v1 uses distinct service credentials and public-only projection; no delegated role access yet. Seed commands create draft revisions using canonical authorized HTTP operations. Test seed writes are rejected outside lw_help_test_* databases. Publish requires explicit release/draft CAS and idempotency key.

The current candidate does not include Teacher routing, MCP transport, gateway, admin UI, public UI, full editorial subresource/read endpoints, verified scoped Mentor/delegated actor context, or analytics. Do not mark the epic complete or activate this source before independent local verification.
