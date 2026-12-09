# CAP-77 public descriptive capability projection

Private GET /internal/help/v1/capabilities?actor_type=teacher&locale=ru&expected_release=1
uses the existing exact service credentials (no user bearer or role assertion).
The response schema help.capabilities.v1 binds one published release, actor,
requested locale, at most 20 sorted topic items, revision references, localized
title/description and actor-code bindings. A stale release returns 409. A
truncated response is not a full list. Only active public topics in the
actor.capabilities.* namespace, active category ancestry and a public article
without conditions qualify. No article contents or authorization facts are
returned by this projection. Ordinary Help article ACLs are unchanged.
The actor runtime must intersect all claims with its own configured registry.
No new migration; use existing draft/publish/CAS/audit and rollback.

A technical actor/code binding must be unique across active capability topics.
Draft validation, publication and rollback reject conflicting mappings atomically.
Multiple distinct bindings within one topic remain supported. Historical reads
are unchanged; Teacher defensively deduplicates any older projections.

## Saved draft preview

Authenticated admin POST /admin/v1/catalog/capability-preview requires
help.catalog.preview, expected_draft_version and locale only. Help reads the
same capability projection from saved draft revisions in one repeatable-read
transaction; validates the draft and registry bindings, rejects stale/truncated
input, and calls the exact private Teacher POST /internal/capabilities/v1/preview
using its existing dedicated registry credential. Preview returns simulated
body, draft version, locale and actual registry/policy pins. It does not publish,
modify learner state, or forward any role or subject to Teacher. No public or
MCP exposure of unpublished content. A subsequent publication with unchanged
registry and draft metadata renders the same body in chat.

## CLI (same owner authorization)

`HELP_API_ORIGIN` points to the Help owner HTTP origin; supply the actual
session credential through `HELP_ACCESS_TOKEN` (never argv). Use:

```sh
go run ./cmd/ms-go-help-cli capability registry
go run ./cmd/ms-go-help-cli capability preview --expected-draft-version 42 --locale ky
```

Both operations require the same backend `help.catalog.preview` permission as
the Admin UI. Preview uses the saved draft CAS pin and the real Teacher
renderer; it is not publication or a simulated permission grant. No role or
actor override is admitted for capability preview. Existing generic topic
create/update/archive commands retain the owner-side capability, translation,
alias and topic permission checks. Source tests are NOT_RUN until local review.
