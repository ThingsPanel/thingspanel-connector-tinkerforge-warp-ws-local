"""Stock managed read-only binding evidence adapted from actual P045 T030 CI.
Runtime identity and raw SDK body never leave the disposable connector."""
import json, pathlib, re, subprocess, os

FIELDS=('sdk_list','one_binding','device_identity','active','credential_present','origin_match','protocol_identity','optin_expected')
EXIT_STATUS={10:'runtime-env-unavailable',11:'runtime-identity-unavailable',12:'http-read-unavailable',13:'response-size-invalid',14:'parser-rejected'}
def classify_result(returncode,stdout):
    if returncode!=0:return EXIT_STATUS.get(returncode,'exec-unavailable'),None
    try: got=stdout.decode('ascii').strip()
    except (AttributeError,UnicodeDecodeError):return 'malformed-filter-output',None
    pattern='DIAG CONTROL sdk CONTROL '+' '.join(k+r'=(?:true|false)' for k in FIELDS)
    if re.fullmatch(pattern,got) is None:return 'malformed-filter-output',None
    return 'parsed',got

def sdk_flags(info, expect):
    # The disposable official Agent ledger identifies the exact installed plugin.
    project=os.environ.get('TP819_PROJECT','')
    if not re.fullmatch(r'tp819-ci-[0-9]+-[0-9]+',project):return False
    try:
        ledger=json.loads(subprocess.check_output(['docker','exec','tp-agent-'+project,'cat','/run/agent/state/state.json.activation'],stderr=subprocess.DEVNULL,timeout=10))
        cid=ledger['instances']['tinkerforge-warp-ws-local']['container_id']
        assert re.fullmatch(r'[0-9a-f]{64}',cid)
    except Exception:
        print('DIAG CONTROL sdk-read container-unavailable',flush=True);return False
    # Exact IDs from earlier authenticated tenant bind; not credentials.
    d=info['device_id'];tenant=info['tenant_id'];number=info['platform_device_number'];cfg=info['config_id'];access=info['access_id'];remote=info['device_number']
    assert re.fullmatch(r'[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}',d)
    assert re.fullmatch(r'[0-9a-f]{8}',tenant)
    assert re.fullmatch(r'svc-[0-9a-f]{32}',number) and re.fullmatch(r'warp-[0-9a-f]{32}',remote)
    assert all(re.fullmatch(r'[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}',v) for v in (cfg,access))
    shell="""set -eu
        test "$CONNECTOR_SERVICE_IDENTIFIER" = tinkerforge-warp-ws-local && test "$THINGSPANEL_BACKEND_URL" = http://backend:9999 && test "$SERVICE_SYNC_INTERVAL" = 10s && test "$WARP_ALLOWED_CIDRS" = 172.31.219.240/32 || exit 10
        token="${TP_PLUGIN_RUNTIME_TOKEN:-}"
        if [ -z "$token" ] && [ -n "${TP_PLUGIN_RUNTIME_TOKEN_FILE:-}" ]; then token="$(cat "$TP_PLUGIN_RUNTIME_TOKEN_FILE")" || exit 11; fi
        test -n "$token" || exit 11
        set -o pipefail || exit 10
        body="$(wget -T 12 -qO- --header "Authorization: Bearer $token" --header 'Content-Type: application/json' --post-data '{"service_identifier":"tinkerforge-warp-ws-local"}' http://backend:9999/api/v1/plugin/service/access/list | head -c 1048577)" || exit 12
        test "${#body}" -gt 0 && test "${#body}" -le 1048576 || exit 13
        printf '%s\n' "$body" | awk -v label="$2" -v did="$3" -v number="$4" -v tenant="$5" -v cfg="$6" -v access="$7" -v remote="$8" -v discovery="$8" -v endpoint="$9" -v expect="${10}" "$1" || exit 14
    """
    script=pathlib.Path(__file__).with_name('control_sdk_filter.awk').read_text()
    line=None
    try:
        result=subprocess.run(['docker','exec',cid,'sh','-c',shell,'diagnostic',script,'CONTROL',d,number,tenant,cfg,access,remote,'https://172.31.219.240:'+('8443' if expect else '8444'),str(expect).lower()],stdout=subprocess.PIPE,stderr=subprocess.DEVNULL,timeout=20)
        status,line=classify_result(result.returncode,result.stdout)
    except subprocess.TimeoutExpired:status='exec-timeout'
    except Exception:status='exec-unavailable'
    print('DIAG CONTROL sdk-read '+status,flush=True)
    if line is None:return False
    print(line,flush=True)
    return line.count('=true')==len(FIELDS)
