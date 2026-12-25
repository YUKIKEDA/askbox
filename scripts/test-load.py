import tempfile,json,subprocess,time,concurrent.futures,os,threading
from pathlib import Path
from urllib.request import Request,build_opener,ProxyHandler
with tempfile.TemporaryDirectory(dir='dist') as td:
 root=Path(td).resolve()
 folders=[]
 for i in range(25):
  folder=root/f"project-{i}";folder.mkdir()
  (folder/'help.md').write_text("E102 請求書を確認する",encoding='utf8')
  folders.append(dict(folder=True,name=f"src{i}",directory=str(folder)))
 cfg=dict(data=str(root/'data'),listen='127.0.0.1:0',sources=folders,workers=2)
 path=root/'sample.yaml';path.write_text(json.dumps(cfg))
 p=subprocess.Popen([os.environ.get('ASKBOX_E2E_BINARY','dist/askbox.exe'),'-config',str(path)],env={k:v for k,v in os.environ.items() if not k.startswith('ASKBOX_')},stdout=subprocess.PIPE,creationflags=subprocess.CREATE_NO_WINDOW)
 try:
  url=p.stdout.readline().decode().strip().split()[-1]
  assert url.startswith("http://127.0.0.1:")
  def monitor():
   return subprocess.run(['pwsh','-NoProfile','-File','scripts/monitor.ps1','-Origin',url,'-Directory',str(root),'-Once'],capture_output=True,text=True)
  m=monitor();print('monitor',m.returncode,m.stdout,m.stderr[:150])
  assert m.returncode==0 and "ready" in m.stdout
  def client(i):
   http=build_opener(ProxyHandler({}))
   with http.open(url+'/api/me',timeout=30) as r:cookie=r.headers['Set-Cookie'].split(';')[0]
   for j in range(4):
    data=json.dumps(dict(body=f"E102 sample {i}-{j}",name=f"test{i}",public=(i%3==0))).encode()
    with http.open(Request(url+'/api/questions',data=data,headers={'Content-Type':'application/json','Cookie':cookie}),timeout=45) as r:assert r.status==200
   return cookie
  with concurrent.futures.ThreadPoolExecutor(24) as pool: clients=list(pool.map(client,range(150)))
  barrier=threading.Barrier(150,timeout=40)
  def check(cookie):
   opener=build_opener(ProxyHandler({}))
   barrier.wait();start=time.perf_counter()
   with opener.open(Request(url+'/api/questions?view=overview',headers={'Cookie':cookie}),timeout=60) as r:
    items=json.load(r);assert len(items) in [200,204] and sum(x['mine'] for x in items)==4
   return round((time.perf_counter()-start)*1000)
  with concurrent.futures.ThreadPoolExecutor(150) as pool: result=sorted(pool.map(check,clients))
  print('test PID',p.pid,flush=True)
  end=time.monotonic()+int(os.environ.get("ASKBOX_LOAD_SECONDS","300"))
  reads=[]
  def repeat(cookie):
   with build_opener(ProxyHandler({})).open(Request(url+'/api/questions?view=overview',headers={'Cookie':cookie}),timeout=20) as r:
    assert sum(x['mine'] for x in json.load(r))==4
  with concurrent.futures.ThreadPoolExecutor(12) as pool:
   while time.monotonic()<end:
    st=time.monotonic()
    list(pool.map(repeat,clients[:12]))
    reads.append(time.monotonic()-st)
    time.sleep(0.75)
  print('read count',12*len(reads),'batch max',max(reads))
  print('150 concurrent reads, 600 questions, 25 folders; p50 p95 max ms',result[74],result[142],result[-1])
 finally:
  p.terminate();p.wait()
 m=monitor();print('offline',m.returncode,m.stdout)
 assert m.returncode==1 and 'unavailable' in m.stdout
