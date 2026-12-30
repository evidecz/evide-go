# Changelog

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/); the versions
[semantic versioning](https://semver.org). While the SDK is 0.x, a minor version may rename
an identifier; the entry says so.

## 0.11.0

The first public release of the official Go SDK for the Evide API, as
`github.com/evidecz/evide-go`.

- Every operation of the Evide API (`/api/v1`): documents (invoices, payment requests, credit
  notes, PDF, ISDOC and UBL), customers, payments, refunds, remittances, returned payments,
  received documents, EET 2.0 sales, the organization, webhook endpoints, the events feed and
  the audit trail.
- One package, `evide`: the API's types (the server uses the same ones) and the `Client`. The
  subpackage `webhook` verifies Standard Webhooks signatures, secret rotation included.
- Retries of 429, 502, 503, 504, a duplicate still in progress and network errors, honouring
  `Retry-After`; writes are retried only when safe (a business key, or an `Idempotency-Key`
  made up per call or given with `IdempotencyKey`).
- Errors as `*evide.Problem` (RFC 9457) with `HasCode`, `IsNotFound`, `IsConflict`,
  `IsRetryable` and `RequestID`; iterators over every list; `NewClientFromEnv`
  (`EVIDE_API_KEY`, `EVIDE_BASE_URL`); `WithTimeout`; the key never printed.
- Standard library only; runnable examples and testable examples on pkg.go.dev.

### Migrating from the private module

Before this release the SDK was the private module `github.com/jetlio/office/backend/sdk`
(its tags up to `backend/sdk/v0.10.0` keep working). The calls, types and fields are the
same; only the import path and the package qualifier change:

| Before | Now |
|---|---|
| `github.com/jetlio/office/backend/sdk/officeapi` | `evide "github.com/evidecz/evide-go"` |
| `github.com/jetlio/office/backend/sdk/client` | `evide "github.com/evidecz/evide-go"` |
| `github.com/jetlio/office/backend/sdk/webhook` | `github.com/evidecz/evide-go/webhook` |
| `officeapi.X` (every type and constant) | `evide.X` |
| `client.New(base, key, …)` | `evide.NewClient(base, key, …)` |
| `client.X` (`HasCode`, `IsNotFound`, `IdempotencyKey`, `WithRetries`, …) | `evide.X` |

Error messages now start with `evide:` (were `office:` / `office client:`), and the client
prints as `evide.Client(…)`. The `X-Office-SDK` request header keeps its name.
