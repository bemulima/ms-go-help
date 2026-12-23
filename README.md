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

## Make commands for catalog seeds

Run in ms-go-help with Python 3, Go and Docker. The default file is
db/seeds/prod/help-capabilities.v1.json. Override with SEED_FILE.
The starter catalog and this additive bundle are separate imports.

- `make seed-validate` checks the file offline.
- `make seed-status` prints draft and release versions.
- `make capabilities-check` compares the bundle with the Teacher registry.
  False means recognized but currently disabled.
- `make seed-import` creates missing draft records only.
- `make capabilities-preview HELP_LOCALE=ru` renders the saved draft.
- `make seed-publish` requires a complete matching bundle and validates
  the draft before publishing. Capability bundles also require a preview.
- `make seed` performs import and publication in order.
- `make seed-test` runs the CLI against an isolated loopback fixture.

The local `make seed` operator command needs Docker access to the local Help
container and the existing starter release. It runs a temporary Go binary
with the service database connection, only for the embedded CAP-77 bundle.
It records the dedicated seed audit identity d85ab07c-bc35-4fbc-a782-57118880c477.
It checks all seven draft previews before publication and renders the Russian
published projection through Teacher. It never prompts for human credentials.
No server endpoint or RBAC assignment is added. Custom targets use the CLI.

Other interactive local Docker commands prompt for administrator email and a hidden
password when HELP_ACCESS_TOKEN is unset. Login uses the local admin gateway
at 127.0.0.1:7071 once per invocation. Credentials are not saved to disk.
For automation, custom containers or HELP_API_ORIGIN, supply HELP_ACCESS_TOKEN
in the environment, never as a Make argument. The default
target is the CLI inside learning-workspace-local-help-1 (HELP_CONTAINER).
Setting HELP_API_ORIGIN instead selects the host CLI and that Help origin.
Only point it at a trusted Help service. The commands do not grant rights.
Capability edits need help.capability.manage in addition to normal editorial
permissions. A 403 must be resolved by the operator.

Imports are create-only and not atomic. After an interruption rerun the same
command. Matching drafts are reused, conflicting drafts are never overwritten.
The owner publishes a whole catalog. Unrelated unpublished revisions block
publication. Already published seeds do not create another release.
