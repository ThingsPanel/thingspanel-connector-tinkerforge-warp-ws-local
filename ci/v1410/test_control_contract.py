import copy,json,pathlib,subprocess,unittest,hashlib
from control_contract import admission_rejected,current_stamp,negative_receipt,deleted_admission_result
from control_sdk_readiness import classify_result,FIELDS

class TestControlContract(unittest.TestCase):
    def test_time(self):
        self.assertEqual(current_stamp('2026-12-29T01:02:03.000000000Z'),current_stamp('2026-12-29T09:02:03+08:00'))
        for ts in ('2026-12-29T01:02:03',1700000000000,True,None):
            with self.assertRaises(AssertionError):current_stamp(ts)
    def test_receipts(self):
        r={'device_id':'d','message_id':'m','status':'failed','error_message':'device acknowledgement timed out'}
        self.assertEqual(negative_receipt(r,'m','d',True),'ack-timeout-no-write-not-permission-denial')
        with self.assertRaises(AssertionError):negative_receipt(r,'m','d',False)
        with self.assertRaises(AssertionError):negative_receipt({**r,'status':'device_reported_success'},'m','d',True)
        with self.assertRaises(AssertionError):negative_receipt(r,'different','d',True)
        self.assertEqual(negative_receipt({**r,'status':'device_reported_failure'},'m','d'),'device-refusal')
        self.assertFalse(negative_receipt({**r,'status':'broker_acknowledged'},'m','d'))
    def test_admission(self):
        for code in (100002,201002):
            self.assertTrue(admission_rejected(RuntimeError(f'POST /api/v1/command/datas/pub: returned code {code}')))
        for e in ('POST /api/v1/command/datas/pub: HTTP 500, code 100002','POST /api/v1/command/datas/pub: returned code 100003','transport unavailable'):
            self.assertFalse(admission_rejected(RuntimeError(e)))
    def test_deleted(self):
        self.assertTrue(deleted_admission_result({"code":100000,"message":"failed to load device from database: record not found"}))
        self.assertFalse(deleted_admission_result({"code":100000,"message":"db connection lost"}))
        self.assertFalse(deleted_admission_result({"code":200,"data":{"status":"accepted"}}))
    def test_sdk_filter(self):
        tenant='abcdef12';access='10000000-0000-0000-0000-000000000001'
        did='20000000-0000-0000-0000-000000000001';cfg='30000000-0000-0000-0000-000000000001'
        remote='warp-0123456789abcdef0123456789abcdef'
        number='svc-'+hashlib.sha256(f'{tenant}:{access}:{remote}'.encode()).hexdigest()[:32]
        def make(expect=True):
            endpoint='https://172.31.219.240:'+('8443' if expect else '8444')
            return {'code':200,'data':[{'id':access,'tenant_id':tenant,'voucher':json.dumps({'endpoint':endpoint,'username':'fixture-control','password':'NO_ECHO','interval_seconds':10}),'devices':[{'id':did,'tenant_id':tenant,'service_access_id':access,'device_config_id':cfg,'device_number':number,'is_enabled':'enabled','activate_flag':'active','voucher':'{"username":"NO_ECHO"}','protocol_config':json.dumps({'remote_id':remote,'device_number':remote,'enable_stop_control':expect})}]}]}
        def probe(doc,expect=True):
            args=['awk']
            for k,v in {'label':'CONTROL','did':did,'number':number,'tenant':tenant,'cfg':cfg,'access':access,'remote':remote,'discovery':remote,'endpoint':'https://172.31.219.240:'+('8443' if expect else '8444'),'expect':str(expect).lower()}.items():args+=['-v',k+'='+v]
            args+=['-f',str(pathlib.Path(__file__).with_name('control_sdk_filter.awk'))]
            r=subprocess.run(args,input=json.dumps(doc).encode(),capture_output=True)
            self.assertNotIn(b'NO_ECHO',r.stdout+r.stderr)
            _,line=classify_result(r.returncode,r.stdout)
            return line is not None and line.count('=true')==len(FIELDS)
        self.assertTrue(probe(make()));self.assertTrue(probe(make(False),False))
        for key,value in [('tenant_id','wrong'),('id','wrong')]:
            doc=make();doc['data'][0][key]=value;self.assertFalse(probe(doc))
        doc=make();doc['data'].append(copy.deepcopy(doc['data'][0]));self.assertFalse(probe(doc))
        for nested in ('{"remote_id":"'+remote+'","device_number":"'+remote+'","enable_stop_control":false,"enable_stop_control":true}', '{"remote_id":"'+remote+'","device_number":"'+remote+'","enable_stop_control":true,"Enable_Stop_Control":false}'):
            doc=make();doc['data'][0]['devices'][0]['protocol_config']=nested;self.assertFalse(probe(doc))
        doc=make();doc['data'][0]['devices'][0]['service_access_id']='wrong';self.assertFalse(probe(doc))
        doc=make();doc['data'][0]['devices'][0]['voucher']='{"username":"NO_ECHO","password":null}';self.assertFalse(probe(doc))
        doc=make();doc['data'][0]['devices'][0]['protocol_config']=make()['data'][0]['devices'][0]['protocol_config'].replace('true','false');self.assertFalse(probe(doc))

if __name__=='__main__':unittest.main()
