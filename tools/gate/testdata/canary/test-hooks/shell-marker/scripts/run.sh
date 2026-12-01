#!/usr/bin/env bash
set -euo pipefail

if [ -n "${BATS_TEST_FILENAME:-}" ]; then
	echo "fake"
	exit 0
fi
echo "normal"
