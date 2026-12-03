#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."
# Reuse the gate's pinned osv-scanner and its Go, Python and Node lockfile audit.
CI_GATE_OFFLINE=0 SCOUT_SKIP_AUDIT=0 CGO_ENABLED=0 exec go run ./tools/gate ci --only dependency-audit
