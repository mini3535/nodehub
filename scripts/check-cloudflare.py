"""Exercise the real pinned cf CLI with a fail-closed in-process HTTP fixture.
No account, real token, public authorization or external API is used.
"""
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import time

ROOT=Path(__file__).resolve().parents[1]
CLI=ROOT/'cloudflare/node_modules/cf/bin/cf'
FIXTURE=r"""
import { appendFileSync } from 'node:fs';
const zid='11111111111111111111111111111111', rid='22222222222222222222222222222222';
const dispatcher={
 dispatch(opts,handler) {
  void (async()=>{
  appendFileSync(process.env.NH_CF_TRACE,JSON.stringify({arrival:String(opts.origin)+opts.path})+'\n');
  let body='',status=200;
  if (opts.body) {
   if(typeof opts.body==='string'||Buffer.isBuffer(opts.body)) body=String(opts.body);
   else {const parts=[];for await(const chunk of opts.body)parts.push(Buffer.from(chunk));body=Buffer.concat(parts).toString();}
  }
  const origin=String(opts.origin), path=opts.path, method=opts.method;
  let result;
  if(origin==='https://dash.cloudflare.com' && path==='/') result={};
  else if(origin==='https://dash.cloudflare.com' && path==='/oauth2/device/auth') {
   const scopes=new URLSearchParams(body).get('scope')?.split(' ').sort();
   if(JSON.stringify(scopes)!==JSON.stringify(['dns_records:edit','offline_access','zone:read'])) throw Error('unexpected permissions '+scopes);
   result={device_code:'fixture-device',user_code:'TEST-CODE',verification_uri:'https://dash.cloudflare.com/oauth2/device',verification_uri_complete:'https://dash.cloudflare.com/oauth2/device?user_code=TEST-CODE',expires_in:300,interval:1};
  } else if(origin==='https://dash.cloudflare.com' && path==='/oauth2/token') {
   const grant=new URLSearchParams(body).get('grant_type');
   if(process.env.NH_CF_REVOKED==='1') {status=400;result={error:'invalid_grant'};}
   else result={access_token:grant==='refresh_token'?'fixture-refreshed':'fixture-access',refresh_token:'fixture-refresh',expires_in:grant==='refresh_token'?3600:1,scope:'zone:read dns_records:edit offline_access'};
   appendFileSync(process.env.NH_CF_TRACE,JSON.stringify({grant})+'\n');
  } else if(origin==='https://api.cloudflare.com' && path.startsWith('/client/v4/zones')) {
   const headers=opts.headers;
   const serialized=Array.isArray(headers)?headers.join(' '):JSON.stringify(headers);
   if(!serialized.includes('fixture-refreshed')&&!serialized.includes('fixture-access')) throw Error('missing refreshed credential');
   if(path.startsWith('/client/v4/zones?')) result={success:true,errors:[],messages:[],result:new URL(path,'https://fixture.invalid').searchParams.get('name')==='example.org'?[{id:zid,name:'example.org',status:'active'}]:[],result_info:{page:1,per_page:50,count:1,total_count:1,total_pages:1}};
   else if(path.startsWith('/client/v4/zones/'+zid+'/dns_records')) {
    const rec={id:rid,type:'TXT',name:'_acme-challenge.panel.example.org',content:'fixture-challenge',ttl:60};
    if(method==='POST') {
     const payload=JSON.parse(body);
     if(payload.type!=='TXT' || payload.name!==rec.name || payload.content!==rec.content) throw Error('invalid TXT request');
     result={success:true,errors:[],result:rec};
    } else if(method==='DELETE') result={success:true,errors:[],result:{id:rid}};
    else result={success:true,errors:[],result:[rec],result_info:{page:1,per_page:100,count:1,total_count:1,total_pages:1}};
   }
  }
  if(!result) throw Error('external network refused '+method+' '+origin+path);
  appendFileSync(process.env.NH_CF_TRACE,JSON.stringify({method,origin,path,status})+'\n');
  queueMicrotask(()=>{
   try {
    if(handler.onResponseStart) {
     const controller={pause(){},resume(){},abort(e){handler.onResponseError(controller,e)}};
     handler.onRequestStart?.(controller,{});
     handler.onResponseStart(controller,status,{'content-type':'application/json'},'OK');
     handler.onResponseData(controller,Buffer.from(JSON.stringify(result)));
     handler.onResponseEnd(controller,{});
    } else {
     handler.onConnect(()=>{});
     handler.onHeaders(status,[Buffer.from('content-type'),Buffer.from('application/json')],()=>{},'OK');
     handler.onData(Buffer.from(JSON.stringify(result)));
     handler.onComplete([]);
    }
   } catch(e) { appendFileSync(process.env.NH_CF_TRACE,'handler failure '+String(e)+'\n'); (handler.onError??handler.onResponseError).call(handler,e); }
  });
  })().catch(e=>{appendFileSync(process.env.NH_CF_TRACE,'dispatch failure '+String(e)+'\n');if(handler.onError)handler.onError(e);else handler.onResponseError({},e)});
  return true;
 },
 close(){return Promise.resolve()},destroy(){return Promise.resolve()}
};
for(const version of [1,2]) Object.defineProperty(globalThis,Symbol.for('undici.globalDispatcher.'+version),{value:dispatcher,writable:false,configurable:false});
"""


