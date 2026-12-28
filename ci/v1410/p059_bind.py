#!/usr/bin/env python3
from lab_api import *
from hashlib import sha256
def gate(label):print('BIND_GATE '+label,flush=True)
gate('tenant-init')
admin,tenant=init()
gate('catalog')
catalog=api('GET','/api/v1/plugin/catalog',admin)
installation=next(e['installation'] for e in catalog if e['id']=='tinkerforge-warp-ws-local')
if installation['state']!='enabled':raise RuntimeError('Plugin is not enabled; do not create bindings')
gate('plugin-registry')
plugin=api('GET','/api/v1/service/plugin/info',tenant,query={'service_identifier':'tinkerforge-warp-ws-local'})
plugin_id=plugin.get('id') if isinstance(plugin,dict) else None
assert plugin_id
gate('voucher-form')
form=api('GET','/api/v1/service/access/voucher/form',tenant,query={'service_plugin_id':plugin_id})
assert 'energy_manager_endpoint' in json.dumps(form) and 'password' in json.dumps(form)
print('Platform service plugin registry & voucher form OK')
statefile='p059-bound-ids.json'
state={}
def persist(task,values):
    state.setdefault(task,{}).update(values);save_private(statefile,state)
tasks=[
 ('WARP4','TP819-P059-WARP4',{'endpoint':'https://172.31.219.240:8443','interval_seconds':10,'username':'fixture-control','password':'fixture-only-not-real'},
  {'iec61851_state_raw':2,'configured_external_current_a':6,'configured_user_current_a':0,'active_power_w':-125,'import_energy_kwh':3.5,'current_l1_a':0,'voltage_l1_v':230,'vehicle_soc_pct':0,'pm_active_phases':3}),
 ('WARP2WEM','TP819-P059-WARP2',{'endpoint':'http://172.31.219.240:8081','energy_manager_endpoint':'http://172.31.219.240:8082','interval_seconds':10},
  {'iec61851_state_raw':1,'configured_external_current_a':7,'active_power_w':320,'import_energy_kwh':12.5,'relative_energy_kwh':0,'current_l1_a':0,'current_l2_a':4,'current_l3_a':5,'voltage_l1_v':232,'voltage_l2_v':233,'voltage_l3_v':234,'pm_active_phases':1,'pm_external_control_raw':1})
]
# Identical command model, independent same-model TLS synthetic endpoint; no opt-in.
name,uid,config,expected=tasks[0]
tasks.insert(1,('WARP4DENY',uid+'-DENY',{**config,'endpoint':'https://172.31.219.240:8444'},dict(expected)))
for task,uid,config,expected in tasks:
    voucher=json.dumps(config,separators=(',',':'))
    persist(task,{'voucher':voucher})
    gate(task+'-create-access')
    a=api('POST','/api/v1/service/access',tenant,{'name':'TP819-LAB-'+task,'service_plugin_id':plugin_id,'voucher':voucher},headers={'Idempotency-Key':'tp819-lab-p059-'+task+'-access'})
    persist(task,{'access_id':a['id']})
    gate(task+'-discovery')
    discovered=api('GET','/api/v1/service/access/device/list',tenant,query={'voucher':voucher,'page':1,'page_size':10})
    records=discovered.get('list',[]) if isinstance(discovered,dict) else []
    gate(task+'-discovery-count')
    assert len(records)==1
    device=records[0]
    expected_id='warp-'+sha256(('warp:'+uid).encode()).hexdigest()[:32]
    gate(task+'-discovery-identity')
    ident=json.loads(device['protocol_config'])
    assert expected_id==device.get('device_number')==ident.get('remote_id')==ident.get('device_number')
    name='TP819-LAB-'+task+'-synthetic-model'
    gate(task+'-create-template')
    t=api('POST','/api/v1/device/template',tenant,{'name':name,'description':'Synthetic lab fixture; no actual equipment'})
    if isinstance(t,dict) and t.get('id'):tid=t['id']
    else:
        items=api('GET','/api/v1/device/template',tenant,query={'name':name,'page':1,'page_size':10})
        hits=[x for x in items['list'] if x.get('name')==name]
        assert len(hits)==1;tid=hits[0]['id']
    persist(task,{'template_id':tid})
    gate(task+'-telemetry-model')
    for key in expected:
        unit='W' if key.endswith('_w') else 'kWh' if key.endswith('_kwh') else 'A' if key.endswith('_a') else 'V' if key.endswith('_v') else '%' if key.endswith('_pct') else ''
        api('POST','/api/v1/device/model/telemetry',tenant,{'data_identifier':key,'data_name':key,'unit':unit,'data_type':'Number','read_write_flag':'R','description':'Read-only synthetic fixture value','device_template_id':tid})
    if task in ('WARP4','WARP4DENY'):
        gate(task+'-command-model')
        api('POST','/api/v1/device/model/commands',tenant,{'device_template_id':tid,'data_identifier':'stop_charging','data_name':'Stop charging (synthetic only)','params':'[]','description':'Fixture control; no actual equipment'})
    gate(task+'-device-config')
    new=api('POST','/api/v1/device_config',tenant,{'name':'TP819-LAB-'+task+'-config','device_type':'1','protocol_type':'MQTT','device_conn_type':'B','device_template_id':tid})
    assert new.get('id');persist(task,{'config_id':new['id']})
    gate(task+'-bind')
    result=api('POST','/api/v1/device/service/access/batch',tenant,{'service_access_id':a['id'],'device_list':[{'device_name':'TP819-LAB-'+task,'device_number':device['device_number'],'device_config_id':new['id'],'protocol_config':json.dumps({**ident, 'enable_stop_control': task=='WARP4'},separators=(',',':'))}]})
    gate(task+'-bound-id')
    # Exact CE CreateDeviceBatch returns deviceList; no fuzzy /device/list fallback.
    assert isinstance(result,list) and len(result)==1 and isinstance(result[0],dict)
    d=result[0]
    import uuid
    assert str(uuid.UUID(d['id']))==d['id']
    gate(task+'-bound-detail')
    detail=api('GET','/api/v1/device/detail/'+d['id'],tenant)
    assert detail['id']==d['id'] and detail['service_access_id']==a['id']
    assert detail['device_config_id']==new['id'] and detail['is_enabled']=='enabled' and detail['activate_flag']=='active'
    actual_number='svc-'+sha256((detail['tenant_id']+':'+a['id']+':'+expected_id).encode()).hexdigest()[:32]
    assert detail['device_number']==d['device_number']==actual_number
    external=json.loads(detail['protocol_config'])
    assert external['remote_id']==expected_id and external['device_number']==expected_id and external['enable_stop_control'] is (task=='WARP4')
    persist(task,{'device_id':d['id'],'tenant_id':detail['tenant_id'],'device_number':expected_id,'platform_device_number':detail['device_number'],'expected':expected})
assert len({x['device_id'] for x in state.values()})==3
print('BIND COMPLETE')
