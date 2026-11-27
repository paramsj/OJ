#!/usr/bin/env bash

set -euo pipefail
set -x
exec 2>&1

SCRIPT_DIRECTORY="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIRECTORY/.." && pwd)"

cd "${PROJECT_ROOT}"

mkdir -p "${PROJECT_ROOT}/build"
CGO_ENABLED=0 go build -o "${PROJECT_ROOT}/build/agent" ./cmd/agent 