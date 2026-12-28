#!/usr/bin/env python3
"""Actual stock native stop route; synthetic fixture only, no command retry."""
from lab_api import *
from control_sdk_readiness import sdk_flags
from control_contract import admission_rejected,current_stamp,negative_receipt
from math import isclose
import ssl,re

admin,tenant=init()
state=read_private('p059-bound-ids.json')
info,deny=state['WARP4'],state['WARP4DENY']
device=info['device_id']
cert=ROOT.parent/'private'/'fixture-ca-image'/'fixture-ca.crt'
ctx=ssl.create_default_context(cafile=str(cert))
opener=urllib.request.build_opener(urllib.request.ProxyHandler({}),NoRedirect(),urllib.request.HTTPSHandler(context=ctx))

def observed(port=8443):
    assert port in (8443,8444)
    with opener.open('https://172.31.219.240:'+str(port)+'/fixture/observed',timeout=5) as r:
        o=json.load(r)
    assert type(o['write_count']) is int and type(o['manual_slot_blocked']) is bool and type(o['post_write_readbacks']) is int and type(o['control_attempts']) is int
    return o

def unchanged():
    return observed(8444)=={'write_count':0,'manual_slot_blocked':False,'post_write_readbacks':0,'control_attempts':0}

def wait(label,check,seconds=120):
    deadline=time.monotonic()+seconds
    while time.monotonic()<deadline:
        try:
            if result:=check():
                print('PASS CONTROL '+label,flush=True)
                return result
        except (TimeoutError,urllib.error.URLError,RuntimeError):pass
        time.sleep(2)
    print('FAIL_GATE CONTROL '+label,flush=True)
    raise RuntimeError('control gate timed out')

def fresh(binding,since):
    did=binding['device_id']
    rows=api('GET','/api/v1/telemetry/datas/current/'+did,tenant)
    if not isinstance(rows,list):return False
    f={r.get('key'):r for r in rows if r.get('device_id')==did and r.get('ts') is not None}
    for k,want in binding['expected'].items():
        val=f.get(k,{}).get('value')
        if type(val) not in (int,float) or not isclose(val,want,rel_tol=0,abs_tol=1e-8):return False
    status=api('GET','/api/v1/device/online/status/'+did,tenant)
    if status.get('is_online')!=1 or status.get('device_status')!=1:return False
    ts=min(current_stamp(f[k]['ts']) for k in binding['expected'])
    return ts if since<ts<=time.time()+3 else False

def submitted(token,did,method='stop_charging',key=None,body='{}'):
    request={'device_id':did,'identify':method,'value':body,'ack_timeout_seconds':30}
    if key:request['idempotency_key']=key
    d=api('POST','/api/v1/command/datas/pub',token,request)
    assert d['status']=='accepted' and re.fullmatch(r'[0-9a-f-]{36}',d['message_id'])
    return d['message_id']

def receipt(token,mid):
    return api('GET','/api/v1/command/datas/status/'+mid,token)

def denied_admission(token,did,method='stop_charging',body='{}'):
    try:
        mid=submitted(token,did,method,body=body)
    except RuntimeError as e:
        # Do not count a 5xx transport failure as an access rejection.
        if not admission_rejected(e):raise
        return None
    return mid

def require_terminal(mid,did,allow_timeout=False):
    def check():
        return negative_receipt(receipt(tenant,mid),mid,did,allow_timeout)
    return wait('negative terminal receipt',check,75)

for b,expect in ((info,True),(deny,False)):
    detail=api('GET','/api/v1/device/detail/'+b['device_id'],tenant)
    assert detail['tenant_id']==b['tenant_id'] and detail['service_access_id']==b['access_id']
    assert detail['device_config_id']==b['config_id'] and detail['device_number']==b['platform_device_number']
    assert detail['is_enabled']=='enabled' and detail['activate_flag']=='active'
    p=json.loads(detail['protocol_config'])
    assert p['remote_id']==p['device_number']==b['device_number'] and p['enable_stop_control'] is expect
    cmds=api('GET','/api/v1/command/datas/'+b['device_id'],tenant)
    matches=[c for c in cmds if c.get('data_identifier')=='stop_charging']
    assert len(matches)==1 and json.loads(matches[0]['params'])==[]
    wait('managed SDK binding '+('opt-in' if expect else 'default deny'),lambda:sdk_flags(b,expect),60)

