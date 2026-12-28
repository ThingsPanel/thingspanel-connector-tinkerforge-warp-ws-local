#!/usr/bin/env python3
"""Test-only exact registry candidate / fixture CA derivative identity checks."""
import hashlib,json,pathlib,re,subprocess,sys,tempfile
sys.path.insert(0,str(pathlib.Path(__file__).resolve().parents[1]/'package'))
from verify_candidate import verify_raw_digest,index_children,digest_file
CI=pathlib.Path(__file__).resolve().parent
RECEIPT_SHA='sha256:ca702504207fbf70ccd2e3409d758657647bc2710087adbe47722e2bb0273feb'
SOURCE='18c2d192e26cdb070e47ba1cd362d2953326ecac'
REF='ghcr.io/thingspanel/thingspanel-connector-tinkerforge-warp-ws-local'
INDEX='sha256:d485f4f3e3083241f0a9d2382ee112cc34be171270e9fd07e1f38ad76bf11de3'
MANIFEST='sha256:935c81c133cabceccbce3387bb9f985a71ac63ad9db6ad0af72e0b3fbb66d792'
CONFIG='sha256:28775139bee6ecef4b6d24f3857408384331b68ab83f90f0e7cff39351d6cea8'
APP='sha256:d50e79b739617939e55caa2f69aa27482907dacb56b0375cea4b08c9c203ee12'
def read_receipt(path=CI/'packaged-candidate-receipt.json'):
    assert digest_file(path)==RECEIPT_SHA
    d=json.loads(path.read_text())
    assert d['source']==SOURCE and d['run']=='52351640059' and d['attempt']=='1'
    assert d['source_acceptance_run']==52348341125
    assert d['candidate_tag']==REF+':candidate-v1.0.2-18c2d192e26c-run-52351640059-1'
    assert d['index_digest']==INDEX and len(d['platforms'])==2
    a=next(x for x in d['platforms'] if x['platform']=='linux/amd64')
    assert (a['manifest_digest'],a['config_digest'],a['app_sha256'],a['go_version'])==(MANIFEST,CONFIG,APP,'go1.22.12')
    assert len(a['licenses'])==19
    return a
def verify_config(i,original):
    assert i['Os']=='linux' and i['Architecture']=='amd64'
    c=i['Config']
    assert c['User']=='65534:65534' and c['Entrypoint']==['/app'] and not c.get('Cmd')
    assert not c.get('Volumes') and not c.get('OnBuild') and not c.get('Labels')
    assert not any(e.startswith(('SSL_CERT_FILE=','SSL_CERT_DIR=')) for e in c.get('Env',[]))
    assert (i['Id']==CONFIG) if original else (i['Id']!=CONFIG)
    assert re.fullmatch(r'sha256:[0-9a-f]{64}',i['Id'])
    assert i['RootFS']['Layers']
def verify_layers(base,derived):
    verify_config(base,True);verify_config(derived,False)
    l,r=base['RootFS']['Layers'],derived['RootFS']['Layers']
    assert len(r)>len(l) and r[:len(l)]==l
    # No environment, entrypoint, user or security config change in trust-only layer.
    for k in ('Env','User','Entrypoint','Cmd','ExposedPorts','WorkingDir'):
        assert base['Config'].get(k)==derived['Config'].get(k)
def docker(*args):
    return subprocess.check_output(['docker',*args],stderr=subprocess.DEVNULL,timeout=180)
def image(ref):
    d=json.loads(docker('image','inspect',ref));assert len(d)==1
    return d[0]
def extract(ref,root):
    cid=docker('create','--platform','linux/amd64',ref).decode().strip()
    assert re.fullmatch('[0-9a-f]{64}',cid)
    try:
        root.mkdir(mode=0o700,parents=True,exist_ok=True);(root/'licenses').mkdir(mode=0o700)
        docker('cp',cid+':/app',str(root/'app'))
        docker('cp',cid+':/licenses/.',str(root/'licenses'))
        # Original release image contains no fixture CA/fixture private keys.
        proc=subprocess.Popen(['docker','export',cid],stdout=subprocess.PIPE,stderr=subprocess.DEVNULL)
        try:
            listing=subprocess.check_output(['tar','-tf','-'],stdin=proc.stdout,stderr=subprocess.DEVNULL,timeout=60).decode()
            proc.stdout.close();assert proc.wait(timeout=15)==0
        finally:
            if proc.poll() is None:proc.kill();proc.wait()
        return listing.splitlines()
    finally:
        docker('rm',cid)
def verify_payload(root,expected):
    assert digest_file(root/'app')==APP
    got={str(p.relative_to(root/'licenses')):digest_file(p) for p in (root/'licenses').rglob('*') if p.is_file()}
    assert got==expected['licenses']
def pull(local):
    expected=read_receipt()
    assert re.fullmatch(r'tp819-ci-[0-9]+-[0-9]+-p059:local',local)
    with tempfile.TemporaryDirectory() as td:
        root=pathlib.Path(td)
        for name,digest in (('index',INDEX),('manifest',MANIFEST)):
            p=root/(name+'.json')
            p.write_bytes(docker('buildx','imagetools','inspect',REF+'@'+digest,'--raw'))
            verify_raw_digest(p,digest)
            if name=='index':assert index_children(json.loads(p.read_text()))['amd64']==MANIFEST
            else:assert json.loads(p.read_text())['config']['digest']==CONFIG
        docker('pull','--platform','linux/amd64',REF+'@'+MANIFEST)
        base=image(REF+'@'+MANIFEST);verify_config(base,True)
        listing=extract(REF+'@'+MANIFEST,root/'original')
        verify_payload(root/'original',expected)
        assert not any('tp819-fixture' in p.lower() or 'fixture-ca' in p.lower() or 'fixture-key' in p.lower() for p in listing)
        docker('tag',REF+'@'+MANIFEST,local)
        assert image(local)['Id']==CONFIG
def overlay(base_ref,derived_ref,ca_path):
    expected=read_receipt()
    base,derived=image(base_ref),image(derived_ref)
    verify_layers(base,derived)
    with tempfile.TemporaryDirectory() as td:
        root=pathlib.Path(td)
        old_paths=extract(base_ref,root/'original')
        new_paths=extract(derived_ref,root/'derived')
        for name in ('original','derived'):verify_payload(root/name,expected)
        assert (root/'original'/'app').read_bytes()==(root/'derived'/'app').read_bytes()
        assert not any('tp819-fixture' in p.lower() for p in old_paths)
        assert any(p.removeprefix('./').rstrip('/')=='usr/local/share/ca-certificates/tp819-fixture.crt' for p in new_paths)
        assert not any('fixture-key' in p.lower() or 'ca-key.pem' in p.lower() or 'fixture-cert.pem' in p.lower() for p in new_paths)
        cid=docker('create','--platform','linux/amd64',derived_ref).decode().strip()
        try:
            p=root/'overlay-ca.crt';docker('cp',cid+':/usr/local/share/ca-certificates/tp819-fixture.crt',str(p))
            assert digest_file(p)==digest_file(pathlib.Path(ca_path))
        finally:docker('rm',cid)
if __name__=='__main__':
    assert sys.argv[1] in ('pull','overlay')
    if sys.argv[1]=='pull':assert len(sys.argv)==3;pull(sys.argv[2])
    else:assert len(sys.argv)==5;overlay(*sys.argv[2:])
