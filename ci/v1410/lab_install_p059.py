#!/usr/bin/env python3
from lab_api import *
admin,tenant=init()
catalog=api('GET','/api/v1/plugin/catalog',admin)
entries=[c for c in catalog if c.get('id')=='tinkerforge-warp-ws-local']
assert len(entries)==1,'signed P059 catalog entry absent'
entry=entries[0]
print('Verified P059 listed from signed Agent catalog', {'id':entry.get('id'),'version':entry.get('version'),'service_identifier':entry.get('service_identifier')})
field=entry.get('fields',{}).get('WARP_ALLOWED_CIDRS')
assert entry.get('version')=='1.0.2' and isinstance(field,dict)
assert field.get('required') is True and field.get('secret') is False and not field.get('default')
assert field.get('pattern')
print('PASS catalog exposes required CIDR operator field without default')
assert not entry.get('installation'),'fresh isolated run required'
row=api('POST','/api/v1/plugin/installs',admin,{'plugin_id':'tinkerforge-warp-ws-local','config':{}},headers={'Idempotency-Key':'tp819-lab-p059-uid-v102-package'})
assert row.get('state')=='pending_config' and row.get('id') and row.get('generation',0)==0
assert not row.get('config',{}).get('WARP_ALLOWED_CIDRS')
print('PASS missing CIDR stays pending_config without starting plugin')
path='/api/v1/plugin/installs/'+row['id']+'/config'
for forbidden in ('0.0.0.0/0','::/0','0.0.0.0/00','not-cidr','172.31.219.240/32,0.0.0.0/0'):
    try:
        api('PUT',path,admin,{'config':{'WARP_ALLOWED_CIDRS':forbidden}})
    except RuntimeError as exc:
        assert 'HTTP 400' in str(exc) or 'returned code 400' in str(exc)
    else: raise AssertionError('invalid CIDR accepted')
    assert api('GET','/api/v1/plugin/installs/'+row['id'],admin).get('state')=='pending_config'
print('PASS invalid CIDR and IPv4/IPv6 /0 rejected by platform form')
# Only the dedicated synthetic fixture IP, explicit operator input through
# the official API (not a catalog fixed/default CIDR).
row=api('PUT',path,admin,{'config':{'WARP_ALLOWED_CIDRS':'172.31.219.240/32'}})
assert row.get('state') in ('installing','enabled') and row.get('config',{}).get('WARP_ALLOWED_CIDRS')=='172.31.219.240/32'
print('PASS explicit isolated fixture CIDR accepted via official config API')
assert row.get('id')
for i in range(60):
    row=api('GET','/api/v1/plugin/installs/'+row['id'],admin)
    view={k:row.get(k) for k in ('id','plugin_id','state','desired','health','version','generation','op_step','error_code')}
    print('P059 install',view,flush=True)
    if row.get('state')=='enabled':
        assert row.get('version')=='1.0.2'
        save_private('p059-install-evidence.json',view)
        break
    if row.get('state') in ('failed','disabled','error'):
        raise RuntimeError('P059 installation failed: '+str(view))
    time.sleep(5)
else: raise RuntimeError('P059 install deadline reached without enabled status')
