#!/bin/sh
# Fails when the statement coverage of the SDK's packages (the examples
# excluded: they are programs that need a key) drops under the floor.
# Run from the module's root: ./scripts/coverage.sh [floor-percent]
set -eu
floor="${1:-90}"
profile="$(mktemp)"
trap 'rm -f "$profile"' EXIT
go test -race -covermode=atomic -coverprofile="$profile" . ./webhook >/dev/null
total="$(go tool cover -func="$profile" | awk '/^total:/ { sub("%", "", $3); print $3 }')"
echo "coverage: ${total}% of statements (floor ${floor}%)"
awk -v t="$total" -v f="$floor" 'BEGIN { exit !(t + 0 >= f + 0) }' || {
	echo "coverage ${total}% is under the floor ${floor}%" >&2
	exit 1
}
