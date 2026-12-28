#!/usr/bin/env bash
set -Eeuo pipefail
umask 077
# Do not run on a workstation. This job uses a disposable GitHub-hosted runner.
[[ "${GITHUB_ACTIONS:-}" == true && "${RUNNER_OS:-}" == Linux && "${RUNNER_ARCH:-}" == X64 ]]
[[ "$(id -u)" == 0 ]]
[[ "$TP819_PROJECT" =~ ^tp819-ci-[0-9]+-[0-9]+$ ]]
[[ "$TP819_LAB_DIR" == "$RUNNER_TEMP/$TP819_PROJECT/stack" && "$TP819_EVIDENCE" == "$RUNNER_TEMP/$TP819_PROJECT/evidence" ]]
REPO=$(pwd -P)
CI="$REPO/ci/v1410"
BASE=$(dirname "$TP819_LAB_DIR")
mkdir -m 700 -p "$TP819_LAB_DIR" "$TP819_EVIDENCE" "$BASE/private"
# Only fixed stage statements and validated identifiers reach the uploaded artifact.
E="$TP819_EVIDENCE/acceptance.txt"
: > "$E"
STAGE=initialization
note(){ printf '%s\n' "$*" | tee -a "$E"; }
step(){ STAGE="$1"; shift; note "START $STAGE"; "$@" > "$BASE/private/$STAGE.log" 2>&1; note "PASS $STAGE"; }
finish(){
  rc=$?; set +e
  if ((rc)); then note "FAIL $STAGE exit=$rc (private logs withheld; no later acceptance gates claimed)"; fi
  if [[ -f "$TP819_LAB_DIR/docker-compose.yml" && -f "$TP819_LAB_DIR/.env" ]]; then
    if [[ "$STAGE" == start-official-stack ]]; then
      (cd "$TP819_LAB_DIR" && python3 - <<'PYDIAG'
import subprocess,re
# Classify only fixed error categories. Do not echo log lines or payloads.
for service in ('broker-owner','notification-core','notification-smtp','notification-gateway','encore-api','backend','mosquitto','thingsvis-studio'):
 p=subprocess.run(['docker','compose','logs','--no-color','--tail','100',service],stdout=subprocess.PIPE,stderr=subprocess.DEVNULL,text=True,timeout=12)
 for category,pattern in [('file-permission-denied',r'permission denied|operation not permitted'),('file-missing',r'no such file or directory'),('db-auth-failure',r'password authentication failed'),('connection-refused',r'connection refused'),('tls-error',r'x509:|tls:')]:
  if re.search(pattern,p.stdout,re.I): print(f'DIAG {service} {category}')
PYDIAG
      ) 2>/dev/null >> "$E" || true
    fi
    (cd "$TP819_LAB_DIR" && docker compose ps --format '{{.Service}} {{.State}} {{.Health}}') 2>/dev/null >> "$E"
  fi
  # Runner is ephemeral; stopping only this uniquely named disposable stack.
  docker rm -f "$TP819_PROJECT-simulator" > /dev/null 2>&1 || true
  docker rm -f "tp-agent-$TP819_PROJECT" > /dev/null 2>&1 || true
  if [[ -f "$TP819_LAB_DIR/docker-compose.yml" && -f "$TP819_LAB_DIR/.env" ]]; then
    (cd "$TP819_LAB_DIR" && docker compose down --volumes --remove-orphans) > /dev/null 2>&1 || true
  fi
  rm -rf -- "$BASE/private" "$TP819_LAB_DIR"
  exit "$rc"
}
trap finish EXIT
note "P059 immutable packaged candidate stock acceptance: Linux x86_64 GitHub-hosted Docker Engine, no registry/market publication, synthetic fixtures only"
note "harness $(git rev-parse HEAD)"
note "exact packaged source 18c2d192e26cdb070e47ba1cd362d2953326ecac; candidate CI52351640059 receipt ca702504207fbf70ccd2e3409d758657647bc2710087adbe47722e2bb0273feb"
note "installer v1.4.10 commit a2c8b50b8caea78b704056494ee2a0445151c03b (frontend 1.4.10; backend/encore/broker 1.4.9)"
# codeload gzip bytes can differ across regions; verify the actual immutable Git
# object and release tag, then archive just the verified tree.
step harness-unit-contract python3 -m unittest discover -s "$CI" -p 'test_*contract.py'
step harness-package-identity-unit python3 -m unittest discover -s "$CI" -p 'test_package_stock_identity.py'
STAGE=release-source
git init -q "$BASE/private/installer-source"
git -C "$BASE/private/installer-source" remote add origin https://github.com/ThingsPanel/thingspanel-installer.git
step fetch-official-release git -C "$BASE/private/installer-source" fetch --depth=1 origin refs/tags/v1.4.10
STAGE=release-commit
actual=$(git -C "$BASE/private/installer-source" rev-parse 'FETCH_HEAD^{commit}')
[[ "$actual" == 'a2c8b50b8caea78b704056494ee2a0445151c03b' ]]
git -C "$BASE/private/installer-source" archive --format=tar "$actual" | tar -xf - -C "$TP819_LAB_DIR"
note "PASS pinned release tag/commit $actual"
cd "$TP819_LAB_DIR"
step prepare-isolated-stack python3 "$CI/prepare_stack.py" "$PWD"
step native-prepare python3 config/native/prepare.py
# Rendered Compose includes credentials, never write it into evidence.
STAGE=compose-isolation
python3 - <<'PY' > "$BASE/private/compose-isolation.log" 2>&1
import json,subprocess
x=json.loads(subprocess.check_output(['docker','compose','config','--format','json']))
assert not x['services']['postgres'].get('ports') and not x['services']['redis'].get('ports')
for service in x['services'].values():
 for p in service.get('ports',[]): assert p.get('host_ip')=='127.0.0.1'
