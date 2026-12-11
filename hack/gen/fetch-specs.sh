#!/usr/bin/env bash
# Copyright 2026 High Five Labs
# SPDX-License-Identifier: Apache-2.0
# Download the vendor's OpenAPI specs, each checked against the sha256
# vendor.yaml pins (krm-rest-runtime gen/specpin.py).
#
# Scaleway's CDN sometimes answers Python's HTTP client with 403, so curl
# fetches the files first, with retries; specpin.py then keeps each file that
# has its pinned checksum and refuses any that doesn't.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
python3 - "$here/vendor.yaml" <<'PY' | while read -r file url; do
import sys, yaml
for spec in yaml.safe_load(open(sys.argv[1]))["specs"]:
    print(spec["file"], spec["url"])
PY
  [[ -f $here/$file ]] && continue
  mkdir -p "$(dirname "$here/$file")"
  curl -fsSL --retry 5 --retry-delay 5 --retry-all-errors -o "$here/$file.part" "$url"
  mv "$here/$file.part" "$here/$file"
done
python3 "${RUNTIME:-$here/../../../krm-rest-runtime}/gen/specpin.py" "$here/vendor.yaml"
