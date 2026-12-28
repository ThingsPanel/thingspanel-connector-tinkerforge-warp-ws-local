"""No raw fixture credentials, payloads or tracebacks; only fixed error categories."""
import pathlib,re,sys
s=pathlib.Path(sys.argv[1]).read_text(errors='replace')
for k,p in [('api-http-status',r'HTTP (\d{3}), code'),('api-result-code',r'returned code ([0-9]{1,8})'),('assertion',r'AssertionError'),('timeout',r'TimeoutError|timed out'),('connection',r'ConnectionRefusedError|connection refused'),('tls',r'certificate verify|SSLError|TLS|x509'),('key',r'KeyError'),('type',r'TypeError')]:
 m=re.search(p,s,re.I)
 if m:
  print('BIND_ERROR_CATEGORY',k,*m.groups())