# Actual two fresh monitor samples after authenticated scope, not a sleep-only gate.
since=time.time()
one=wait('first new monitor sample',lambda:fresh(info,since),40)
wait('second new monitor sample',lambda:fresh(info,one),40)
wait('default-deny monitoring sample',lambda:fresh(deny,since),40)
wait('managed SDK binding opt-in',lambda:sdk_flags(info,True),30)
print('DIAG CONTROL broker grant unobserved; authorized synthetic native receipt is decisive',flush=True)
assert observed()=={'write_count':0,'manual_slot_blocked':False,'post_write_readbacks':0,'control_attempts':0} and unchanged()

# Existing exact stock foreign tenant admission and own native positive control.
creds={'email':'tp819-lab-control-foreign@example.invalid','password':'Aa9!'+secrets.token_hex(10)}
api('POST','/api/v1/user',admin,{**creds,'name':'TP819 Lab Foreign Tenant','phone_number':'2025550101','remark':'isolated native cross-scope control test'})
foreign=login(creds)
assert denied_admission(foreign,device) is None
assert observed()['write_count']==0 and observed()['control_attempts']==0 and unchanged()
print('PASS CONTROL cross-tenant submission rejected',flush=True)
key='p059-stock-stop-'+secrets.token_hex(10)
mid=submitted(tenant,device,key=key)
print('CONTROL_GATE positive-submit-accepted',flush=True)
last=None
def complete():
    global last
    r=receipt(tenant,mid)
    assert r['device_id']==device and r['message_id']==mid
    status=r['status']
    known={'accepted','dispatching','broker_acknowledged','device_reported_success','device_reported_failure','device_failed','expired','failed','publish_failed','fenced','timeout'}
    safe=status if status in known else 'other'
    if safe!=last:print('CONTROL_RECEIPT_STATE '+safe,flush=True);last=safe
    if status in {'device_reported_failure','device_failed','expired','failed','publish_failed','fenced','timeout'}:raise AssertionError('positive command terminal failure')
    o=observed()
    return status=='device_reported_success' and o['write_count']==1 and o['control_attempts']==1 and o['manual_slot_blocked'] and o['post_write_readbacks']>=1
try:
    wait('native scoped stop receipt and independent TLS slot readback',complete,60)
finally:
    snapshot=observed()
    def bounded(n):return str(n) if n in (0,1) else 'other'
    print('CONTROL_FIXTURE_OBSERVATION attempts='+bounded(snapshot['control_attempts'])+
          ' writes='+bounded(snapshot['write_count'])+' blocked='+str(snapshot['manual_slot_blocked']).lower()+
          ' readback='+str(snapshot['post_write_readbacks']>=1).lower(),flush=True)
assert unchanged()
assert submitted(tenant,device,key=key)==mid
time.sleep(4)
assert observed()['write_count']==1 and observed()['control_attempts']==1 and unchanged()
print('PASS CONTROL native idempotent replay no additional write',flush=True)
assert receipt(foreign,mid).get('status')=='not_found'
print('PASS CONTROL foreign receipt hidden',flush=True)
# Same command model, same credential class, *separate* device with false opt-in.
denied=denied_admission(tenant,deny['device_id'])
why='admission-rejected' if denied is None else require_terminal(denied,deny['device_id'],allow_timeout=True)
assert unchanged() and observed()['write_count']==1 and observed()['control_attempts']==1
print('PASS CONTROL default-deny no write '+why,flush=True)
# Invalid payload and unknown command; no second vendor mutation.
for method,body in [('stop_charging','{"unexpected":true}'),('start_charging','{}')]:
    invalid=denied_admission(tenant,device,method,body)
    if invalid is not None:assert require_terminal(invalid,device)=='device-refusal'
    assert unchanged() and observed()['write_count']==1 and observed()['control_attempts']==1
print('PASS CONTROL invalid or unsupported command no write',flush=True)
post_control=time.time()
wait('continued original telemetry after control',lambda:fresh(info,post_control),45)
wait('continued default-deny telemetry',lambda:fresh(deny,post_control),45)
save_private('control-evidence.private.json',{'device':device,'message_id':mid,'deny_device':deny['device_id']})
