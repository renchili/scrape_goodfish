#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"

ZIP_PATH="chromium/chrome-win64.zip"

if [[ -f "$ZIP_PATH" ]]; then
  echo "found $ZIP_PATH"
else
  mkdir -p "$(dirname "$ZIP_PATH")"

  if [[ -n "${CHROME_ZIP_URL:-}" ]]; then
    url="$CHROME_ZIP_URL"
  else
    url="$(python3 - <<'PY'
import json
import urllib.request
j = json.load(urllib.request.urlopen('https://googlechromelabs.github.io/chrome-for-testing/known-good-versions-with-downloads.json'))
v = j['versions'][-1]
for d in v['downloads']['chrome']:
    if d['platform'] == 'win64':
        print(d['url'])
        break
PY
)"
  fi

  if [[ -z "$url" ]]; then
    echo "failed to resolve Chrome for Testing win64 download url" >&2
    exit 1
  fi

  echo "downloading: $url"
  tmp="$ZIP_PATH.tmp"
  curl -L --fail --retry 3 --retry-delay 1 -o "$tmp" "$url"
  mv -f "$tmp" "$ZIP_PATH"
  echo "saved: $ZIP_PATH"
fi

GOOS=windows GOARCH=amd64 go build -tags embed_chromium -o scrape.exe .