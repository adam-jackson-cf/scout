#!/usr/bin/env bash
set -euo pipefail

GO_TEST_COVERAGE_VERSION="$(cat versions)"
echo "installing go-test-coverage ${GO_TEST_COVERAGE_VERSION} in ${APP_MODE:-normal} mode"
echo 'literal $APP_TEST_MODE is not a read'
