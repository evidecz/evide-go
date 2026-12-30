# Examples

Runnable programs for the Evide Go SDK. Each reads `EVIDE_API_KEY` (and
`EVIDE_BASE_URL`, default `https://api.evide.cz`). Use a sandbox key
(`ak_test_…`, a test organization): EET goes to the Financial
Administration's playground and nothing leaves the organization.

| Program | What it shows |
|---|---|
| [`eet-pos`](eet-pos) | A till's EET outbox: record a sale with a stable key, the SDK's own retries off (`WithRetries(0)`), what to retry and what to stop on, the by-key lookup after a lost answer, a storno |
| [`invoicing`](invoicing) | Issue an invoice with an idempotency key, report its payment by `ExternalRef`, save the PDF, iterate over documents |
| [`webhooks`](webhooks) | A `net/http` handler that verifies the signature on the raw body and handles events once |

```sh
export EVIDE_API_KEY=ak_test_…
go run ./examples/eet-pos
```
