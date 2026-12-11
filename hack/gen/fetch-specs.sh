#!/usr/bin/env bash
# Copyright 2026 High Five Labs
# SPDX-License-Identifier: Apache-2.0
# Download the vendor's OpenAPI specs, each checked against the sha256
# vendor.yaml pins (krm-rest-runtime gen/specpin.py).
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
python3 "${RUNTIME:-$here/../../../krm-rest-runtime}/gen/specpin.py" "$here/vendor.yaml"
