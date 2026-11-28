#!/usr/bin/env bash

set -e

SCRIPT_DIRECTORY="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIRECTORY/.." && pwd)"

set -o allexport
source "$PROJECT_ROOT/.env"
set +o allexport

mkdir -p "${ROOTFS_PATH}"
 
ROOTFS="${ROOTFS_PATH}/scratch.ext4"
dd if=/dev/zero of="$ROOTFS" bs=1M count=100
mkfs.ext4 "$ROOTFS"

