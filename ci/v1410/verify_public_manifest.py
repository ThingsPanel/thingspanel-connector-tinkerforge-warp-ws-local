"""Anonymous GHCR index and both child digest verification, no credential output."""
import hashlib, json, urllib.parse, urllib.request

repo = 'thingspanel/thingspanel-connector-tinkerforge-warp-ws-local'
index_pin = 'sha256:cea39954aac65b2f061919f33aa84a6eca8b700c882a7a22eb7000f8bfcc0a64'
expected = {
    'amd64': ('sha256:2f4ffb14008924b7c6fe092704d32c0c5e27256076e14ae23c67dc52dfac91f2','sha256:621a73c25558c76a9a36e5b094ee0af8fbc8735d987435ccfde061e003c24dd6'),
    'arm64': ('sha256:fd4878cb1149a3b1bd240ce6b90ddf7176e2fbd268d912168e82459f3fec21cb','sha256:1bba0cee2e2ab8afe6e04e5990a1ff8519f0980d1626119fa62518b480d6f5cc'),
}
class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self,*args,**kwargs):
        raise ValueError('unexpected registry redirect')
opener=urllib.request.build_opener(NoRedirect)
query=urllib.parse.urlencode({'service':'ghcr.io','scope':'repository:'+repo+':pull'})
with opener.open('https://ghcr.io/token?'+query,timeout=30) as response:
    token=json.load(response)['token']
def manifest(digest):
    request=urllib.request.Request(f'https://ghcr.io/v2/{repo}/manifests/{digest}',headers={
        'Authorization':'Bearer '+token,
        'Accept': 'application/vnd.oci.image.index.v1+json, application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.docker.distribution.manifest.v2+json',
    })
    with opener.open(request,timeout=30) as response: content=response.read()
    assert 'sha256:'+hashlib.sha256(content).hexdigest()==digest
    return json.loads(content)
index=manifest(index_pin)
for arch,(child,config) in expected.items():
    match=[m for m in index['manifests'] if m.get('platform',{}).get('architecture')==arch and m.get('platform',{}).get('os')=='linux']
    assert len(match)==1 and match[0]['digest']==child
    assert manifest(child)['config']['digest']==config
    print('PASS public linux/'+arch+' child manifest and config pin')
