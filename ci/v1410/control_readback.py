#!/usr/bin/env python3
"""Draft actual stock v1.4.10 control qualification, disposable synthetic fixture only."""
from lab_api import *
import ssl

admin, tenant = init()
info = read_private('p059-bound-ids.json')['WARP4']
device = info['device_id']
cert = ROOT.parent / 'private' / 'fixture-ca-image' / 'fixture-ca.crt'
assert cert.is_file()
sslctx = ssl.create_default_context(cafile=str(cert))
fixture_opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect(), urllib.request.HTTPSHandler(context=sslctx))

def observed():
    with fixture_opener.open('https://172.31.219.240:8443/fixture/observed', timeout=5) as r:
        o = json.load(r)
    assert type(o['write_count']) is int and type(o['manual_slot_blocked']) is bool
    return o

def wait_for(f, seconds=120):
    deadline=time.monotonic()+seconds
    while time.monotonic()<deadline:
        try:
            x=f()
            if x:return x
        except (TimeoutError, urllib.error.URLError, RuntimeError):pass
        time.sleep(2)
    raise RuntimeError('control gate timed out')

def submitted(user, method='stop_charging', key=None):
    body={'device_id':device,'identify':method,'value':'{}'}
    if key:body['idempotency_key']=key
    d=api('POST','/api/v1/command/datas/pub',user,body)
    assert d['status']=='accepted' and d['message_id']
    return d['message_id']

def status(user,mid):
    return api('GET','/api/v1/command/datas/status/'+mid,user)

# Create a separate real tenant administrator through stock API; no DB mutation.
creds={'email':'tp819-lab-control-foreign@example.invalid','password':'Aa9!'+secrets.token_hex(10)}
api('POST','/api/v1/user',admin,{**creds,'name':'TP819 Lab Foreign Tenant','phone_number':'2025550101','remark':'isolated native cross-scope control test'})
foreign=login(creds)
wait_for(lambda:api('GET','/api/v1/device/online/status/'+device,tenant).get('is_online')==1,180)
# Native broker ACL refresh is 5s; WARP retries denied SUBACK after a 10s sample.
# Let a full retry cycle occur before first command; never manually inject or retry physical control.
time.sleep(16)
assert observed()=={'write_count':0,'manual_slot_blocked':False}

try:
    submitted(foreign)
except RuntimeError:
    pass
else:
    raise AssertionError('cross-tenant control submission was accepted')
assert observed()=={'write_count':0,'manual_slot_blocked':False}
print('PASS cross-tenant submission rejected',flush=True)

key='p059-stock-stop-'+secrets.token_hex(10)
print('CONTROL_GATE positive-submit',flush=True)
mid=submitted(tenant,key=key)
print('CONTROL_GATE positive-submit-accepted',flush=True)
# Report only known receipt state and fixture counters; no credentials,
# payloads, UUIDs, raw responses or unbounded logs.
known_states={'accepted','dispatching','broker_acknowledged','device_reported_success','device_reported_failure','expired','failed','publish_failed','timeout','not_found','rejected','fenced','unknown','superseded'}
last=None
def successful():
    global last
    s=status(tenant,mid)
    raw=s.get('status')
    safe=raw if raw in known_states else 'other'
    if safe!=last:
        print('CONTROL_RECEIPT_STATE '+safe,flush=True);last=safe
    return s if raw=='device_reported_success' else False
try:
    s=wait_for(successful,45)
    assert s['device_id']==device and s['message_id']==mid
finally:
    o=observed()
    count=o['write_count']
    if count not in (0,1):count='other'
    print('CONTROL_FIXTURE_OBSERVATION writes='+str(count)+' blocked='+str(o['manual_slot_blocked']).lower(),flush=True)
assert observed()=={'write_count':1,'manual_slot_blocked':True}
print('PASS native scoped stop receipt and independent TLS slot readback',flush=True)

# Re-submitting same idempotency key must reuse durable command receipt and produce no second write.
assert submitted(tenant,key=key)==mid
time.sleep(3)
assert observed()=={'write_count':1,'manual_slot_blocked':True}
print('PASS native idempotent replay',flush=True)
try:
    foreign_status=status(foreign,mid)
except RuntimeError:
    pass
else:
    assert foreign_status.get('status')=='not_found'
print('PASS foreign receipt denied',flush=True)

# This is a rejected test only; fixture has no start API and candidate only knows stop.
try:
    invalid=submitted(tenant,'start_charging')
except RuntimeError:
    pass # native admission may reject it before it reaches plugin, also correct.
else:
    wait_for(lambda:status(tenant,invalid).get('status')=='device_reported_failure',45)
assert observed()=={'write_count':1,'manual_slot_blocked':True}
print('PASS unsupported start rejected; no state change',flush=True)
save_private('control-evidence.private.json',{'device':device,'message_id':mid})
