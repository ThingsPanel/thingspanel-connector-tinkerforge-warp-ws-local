import hashlib,json,pathlib,struct,tempfile,unittest
from unittest.mock import patch
from verify_candidate import ARCHES,DEPS,MODULE,digest_file,index_children,expected_license_map,verify_raw_digest,verify_module_info,verify_child

def mock_info(arch):
    return '/app: go1.22.12\n\tpath\t'+MODULE+'\n'+'\n'.join('\tdep\t'+k+'\t'+v+'\th1:fixture' for k,v in DEPS.items())+'\n\tbuild\tCGO_ENABLED=0\n\tbuild\tGOOS=linux\n\tbuild\tGOARCH='+arch+'\n'
def raw_json(p,obj):
    b=json.dumps(obj,separators=(',',':')).encode();p.write_bytes(b+b'\n')
    return 'sha256:'+hashlib.sha256(b).hexdigest()
class TestCandidate(unittest.TestCase):
    def test_index(self):
        a={'schemaVersion':2,'manifests':[{'digest':'sha256:'+'1'*64,'size':100,'platform':{'os':'linux','architecture':'amd64'}},{'digest':'sha256:'+'2'*64,'size':100,'platform':{'os':'linux','architecture':'arm64','variant':'v8'}}]}
        self.assertEqual(set(index_children(a)),set(ARCHES))
        a['manifests'][1]['platform']['architecture']='amd64'
        with self.assertRaises(AssertionError):index_children(a)
    def test_raw(self):
        with tempfile.TemporaryDirectory() as t:
            p=pathlib.Path(t)/'m.json';d=raw_json(p,{'schemaVersion':2})
            verify_raw_digest(p,d)
            with self.assertRaises(AssertionError):verify_raw_digest(p,'sha256:'+'a'*64)
    def test_modules(self):
        self.assertEqual(verify_module_info(mock_info('arm64'),'arm64'),'go1.22.12')
        with self.assertRaises(AssertionError):verify_module_info(mock_info('amd64'),'arm64')
        with self.assertRaises(AssertionError):verify_module_info(mock_info('arm64').replace('go1.22.12','go1.22.11'),'arm64')
        with self.assertRaises(AssertionError):verify_module_info(mock_info('arm64').replace('v1.1.0','v1.1.1'),'arm64')
    def test_child(self):
        with tempfile.TemporaryDirectory() as t:
            root=pathlib.Path(t);s=root/'source';e=root/'amd64';(s/'licenses').mkdir(parents=True);(e/'licenses'/'first-party').mkdir(parents=True)
            for n in ('LICENSE','LICENSE_SCOPE.md','NOTICE'):
                (s/n).write_text(n);(e/'licenses'/'first-party'/n).write_text(n)
            for n in ('LICENSE','PATENTS'):
                (s/'licenses'/f'go-stdlib-{n}.txt').write_text('historical '+n)
                (e/'licenses'/f'go-stdlib-{n}.txt').write_text('historical '+n)
                (s/'licenses'/f'go1.22.12-{n}.txt').write_text(n)
                (e/'licenses'/f'go1.22.12-{n}.txt').write_text(n)
                (e/'licenses'/f'go-build-toolchain-{n}.txt').write_text(n)
            config='sha256:'+'f'*64
            child=raw_json(e/'manifest.json',{'schemaVersion':2,'config':{'digest':config}})
            inspect=[{'Id':config,'Os':'linux','Architecture':'amd64','Config':{'User':'65534:65534','Entrypoint':['/app'],'Env':[]}}]
            (e/'inspect.json').write_text(json.dumps(inspect))
            header=b'\x7fELF\x02\x01'+bytes(12)+struct.pack('<H',62)
            (e/'app').write_bytes(header);(e/'rootfs-paths.txt').write_text('app\nlicenses/LICENSE\n')
            with patch('verify_candidate.subprocess.check_output',return_value=mock_info('amd64')):
                self.assertEqual(verify_child('amd64',child,e,s)['config_digest'],config)
                (e/'licenses'/'go-build-toolchain-LICENSE.txt').write_text('historical LICENSE')
                with self.assertRaises(AssertionError):verify_child('amd64',child,e,s)
                (e/'licenses'/'go-build-toolchain-LICENSE.txt').write_text('LICENSE')
                (e/'licenses'/'first-party'/'NOTICE').write_text('bad')
                with self.assertRaises(AssertionError):verify_child('amd64',child,e,s)
                (e/'licenses'/'first-party'/'NOTICE').write_text('NOTICE')
                (e/'rootfs-paths.txt').write_text('usr/local/share/ca-certificates/tp819-fixture.crt\n')
                with self.assertRaises(AssertionError):verify_child('amd64',child,e,s)
if __name__=='__main__':unittest.main()
