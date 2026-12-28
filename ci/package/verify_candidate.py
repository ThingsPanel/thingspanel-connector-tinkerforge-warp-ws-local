#!/usr/bin/env python3
"""Validate dual-architecture exact candidate receipts; no container execution."""
import argparse, hashlib, json, pathlib, re, subprocess, struct

ARCHES={'amd64':62,'arm64':183}
DIGEST=re.compile(r'sha256:[0-9a-f]{64}')
DEPS={
 'github.com/eclipse/paho.mqtt.golang':'v1.5.0',
 'github.com/gorilla/websocket':'v1.5.3',
 'github.com/thingspanel/device-connector-sdk-go':'v1.1.0',
 'golang.org/x/net':'v0.27.0','golang.org/x/sync':'v0.7.0',
}
MODULE='github.com/ThingsPanel/thingspanel-connector-tinkerforge-warp-ws-local'
def digest_file(p):
    h=hashlib.sha256()
    with p.open('rb') as f:
        for chunk in iter(lambda:f.read(1<<20),b''):h.update(chunk)
    return 'sha256:'+h.hexdigest()

def verify_raw_digest(path,expected):
    raw=path.read_bytes()
    candidates=(raw,raw[:-1]) if raw.endswith(b'\n') else (raw,)
    assert any('sha256:'+hashlib.sha256(x).hexdigest()==expected for x in candidates), 'registry manifest digest mismatch'

def index_children(index):
    assert index.get('schemaVersion')==2
    manifests=index['manifests'];assert len(manifests)==2
    children={}
    for m in manifests:
        p=m['platform'];a=p['architecture']
        assert p['os']=='linux' and a in ARCHES and a not in children
        assert p.get('variant','') in (('',) if a=='amd64' else ('','v8'))
        assert DIGEST.fullmatch(m['digest']) and type(m['size']) is int and m['size']>0
        children[a]=m['digest']
    assert set(children)==set(ARCHES)
    return children

def expected_license_map(source):
    notices={str(p.relative_to(source/'licenses')):digest_file(p) for p in (source/'licenses').rglob('*') if p.is_file()}
    for n in ('LICENSE','LICENSE_SCOPE.md','NOTICE'):notices['first-party/'+n]=digest_file(source/n)
    notices['go-build-toolchain-LICENSE.txt']=notices['go-stdlib-LICENSE.txt']
    notices['go-build-toolchain-PATENTS.txt']=notices['go-stdlib-PATENTS.txt']
    return notices

def verify_module_info(text,arch):
    lines=text.splitlines(); assert lines and re.search(r'\bgo1\.22\.[0-9]+\b',lines[0])
    modules={};path=None;settings={}
    for line in lines[1:]:
        f=line.strip().split('\t')
        if f[0]=='path':path=f[1]
        if f[0]=='dep':
            assert len(f)>=3 and f[1] not in modules;modules[f[1]]=f[2]
        if f[0]=='=>':raise AssertionError('unexpected module replacement')
        if f[0]=='build' and len(f)>=2 and '=' in f[1]:
            k,v=f[1].split('=',1);settings[k]=v
    assert path==MODULE and modules==DEPS
    assert settings.get('GOOS')=='linux' and settings.get('GOARCH')==arch and settings.get('CGO_ENABLED')=='0'
    return re.search(r'go1\.22\.[0-9]+',lines[0]).group(0)

def verify_child(arch,child,root,source):
    verify_raw_digest(root/'manifest.json',child)
    manifest=json.loads((root/'manifest.json').read_text());assert manifest['schemaVersion']==2
    config_digest=manifest['config']['digest'];assert DIGEST.fullmatch(config_digest)
    inspect=json.loads((root/'inspect.json').read_text());assert len(inspect)==1
    i=inspect[0];c=i['Config']
    assert i['Id']==config_digest and i['Os']=='linux' and i['Architecture']==arch
    assert c['User']=='65534:65534' and c['Entrypoint']==['/app'] and not c.get('Cmd')
    assert not c.get('Volumes') and not c.get('OnBuild') and not c.get('Labels')
    assert all(not any(bad in v.lower() for bad in ('token=','password=','fixture')) for v in c.get('Env',[]))
    app=root/'app'
    with app.open('rb') as f:header=f.read(20)
    assert header[:5]==b'\x7fELF\x02' and header[5]==1 and struct.unpack_from('<H',header,18)[0]==ARCHES[arch]
    go_text=subprocess.check_output(['go','version','-m',str(app)],text=True)
    go_version=verify_module_info(go_text,arch)
    expected=expected_license_map(source)
    actual={str(p.relative_to(root/'licenses')):digest_file(p) for p in (root/'licenses').rglob('*') if p.is_file()}
    assert actual==expected, 'missing, extra or changed notice'
    rootfs=(root/'rootfs-paths.txt').read_text().splitlines()
    assert not any('fixture-ca' in p.lower() or 'fixture-key' in p.lower() or 'tp819-fixture' in p.lower() or p.lower().endswith('.private.json') for p in rootfs)
    return {'platform':'linux/'+arch,'manifest_digest':child,'config_digest':config_digest,'app_sha256':digest_file(app),'go_version':go_version,'licenses':actual}

def main():
    p=argparse.ArgumentParser()
    p.add_argument('--source',type=pathlib.Path,required=True);p.add_argument('--evidence',type=pathlib.Path,required=True)
    p.add_argument('--index',required=True);p.add_argument('--source-sha',required=True);p.add_argument('--run',required=True);p.add_argument('--attempt',required=True);p.add_argument('--tag',required=True)
    a=p.parse_args();assert DIGEST.fullmatch(a.index) and re.fullmatch(r'[0-9a-f]{40}',a.source_sha)
    assert a.run.isdigit() and a.attempt.isdigit()
    verify_raw_digest(a.evidence/'index.json',a.index)
    children=index_children(json.loads((a.evidence/'index.json').read_text()))
    out={'source':a.source_sha,'source_acceptance_run':52348341125,'source_acceptance_sha256':'e12ddbbc332bfa26a768ef26c1c67fd04fb1d1d793ecc0fd712eda604bb5383d','candidate_tag':a.tag,'run':a.run,'attempt':a.attempt,'index_digest':a.index,'platforms':[verify_child(arch,child,a.evidence/arch,a.source) for arch,child in sorted(children.items())],'scope':'unsigned registry candidate only; synthetic stock source acceptance is not packaged acceptance'}
    (a.evidence/'candidate-receipt.json').write_text(json.dumps(out,indent=2)+'\n')
    print('PASS exact dualarch config/app/module/license receipt')
if __name__=='__main__':main()