def main():
    with tempfile.TemporaryDirectory(prefix='nh-cloudflare-') as temp:
        home=Path(temp);home.chmod(0o700)
        preload=home/'fixture.mjs';preload.write_text(FIXTURE)
        trace=home/'trace.jsonl';trace.touch()
        env={
            'PATH':os.environ['PATH'],'HOME':str(home),'XDG_CONFIG_HOME':str(home/'config'),
            'CI':'1','NO_COLOR':'1','CF_SEND_TELEMETRY':'false','DO_NOT_TRACK':'1',
            'CLOUDFLARE_AUTH_USE_KEYRING':'false','NH_CF_TRACE':str(trace),'WRANGLER_CF_AUTHORIZATION_TOKEN':'fixture-cookie',
        }
        def run(*args,ok=True,**extra):
            try: p=subprocess.run([shutil.which('node'),'--import',str(preload),str(CLI),*args],cwd=home,env={**env,**extra},text=True,capture_output=True,timeout=20)
            except subprocess.TimeoutExpired as e:
                raise AssertionError(str(e.stdout)+str(e.stderr)+trace.read_text()) from e
            if (p.returncode==0)!=ok:
                raise AssertionError(p.stdout+p.stderr+trace.read_text())
            return p
        run('auth','login','--no-browser','--device','--no-use-keyring','--scopes','zone:read','dns_records:edit')
        time.sleep(1.1)
        zones=json.loads(run('zones','list','--name','example.org','--per-page','50').stdout)
        assert zones[0]['name']=='example.org'
        data={'type':'TXT','name':'_acme-challenge.panel.example.org','content':'fixture-challenge','ttl':60}
        zid='11111111111111111111111111111111'
        rec=json.loads(run('dns','records','create','--zone',zid,'--body',json.dumps(data)).stdout)
        assert rec['name']==data['name']
        records=json.loads(run('dns','records','list','--zone',zid,'--name',data['name'],'--type','TXT','--per-page','100').stdout)
        assert records[0]['content']==data['content']
        run('dns','records','delete',rec['id'],'--zone',zid,'--force')
        rows=[json.loads(s) for s in trace.read_text().splitlines()]
        assert sum(r.get('grant')=='refresh_token' for r in rows)==1
        assert any(r.get('grant')=='urn:ietf:params:oauth:grant-type:device_code' for r in rows)
        # Log in again with an immediately-expired fixture grant, then revoke.
        run('auth','login','--force','--no-browser','--device','--no-use-keyring','--scopes','zone:read','dns_records:edit')
        time.sleep(1.1)
        rejected=run('zones','list','--name','example.org',ok=False,NH_CF_REVOKED='1')
        assert 'fixture-refresh' not in rejected.stdout+rejected.stderr
        print('Official cf CLI device login, saved credentials, refresh, TXT creation/list/cleanup and revoked authorization passed without network access.')


if __name__=='__main__': main()
