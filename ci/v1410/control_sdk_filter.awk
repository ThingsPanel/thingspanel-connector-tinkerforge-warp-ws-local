# Adapted from verified P045 T030 stock read-only diagnostic. Run inside isolated candidate
# container; never print raw JSON/string fields, credentials, tokens or IDs.
function die(){exit 2}
function skip(){while(pos<=length(raw)&&substr(raw,pos,1)~/[ \n\r\t]/)pos++}
function str(    c,o,e,i,hex){
 if(substr(raw,pos++,1)!="\"")die();o=""
 while(pos<=length(raw)){
  c=substr(raw,pos++,1);if(c=="\"")return o
  if(c=="\\"){if(pos>length(raw))die();e=substr(raw,pos++,1);if(e=="\""||e=="\\"||e=="/")o=o e;else if(e=="n")o=o "\n";else if(e=="r")o=o "\r";else if(e=="t")o=o "\t";else if(e=="b")o=o "\b";else if(e=="f")o=o "\f";else if(e=="u"){hex=substr(raw,pos,4);if(length(hex)!=4||hex!~/^[0-9a-fA-F]+$/)die();o=o "\\u" hex;pos+=4}else die()}
  else o=o c
 }die()
}
function val(path,depth,    c,key,i,a,z){
 if(depth>20)die();skip();c=substr(raw,pos,1)
 if(c=="{"){typ[path]="object";pos++;skip();if(substr(raw,pos,1)=="}"){pos++;return}while(1){skip();key=str();if(key!~/^[A-Za-z0-9_-]+$/)die();skip();if(substr(raw,pos++,1)!=":")die();a=path "." key;if(a in typ || tolower(a) in keys)die();keys[tolower(a)]=1;val(a,depth+1);skip();z=substr(raw,pos++,1);if(z=="}")return;if(z!=",")die()}}
 else if(c=="["){typ[path]="array";pos++;skip();i=0;if(substr(raw,pos,1)=="]"){pos++;counts[path]=0;return}while(1){a=path "[" (++i) "]";val(a,depth+1);skip();z=substr(raw,pos++,1);if(z=="]"){counts[path]=i;return};if(z!=",")die()}}
 else if(c=="\""){typ[path]="string";v[path]=str()}
 else if(substr(raw,pos,4)=="true"){typ[path]="boolean";v[path]="true";pos+=4}
 else if(substr(raw,pos,5)=="false"){typ[path]="boolean";v[path]="false";pos+=5}
 else if(substr(raw,pos,4)=="null"){typ[path]="null";pos+=4}
 else {i=pos;while(substr(raw,pos,1)~/[-+0-9.eE]/&&pos<=length(raw))pos++;if(i==pos)die();typ[path]="number";v[path]=substr(raw,i,pos-i)}
}
function parse(text,p){raw=text;pos=1;val(p,0);skip();if(pos!=length(raw)+1)die()}
function nested(path,p){if(typ[path]=="string"){parse(v[path],p);if(typ[p]=="object")return p};return "_invalid_"}
function tf(x){return x?"true":"false"}
{if(length(input)+length($0)>1048576)die();input=input $0 "\n"}
END{
 parse(input,"root")
 sdk=(typ["root.data"]=="array"&&(v["root.code"]==0||v["root.code"]==200))
 n=0; parents=0; numbers=0; a=""; d=""
 for(i=1;sdk&&i<=counts["root.data"];i++){
  ax="root.data[" i "]";if(v[ax ".id"]==access)parents++
  for(j=1;j<=counts[ax ".devices"];j++){
   dx=ax ".devices[" j "]";if(v[dx ".device_number"]==number)numbers++
   if(v[dx ".id"]==did){n++;a=ax;d=dx}
  }
 }
 one=(sdk&&n==1&&parents==1&&numbers==1&&counts[a ".devices"]==1)
 ident=(v[a ".id"]==access&&v[a ".tenant_id"]==tenant&&v[d ".id"]==did&&v[d ".device_number"]==number&&v[d ".tenant_id"]==tenant&&v[d ".device_config_id"]==cfg&&v[d ".service_access_id"]==access)
 active=(v[d ".is_enabled"]=="enabled"&&v[d ".activate_flag"]=="active")
 q=nested(d ".voucher","credential");credential=(typ[q ".username"]=="string"&&length(v[q ".username"])>0&&(!(q ".password" in typ)||(typ[q ".password"]=="string"&&v[q ".password"]=="")))
 q=nested(a ".voucher","origin");origin=(v[q ".endpoint"]==endpoint&&v[q ".username"]=="fixture-control"&&typ[q ".password"]=="string"&&length(v[q ".password"])>0&&!(q ".enable_stop_control" in typ)&&typ[q ".interval_seconds"]=="number"&&v[q ".interval_seconds"]==10)
 q=nested(d ".protocol_config","protocol");protocol=(v[q ".remote_id"]==remote&&v[q ".device_number"]==discovery)
 optex=(typ[q ".enable_stop_control"]=="boolean"&&v[q ".enable_stop_control"]==expect)
 print "DIAG CONTROL sdk " label " sdk_list=" tf(sdk) " one_binding=" tf(one) " device_identity=" tf(ident) " active=" tf(active) " credential_present=" tf(credential) " origin_match=" tf(origin) " protocol_identity=" tf(protocol) " optin_expected=" tf(optex)
}
