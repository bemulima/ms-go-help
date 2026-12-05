# ms-go-help

Owner of the published Codechuman Help Catalog. See [HELP-74](https://github.com/bemulima/learning-platform-business/issues/74).

Initial source slice: 22-table PostgreSQL catalog, immutable revisions and typed manifests, public article projection, explicit locale fallback, unit and disposable PostgreSQL integration tests. No runtime activation or test execution is implied. Other access paths must remain fail-closed until their verified owner authorization is wired.

Migrations are owner-managed; test database names must start with lw_help_test_. Never point integration tests at the canonical lw_help database.
