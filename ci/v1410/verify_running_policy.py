"""Check actual activated official Agent container, print no secrets."""
import json, os, re, subprocess, sys, pathlib, hashlib
expected=sys.argv[1]
assert re.fullmatch(r'sha256:[0-9a-f]{64}',expected)
def run(*args):
    return subprocess.check_output(args,stderr=subprocess.DEVNULL,text=True,timeout=30)
ledger=json.loads(run('docker','exec','tp-agent-'+os.environ['TP819_PROJECT'],'cat','/run/agent/state/state.json.activation'))
row=ledger['instances']['tinkerforge-warp-ws-local']; cid=row['container_id']
assert re.fullmatch(r'[0-9a-f]{64}',cid)
assert re.fullmatch(r'tp-agent-prepared-[0-9a-f]{40}',row['container_name'])
x=json.loads(run('docker','inspect','--format','{{json .}}',cid))
assert x['Id']==cid and x['State']['Running'] is True and x['Image']==expected
assert x['Config']['User']=='65534:65534'
assert run('docker','exec',cid,'id','-u').strip()=='65534'
assert run('docker','exec',cid,'id','-g').strip()=='65534'
hc=x['HostConfig']
assert hc['ReadonlyRootfs'] is True and 'ALL' in hc['CapDrop']
assert any(o in ('no-new-privileges','no-new-privileges:true','no-new-privileges=true') for o in hc['SecurityOpt'])
assert [x for x in x['Config']['Env'] if x.startswith('WARP_ALLOWED_CIDRS=')]==['WARP_ALLOWED_CIDRS=172.31.219.240/32']
assert [v for v in x['Config']['Env'] if v.startswith('SERVICE_SYNC_INTERVAL=')]==['SERVICE_SYNC_INTERVAL=10s']
assert run('docker','exec',cid,'sha256sum','/app').split()[0]=='d50e79b739617939e55caa2f69aa27482907dacb56b0375cea4b08c9c203ee12'

assert not [e for e in x['Config']['Env'] if e.startswith('SSL_CERT_FILE=') or e.startswith('SSL_CERT_DIR=')]
cert=pathlib.Path(os.environ['TP819_LAB_DIR']).parent/'private'/'fixture-ca-image'/'fixture-ca.crt'
digest=hashlib.sha256(cert.read_bytes()).hexdigest()
assert run('docker','exec',cid,'sha256sum','/usr/local/share/ca-certificates/tp819-fixture.crt').split()[0]==digest

assert run('docker','exec',cid,'stat','-c','%a','/usr/local/share/ca-certificates/tp819-fixture.crt').strip()=='644'
