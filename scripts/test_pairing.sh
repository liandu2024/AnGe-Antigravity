#!/usr/bin/env bash
set -euo pipefail

# Keep the old test entry point. Exercise the replacement account flows and
# retired client endpoints with the Go suite's temporary stores and test servers.
cd "$(dirname "$0")/.."
echo 'Device pairing was retired in v2. Running account and migration tests.'
exec go test -count=1 -run '^Test(AccountRecovery|AccountAuth|V2AuthMode|UsersStore|SessionStore|OIDC)' ./internal/auth ./cmd/gateway
