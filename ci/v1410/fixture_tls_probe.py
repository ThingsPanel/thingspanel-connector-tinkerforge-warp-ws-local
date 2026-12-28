"""Independently prove synthetic TLS certificate and fixture GET challenge; no writes."""
import ssl,urllib.request,urllib.error,json,hashlib,os,pathlib
root=pathlib.Path(os.environ['TP819_LAB_DIR']).parent/'private'/'fixture-ca-image'/'fixture-ca.crt'
base='https://172.31.219.240:8443'
ctx=ssl.create_default_context(cafile=str(root))
o=urllib.request.build_opener(urllib.request.ProxyHandler({}),urllib.request.HTTPSHandler(context=ctx))
def get(path,auth=None):
 h={}
 if auth:h['Authorization']=auth
 return o.open(urllib.request.Request(base+path,headers=h),timeout=5)
hashstr=lambda x:hashlib.sha256(x.encode()).hexdigest()
for path in ('/info/name','/info/features','/evse/slots'):
 try:get(path)
 except urllib.error.HTTPError as e:
  assert e.code==401 and 'SHA-256' in e.headers.get('WWW-Authenticate','')
 else:raise AssertionError('fixture did not require digest authentication')
 nonce='fixture-run-only';nc='00000001';cnonce='independent-fixture-probe'
 sig=hashstr(hashstr('fixture-control:warp-fixture:fixture-only-not-real')+':'+nonce+':'+nc+':'+cnonce+':auth:'+hashstr('GET:'+path))
 auth=f'Digest username="fixture-control", realm="warp-fixture", nonce="{nonce}", uri="{path}", response="{sig}", algorithm=SHA-256, qop=auth, nc={nc}, cnonce="{cnonce}"'
 with get(path,auth) as r:
  d=json.load(r)
  if path=='/info/name':assert d['uid']=='TP819-P059-WARP4' and d['type']=='warp4'
  elif path=='/info/features':assert 'meters' in d
  else:assert d[4]=={'active':True,'max_current':32000}
with get('/fixture/observed') as r:assert json.load(r)=={'write_count':0,'manual_slot_blocked':False,'post_write_readbacks':0,'control_attempts':0}
