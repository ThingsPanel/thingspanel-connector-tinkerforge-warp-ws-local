import copy,json,pathlib,tempfile,unittest
from unittest.mock import patch
from package_stock_identity import APP,CONFIG,RECEIPT_SHA,read_receipt,verify_config,verify_layers,verify_payload

def config():
    return {'Id':CONFIG,'Os':'linux','Architecture':'amd64','Config':{'User':'65534:65534','Entrypoint':['/app'],'Cmd':None,'Env':['PATH=/usr/bin:/bin'],'ExposedPorts':{'9001/tcp':{}},'WorkingDir':''},'RootFS':{'Layers':['sha256:'+'1'*64,'sha256:'+'2'*64]}}
class TestStockPackageIdentity(unittest.TestCase):
    def test_actual_receipt(self):
        a=read_receipt()
        self.assertEqual(a['config_digest'],CONFIG)
        self.assertEqual(a['app_sha256'],APP)
        self.assertEqual(len(a['licenses']),19)
        with tempfile.TemporaryDirectory() as d:
            path=pathlib.Path(d)/'wrong.json';path.write_text(json.dumps(a))
            with self.assertRaises(AssertionError):read_receipt(path)
    def test_layer_identity(self):
        b=config();d=copy.deepcopy(b);d['Id']='sha256:'+'3'*64;d['RootFS']['Layers'].append('sha256:'+'4'*64)
        verify_config(b,True);verify_layers(b,d)
        for key,value in [('User','0:0'),('Entrypoint',['/bin/sh']),('Env',['SSL_CERT_FILE=/fixture'])]:
            fail=copy.deepcopy(d);fail['Config'][key]=value
            with self.assertRaises(AssertionError):verify_layers(b,fail)
        fail=copy.deepcopy(d);fail['RootFS']['Layers'][0]='sha256:'+'5'*64
        with self.assertRaises(AssertionError):verify_layers(b,fail)
        with self.assertRaises(AssertionError):verify_layers(b,b)
    def test_exact_app_and_notice(self):
        expected={'licenses':{'NOTICE':'sha256:'+'1'*64}}
        with tempfile.TemporaryDirectory() as d:
            root=pathlib.Path(d);(root/'licenses').mkdir();(root/'app').write_bytes(b'fixture');(root/'licenses'/'NOTICE').write_bytes(b'fixture')
            def digest(p):
                return APP if p.name=='app' else 'sha256:'+'1'*64
            with patch('package_stock_identity.digest_file',side_effect=digest):verify_payload(root,expected)
            with patch('package_stock_identity.digest_file',return_value='sha256:'+'2'*64):
                with self.assertRaises(AssertionError):verify_payload(root,expected)
            with patch('package_stock_identity.digest_file',side_effect=digest):
                (root/'licenses'/'extra').write_bytes(b'fixture')
                with self.assertRaises(AssertionError):verify_payload(root,expected)
if __name__=='__main__':unittest.main()
