#!/usr/bin/env python3
"""Verify revoke after actual tenant delete, no fixtures or DB manually changed."""
from lab_api import *
import ssl
_,tenant=init()
info=read_private('control-evidence.private.json')
time.sleep(6) # exact stock Driver refresh cadence is 5 seconds
try:
    api('POST','/api/v1/command/datas/pub',tenant,
        {'device_id':info['device'],'identify':'stop_charging','value':'{}'})
except RuntimeError:
    pass
else:
    raise AssertionError('unbound device accepted new command')
ctx=ssl.create_default_context(cafile=str(ROOT.parent/'private'/'fixture-ca-image'/'fixture-ca.crt'))
o=urllib.request.build_opener(urllib.request.ProxyHandler({}),NoRedirect(),urllib.request.HTTPSHandler(context=ctx))
with o.open('https://172.31.219.240:8443/fixture/observed',timeout=5) as r:
    assert json.load(r)=={'write_count':1,'manual_slot_blocked':True}
print('PASS post-unbind revoked control; independent fixture write count unchanged',flush=True)
