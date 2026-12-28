#!/usr/bin/env bash
set -Eeuo pipefail
cd "$1"
go mod download
m=$(go env GOMODCACHE)
cmp "$m/github.com/eclipse/paho.mqtt.golang@v1.5.0/LICENSE" licenses/github.com_eclipse_paho.mqtt.golang-LICENSE
cmp "$m/github.com/eclipse/paho.mqtt.golang@v1.5.0/NOTICE.md" licenses/github.com_eclipse_paho.mqtt.golang-NOTICE.upstream.md
cmp "$m/github.com/gorilla/websocket@v1.5.3/LICENSE" licenses/github.com_gorilla_websocket-LICENSE
for mod in net@v0.27.0 sync@v0.7.0; do
  name=${mod%%@*}
  cmp "$m/golang.org/x/$mod/LICENSE" "licenses/golang.org_x_${name}-LICENSE"
  cmp "$m/golang.org/x/$mod/PATENTS" "licenses/golang.org_x_${name}-PATENTS"
done
# Exact affirmative SDK grant merged after historical module tag; retain old archive/hash.
for n in LICENSE LICENSE_SCOPE.md; do
  gh api "repos/ThingsPanel/device-connector-sdk-go/contents/$n?ref=01080bb994fe7c1f882da1a1d90f127b42854413" --jq .content | base64 -d | cmp - "licenses/thingspanel-sdk/$n"
done
# Historical go-stdlib-* copies are retained, not equated to Go1.22.12.
test "$(go env GOVERSION)" = go1.22.12
for n in LICENSE PATENTS; do
  gh api "repos/golang/go/contents/$n?ref=5817e650946aaa0ac28956de96b3f9aa1de4b299" --jq .content | base64 -d | cmp - "licenses/go1.22.12-${n}.txt"
  cmp "$(go env GOROOT)/$n" "licenses/go1.22.12-${n}.txt"
done
echo 'PASS exact pinned dependency and SDK/toolchain notices'
