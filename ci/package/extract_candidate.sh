#!/usr/bin/env bash
set -Eeuo pipefail
ref="$1";digest="$2";evidence="$3"
[[ "$ref" == ghcr.io/thingspanel/thingspanel-connector-tinkerforge-warp-ws-local ]]
[[ "$digest" =~ ^sha256:[a-f0-9]{64}$ ]]
mkdir -m 700 -p "$evidence"
docker buildx imagetools inspect "$ref@$digest" --raw > "$evidence/index.json"
# Exact content digests are independently validated by verify_candidate.py.
python3 - "$evidence/index.json" <<'PY' > "$evidence/children.tsv"
import json,sys,re
d=json.load(open(sys.argv[1])); assert d['schemaVersion']==2 and len(d['manifests'])==2
seen=set()
for m in d['manifests']:
 p=m['platform']; arch=p['architecture']; assert p['os']=='linux' and arch in ('amd64','arm64') and arch not in seen
 assert re.fullmatch(r'sha256:[a-f0-9]{64}',m['digest']);seen.add(arch)
 print(arch+'\t'+m['digest'])
assert seen=={'amd64','arm64'}
PY
cid=""
trap 'if [[ -n "$cid" ]]; then docker rm "$cid" >/dev/null || true; fi' EXIT
while IFS=$'\t' read -r arch child; do
  out="$evidence/$arch";mkdir -m 700 "$out" "$out/licenses"
  docker buildx imagetools inspect "$ref@$child" --raw > "$out/manifest.json"
  docker pull --platform "linux/$arch" "$ref@$child" >/dev/null
  docker image inspect "$ref@$child" > "$out/inspect.json"
  cid=$(docker create --platform "linux/$arch" "$ref@$child")
  [[ "$cid" =~ ^[a-f0-9]{64}$ ]]
  # extract only; never start any candidate container
  docker cp "$cid:/app" "$out/app"
  docker cp "$cid:/licenses/." "$out/licenses"
  docker export "$cid" | tar -tf - > "$out/rootfs-paths.txt"
  docker rm "$cid" >/dev/null;cid=""
done < "$evidence/children.tsv"
