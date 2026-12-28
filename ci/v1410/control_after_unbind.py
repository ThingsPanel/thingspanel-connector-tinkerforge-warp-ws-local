#!/usr/bin/env python3
"""Observe native missing-device rejection and zero fixture mutation after unbind."""
from lab_api import *
from control_contract import deleted_admission_result
import ssl
_,tenant=init()
info=read_private('control-evidence.private.json')
bound=read_private('p059-bound-ids.json')
time.sleep(12) # cover production-compatible plugin reconciliation interval 10s after scope refresh
for task,did in (('WARP4',info['device']),('WARP4DENY',info['deny_device'])):
    assert bound[task]['device_id']==did
    discover=api('GET','/api/v1/service/access/device/list',tenant,
        query={'voucher':bound[task]['voucher'],'page':1,'page_size':10})
    matches=[r for r in discover.get('list',[]) if r.get('device_number')==bound[task]['device_number']]
    assert len(matches)==1 and matches[0].get('is_bind',False) is False
    # Exact stock missing-row branch wraps gorm ErrRecordNotFound as system
    # error 100000. Inspect only fixed code/message in private process; never
    # call unrelated failures or transport errors a successful revoke proof.
    request=urllib.request.Request(BASE+'/api/v1/command/datas/pub',method='POST',
        headers={'x-token':tenant,'Content-Type':'application/json'},
        data=json.dumps({'device_id':did,'identify':'stop_charging','value':'{}'}).encode())
    with OPENER.open(request,timeout=20) as r:
        assert r.status==200 and deleted_admission_result(json.load(r))
    print('PASS native deleted-device admission rejected '+task,flush=True)
assert isinstance(api('GET','/api/v1/service/plugin/info',tenant,query={'service_identifier':'tinkerforge-warp-ws-local'}),dict)
time.sleep(7)
ctx=ssl.create_default_context(cafile=str(ROOT.parent/'private'/'fixture-ca-image'/'fixture-ca.crt'))
o=urllib.request.build_opener(urllib.request.ProxyHandler({}),NoRedirect(),urllib.request.HTTPSHandler(context=ctx))
with o.open('https://172.31.219.240:8443/fixture/observed',timeout=5) as r:
    o1=json.load(r);assert o1['write_count']==1 and o1['control_attempts']==1 and o1['manual_slot_blocked'] is True and o1['post_write_readbacks']>=1
with o.open('https://172.31.219.240:8444/fixture/observed',timeout=5) as r:
    assert json.load(r)=={'write_count':0,'manual_slot_blocked':False,'post_write_readbacks':0,'control_attempts':0}
print('PASS post-unbind revoked control; independent fixture mutation attempts unchanged',flush=True)
