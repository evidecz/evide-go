# Contributing

Thank you for helping with the Evide SDK for Go.

## This repository is a mirror

The SDK is developed in Evide's own repository (`backend/sdk`), next to
the API whose types it shares with the server, and every change is
mirrored here automatically. That is why:

- **Issues are welcome here**: bugs, missing features, unclear docs.
  Use the templates; never paste an API key or a webhook secret.
- **Pull requests are welcome too, but are not merged here.** We apply
  the change upstream (with credit in the commit) and it comes back with
  the next mirror push; then the pull request is closed.
- **Security vulnerabilities** go to podpora@evide.cz, not to an issue:
  see [SECURITY.md](SECURITY.md).

## Working on it

```sh
go vet ./...
go test -race ./...
./scripts/coverage.sh          # fails under the coverage floor (90 %)
go build ./examples/...
```

- The types (`documents.go`, `eet.go`, `events.go`, …) are the API's v1
  contract: the server decodes and encodes the same structs. A change to
  them is a change of the API and belongs upstream with its server side.
- The client (`client.go`, `pages.go`, `client_webhooks.go`) and
  `webhook/` are the hand-written runtime. Add a test with every change.
- No dependencies beyond the standard library.

## Releases

A release is a version bump upstream: `Version` in `client.go` and a
`## x.y.z` entry in `CHANGELOG.md` (a test keeps the two equal). When it
reaches upstream's main, the mirror gets the tag `v<version>`, and the
release workflow here checks the tag against the CHANGELOG and publishes
the GitHub release; pkg.go.dev picks the tag up.