assert x['networks']['thingspanel_network']['ipam']['config'][0]['subnet']=='172.31.219.0/24'
PY
note 'PASS Compose isolation (loopback only; private DB/Redis/network)'
STAGE=native-private-file-ownership
python3 - <<'PYOWN' > "$BASE/private/native-private-file-ownership.log" 2>&1
import pathlib, stat
root=pathlib.Path('config/native')
b=root/'broker'
s=b.stat()
assert s.st_uid==0 and s.st_gid==1883 and stat.S_IMODE(s.st_mode)==0o750
for name in ('owner.pem','plugin-token','services.json','owner-tokens.json'):
 s=(b/name).stat()
 assert (s.st_uid,s.st_gid,stat.S_IMODE(s.st_mode))==(1883,1883,0o440), name
for p in [*root.glob('notification-*.pem'),root/'internal.key']:
 s=p.stat()
 assert s.st_uid==0 and stat.S_IMODE(s.st_mode)==0o600,p.name
PYOWN
note 'PASS native Linux private file ownership (broker 1883:1883; root-only notification identities)'
step pull-official-images docker compose pull
step native-bootstrap python3 config/native/prepare.py --bootstrap
step start-official-stack docker compose up -d --pull never --wait --wait-timeout 360
step verify-official-platform python3 config/native/prepare.py --verify
STAGE=platform-version
python3 - <<'PY' > "$BASE/private/platform-version.log" 2>&1
import json,urllib.request
p='http://127.0.0.1:58140'
op=urllib.request.build_opener(urllib.request.ProxyHandler({}))
with op.open(p+'/api/v1/sys_version',timeout=15) as r: v=json.load(r)
assert v.get('data',v).get('version')=='v1.4.9'
with op.open(p+'/automation-core/v1/health',timeout=15) as r: h=json.load(r)
assert h['status']=='ok' and h['database']=='ok'
PY
note 'PASS actual platform Web/native APIs, scheduler, notification authentication, backend API v1.4.9'
# Validate the exact official AMD64 Agent binary against the signed release catalog, not a patched candidate.
mkdir -m 700 "$BASE/private/trust" "$BASE/private/catalog"
STAGE=official-agent-verification
python3 - <<'PY' > "$BASE/private/trust-material.log" 2>&1
import pathlib,sys
sys.path.insert(0,str(pathlib.Path('config/native').resolve()))
import update
p=pathlib.Path('../private/trust/official.pem').resolve(); p.write_bytes(update.PLUGIN_TRUST_PEM)
PY
OFFICIAL_CATALOG="$PWD/plugins/connectors/catalog-linux-amd64.json"
step official-signed-catalog python3 tools/plugin_catalog.py verify --trust-root "$BASE/private/trust/official.pem" --catalog "$OFFICIAL_CATALOG"
STAGE=official-catalog-pin
python3 - "$OFFICIAL_CATALOG" <<'PY' > "$BASE/private/catalog-pin.log" 2>&1
import json,sys
c=json.load(open(sys.argv[1])); assert c['release_tag']=='plugin-connectors-v1.0.2' and c['target_platform']=='linux/amd64'
assert c['agent_sha256']=='baf9c6f92c012e97fe4797d029ffd16b3484ccbbcb097ff580699ccd08473656'
PY
step official-agent-download curl --proto '=https' --tlsv1.2 -fLsS --retry 3 --max-time 180 'https://github.com/ThingsPanel/thingspanel-installer/releases/download/plugin-connectors-v1.0.2/tp-agent-linux-amd64' -o "$BASE/private/tp-agent-linux-amd64"
STAGE=official-agent-checksum
printf '%s  %s\n' 'baf9c6f92c012e97fe4797d029ffd16b3484ccbbcb097ff580699ccd08473656' "$BASE/private/tp-agent-linux-amd64" | sha256sum -c --status
chmod 700 "$BASE/private/tp-agent-linux-amd64"
note 'PASS official unmodified linux/amd64 Agent SHA256 baf9c6f92c012e97fe4797d029ffd16b3484ccbbcb097ff580699ccd08473656 (release plugin-connectors-v1.0.2; architecture-specific binary, no embedded VCS revision)'
# Pull only exact verified prebuilt candidate. No source build, login, push, stable tags or market calls.
step pull-exact-packaged-candidate python3 "$CI/package_stock_identity.py" pull "$TP819_PROJECT-p059:local"
note "PASS exact immutable candidate index sha256:d485f4f3e3083241f0a9d2382ee112cc34be171270e9fd07e1f38ad76bf11de3 AMD64 child sha256:935c81c133cabceccbce3387bb9f985a71ac63ad9db6ad0af72e0b3fbb66d792 config sha256:28775139bee6ecef4b6d24f3857408384331b68ab83f90f0e7cff39351d6cea8"
# Synthetic TLS trust layer only: certificate generated per disposable runner;
# no production certificate/trust bypass and private fixture key never enters build context.
STAGE=synthetic-tls
mkdir -m 700 "$BASE/private/fixture-tls" "$BASE/private/fixture-ca-image"
step fixture-root-ca openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj '/CN=TP819 disposable synthetic fixture CA' -addext 'basicConstraints=critical,CA:TRUE' -addext 'keyUsage=critical,keyCertSign,cRLSign' -keyout "$BASE/private/fixture-tls/ca-key.pem" -out "$BASE/private/fixture-ca-image/fixture-ca.crt"
step fixture-leaf-request openssl req -new -newkey rsa:2048 -nodes -subj '/CN=172.31.219.240' -keyout "$BASE/private/fixture-tls/key.pem" -out "$BASE/private/fixture-tls/leaf.csr"
printf '%s\n' 'basicConstraints=critical,CA:FALSE' 'keyUsage=critical,digitalSignature,keyEncipherment' 'extendedKeyUsage=serverAuth' 'subjectAltName=IP:172.31.219.240' > "$BASE/private/fixture-tls/leaf-ext.cnf"
step fixture-certificate openssl x509 -req -in "$BASE/private/fixture-tls/leaf.csr" -CA "$BASE/private/fixture-ca-image/fixture-ca.crt" -CAkey "$BASE/private/fixture-tls/ca-key.pem" -set_serial 1 -days 1 -extfile "$BASE/private/fixture-tls/leaf-ext.cnf" -out "$BASE/private/fixture-tls/cert.pem"
step fixture-cert-verify openssl verify -CAfile "$BASE/private/fixture-ca-image/fixture-ca.crt" -verify_ip 172.31.219.240 "$BASE/private/fixture-tls/cert.pem"
# umask 077 is intentional for private files. The independent public CA and
# leaf certificate must be explicitly readable by the nonroot plugin/fixture.
chmod 0644 "$BASE/private/fixture-ca-image/fixture-ca.crt" "$BASE/private/fixture-tls/cert.pem"
chown 0:65534 "$BASE/private/fixture-tls/key.pem"
chmod 0640 "$BASE/private/fixture-tls/key.pem"
cat > "$BASE/private/fixture-ca-image/Dockerfile" <<EOF
FROM $TP819_PROJECT-p059:local
USER root
COPY --chmod=0644 fixture-ca.crt /usr/local/share/ca-certificates/tp819-fixture.crt
RUN update-ca-certificates
USER 65534:65534
RUN test -r /usr/local/share/ca-certificates/tp819-fixture.crt && test -r /etc/ssl/certs/ca-certificates.crt
EOF
step synthetic-trust-image docker build --platform linux/amd64 -t "$TP819_PROJECT-p059:fixture-ca" "$BASE/private/fixture-ca-image"
step exact-ca-derivative-identity python3 "$CI/package_stock_identity.py" overlay "$TP819_PROJECT-p059:local" "$TP819_PROJECT-p059:fixture-ca" "$BASE/private/fixture-ca-image/fixture-ca.crt"
note "PASS CA-only derivative and original immutable app identical SHA256 d50e79b739617939e55caa2f69aa27482907dacb56b0375cea4b08c9c203ee12; all 19 license files exact; original fixture CA absent"
STAGE=image-policy
IMAGE=$(docker image inspect "$TP819_PROJECT-p059:fixture-ca" --format '{{.Id}}')
[[ "$IMAGE" =~ ^sha256:[0-9a-f]{64}$ ]]
python3 - "$IMAGE" <<'PY' > "$BASE/private/image-policy.log" 2>&1
import json,subprocess,sys
x=json.loads(subprocess.check_output(['docker','image','inspect',sys.argv[1]]))[0]; assert x['Os']=='linux' and x['Architecture']=='amd64'
c=x['Config']; assert not c.get('Labels') and not c.get('Volumes') and not c.get('OnBuild')
PY
note "PASS local image $IMAGE linux/amd64; no labels/volumes/onbuild"
# Signed operator catalog with a unique key for this disposable runner only.
step lab-signing-key openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:P-256 -out "$BASE/private/trust/lab-only-key.pem"
step lab-public-root openssl pkey -in "$BASE/private/trust/lab-only-key.pem" -pubout -out "$BASE/private/trust/lab-only-root.pem"
python3 - "$CI/catalog-entry.json" "$BASE/private/catalog-entry.json" "$IMAGE" <<'PY'
import json,sys
p=json.load(open(sys.argv[1])); p['image_id']=sys.argv[3]; json.dump(p,open(sys.argv[2],'w'))
PY
step lab-sign-catalog python3 tools/plugin_catalog.py publish --key "$BASE/private/trust/lab-only-key.pem" --out "$BASE/private/catalog" --version "$TP819_PROJECT" --plugin-file "$BASE/private/catalog-entry.json"
step lab-verify-catalog python3 tools/plugin_catalog.py verify --trust-root "$BASE/private/trust/lab-only-root.pem" --catalog "$BASE/private/catalog/plugin-catalog.json"
# Simulator has no exposed port; P059's egress allowlist is this one /32 fixture.
step build-simulator env CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go -C "$REPO" build -trimpath -o "$BASE/private/simulator" ./ci/v1410
# Container runs nonroot, so make only binary and synthetic fixture directory readable. Mount the binary itself, not private root.
chmod 755 "$BASE/private/simulator"
step start-simulator docker run -d --name "$TP819_PROJECT-simulator" --network "${TP819_PROJECT}_thingspanel_network" --ip 172.31.219.240 --user 65534:65534 --read-only --cap-drop ALL --security-opt no-new-privileges --mount "type=bind,source=$BASE/private/simulator,target=/app,readonly" --mount "type=bind,source=$BASE/private/fixture-tls/cert.pem,target=/fixture-cert.pem,readonly" --mount "type=bind,source=$BASE/private/fixture-tls/key.pem,target=/fixture-key.pem,readonly" --entrypoint /app alpine@sha256:bc21487101ae47172509130ee1092cc273a831968d64b617776d1f69c81e42ab
step start-official-agent python3 tools/agent_host.py up --stack-dir "$PWD" --agent-dir "$PWD/.tp-agent" --agent-bin "$BASE/private/tp-agent-linux-amd64" --catalog "$BASE/private/catalog/plugin-catalog.json" --trust-root "$BASE/private/trust/lab-only-root.pem" --agent-image 'registry.cn-hangzhou.aliyuncs.com/thingspanel/thingspanel-go@sha256:eb1409e8804845420f634a74c314ffc6debd580e52c19d4e6ce8cb8d8e7b0281' --network "${TP819_PROJECT}_thingspanel_network" --defer-scope-watcher
STAGE=actual-install
# Capture only fixed, non-secret install fields even on a failing activation.
set +e
python3 "$CI/lab_install_p059.py" > "$BASE/private/install.log" 2>&1
install_rc=$?
set -e
python3 "$CI/install_evidence.py" "$BASE/private/install.log" >> "$E"
python3 "$CI/activation_evidence.py" >> "$E"
if ((install_rc)); then exit "$install_rc"; fi
note 'PASS official API install state enabled; not merely a health probe'
step actual-running-policy python3 "$CI/verify_running_policy.py" "$IMAGE"
note 'PASS actual activated /app matches immutable app and operator CIDR/10s reconciliation, nonroot policy'
step independent-fixture-tls-probe python3 "$CI/fixture_tls_probe.py"
STAGE=actual-tenant-discovery-bind
set +e
python3 "$CI/p059_bind.py" > "$BASE/private/actual-tenant-discovery-bind.log" 2>&1
bind_rc=$?
set -e
grep -E '^BIND_GATE (tenant-init|catalog|plugin-registry|voucher-form|(WARP4|WARP4DENY|WARP2WEM)-(create-access|discovery|discovery-count|discovery-identity|create-template|telemetry-model|command-model|device-config|bind|bound-id|bound-detail))$' "$BASE/private/actual-tenant-discovery-bind.log" >> "$E" || true
if ((bind_rc)); then
  python3 "$CI/bind_error_category.py" "$BASE/private/actual-tenant-discovery-bind.log" >> "$E"
  exit "$bind_rc"
