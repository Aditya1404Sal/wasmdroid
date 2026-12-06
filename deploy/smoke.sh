#!/bin/bash
# Checks a deployed site from outside, with no cookie: the page and a set JSON are served with the isolation
# headers; the image and a snapshot answer 403 with the Worker's marker; /session refuses a made-up token.
#   smoke.sh <base URL> <image path, e.g. /files/distros/android-<id>.erofs>
set -uo pipefail
B=${1:?base URL}; IMG=${2:?image path}; fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1 ($2)"; else echo "FAIL $1: got $2, want $3"; fail=1; fi; }
h=$(curl -sS -o /dev/null -D - "$B/" | tr -d '\r')
check "page 200" "$(echo "$h" | awk 'NR==1{print $2}')" 200
check "page COEP" "$(echo "$h" | awk -F': ' 'tolower($1)=="cross-origin-embedder-policy"{print $2}')" require-corp
check "set.json 200" "$(curl -sS -o /dev/null -w '%{http_code}' "$B/lineage/1080/set.json")" 200
r=$(curl -sS -o /dev/null -D - -H 'range: bytes=0-9' "$B$IMG" | tr -d '\r')
check "image without cookie 403" "$(echo "$r" | awk 'NR==1{print $2}')" 403
check "image marker" "$(echo "$r" | awk -F': ' 'tolower($1)=="x-wasmdroid"{print $2}')" 1
check "snapshot without cookie 403" "$(curl -sS -o /dev/null -w '%{http_code}' "$B/lineage/1080/dark/home.kwsnap.gz")" 403
check "/session made-up token 403" "$(curl -sS -o /dev/null -w '%{http_code}' -X POST -H 'content-type: application/json' --data '{"token":"made-up"}' "$B/session")" 403
exit $fail
