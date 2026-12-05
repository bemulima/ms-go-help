# ms-go-help repository rules

HELP owns Help Catalog data, immutable publication, localization, search, editorial and its audit. It does not own actor capabilities or user authorization. The domain and usecases must not import transport or infrastructure. The server, CLI and migrations have independent cmd entrypoints. CLI calls the same owner API and cannot assert roles. Internal service credentials are public-read-only until verified delegation exists. The MCP adapter remains in ms-go-mcp.

No canonical database migration, seed, runtime activation, external grant, test execution or deployment without owner authorization. Use a disposable lw_help_test_* PostgreSQL database for integration. Source-only work must be reported NOT_RUN until the local owner verifies it.