fi
note 'PASS actual-tenant-discovery-bind'
step refresh-broker-scope python3 tools/scope_sync.py once --stack-dir "$PWD"
step actual-original-monitoring python3 "$CI/readback.py" monitor
STAGE=native-control-acceptance
set +e
python3 "$CI/control_readback.py" > "$BASE/private/control-readback.log" 2>&1
control_rc=$?
set -e
grep -E '^(PASS|FAIL_GATE) CONTROL (managed SDK binding (opt-in|default deny)|first new monitor sample|second new monitor sample|default-deny monitoring sample|cross-tenant submission rejected|native scoped stop receipt and independent TLS slot readback|native idempotent replay no additional write|foreign receipt hidden|negative terminal receipt|default-deny no write (admission-rejected|device-refusal|ack-timeout-no-write-not-permission-denial)|invalid or unsupported command no write|continued original telemetry after control|continued default-deny telemetry)$|^DIAG CONTROL broker grant unobserved; authorized synthetic native receipt is decisive$|^DIAG CONTROL sdk CONTROL sdk_list=(true|false) one_binding=(true|false) device_identity=(true|false) active=(true|false) credential_present=(true|false) origin_match=(true|false) protocol_identity=(true|false) optin_expected=(true|false)$|^CONTROL_FIXTURE_OBSERVATION attempts=(0|1|other) writes=(0|1|other) blocked=(true|false) readback=(true|false)$|^CONTROL_GATE positive-submit-accepted$|^CONTROL_RECEIPT_STATE (accepted|dispatching|broker_acknowledged|device_reported_success|device_reported_failure|device_failed|expired|failed|publish_failed|fenced|timeout|other)$' "$BASE/private/control-readback.log" >> "$E" || true
if ((control_rc)); then exit "$control_rc"; fi
note 'PASS native-control-acceptance'
STAGE=actual-readback-unbind
set +e
python3 "$CI/readback.py" unbind > "$BASE/private/readback.log" 2>&1
readback_rc=$?
set -e
# Accept only the exact, fixed test-gate lines; no raw API payloads or tracebacks.
grep -E '^(PASS|FAIL_GATE) (WARP4|WARP4DENY|WARP2WEM) (bound device discovery|exact current values through tenant API|exact history data through tenant API|online through tenant API|unbound device discovery)$' "$BASE/private/readback.log" >> "$E" || true
if ((readback_rc)); then exit "$readback_rc"; fi
note 'PASS actual-readback-unbind'
step refresh-post-unbind-scope python3 tools/scope_sync.py once --stack-dir "$PWD"
step post-unbind-revoke python3 "$CI/control_after_unbind.py"
note 'PASS WARP4 native stop receipt + independent TLS slot readback, foreign tenant/start/replay/unbound checks and independent same-model default-deny no write; WARP2+WEM monitoring profiles: discovery, binding, current/history, online/unbind'
note 'PASS PACKAGED STOCK ACCEPTANCE (exact candidate app, disposable fixture CA derivative); synthetic devices only, production signed archive/upgrade/hardware/formal release NOT tested'
