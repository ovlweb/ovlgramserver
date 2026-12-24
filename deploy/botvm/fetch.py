import os,re,subprocess,concurrent.futures as futures,zlib,tarfile,io,hashlib,base64
from pathlib import Path
pkgs={}; providers={}
for b in Path('index').read_text().strip().split('\n\n'):
 d={line[:1]:line[2:] for line in b.splitlines()}
 pkgs[d["P"]]=d
 for lib in d.get('p','').split(): providers[lib.split('=')[0]]=d['P']
def resolve(name,seen):
 if name in seen:return
 seen.add(name)
 for dep in pkgs[name].get('D','').split():
  if dep.startswith('so:'):resolve(providers[dep.split('=')[0]],seen)
def fetch(n):
 d=pkgs[n];f=n+'-'+d['V']+'.apk'
 if not Path(f).exists():subprocess.run(['curl','-fsSL','--retry','2','https://dl-cdn.alpinelinux.org/alpine/v3.23/main/aarch64/'+f,'-o',f],check=True)
 data=Path(f).read_bytes()
 for _ in range(2):
  obj=zlib.decompressobj(31);plain=obj.decompress(data);chunk=data[:len(data)-len(obj.unused_data)];data=obj.unused_data
 assert base64.b64encode(hashlib.sha1(chunk).digest()).decode()==d['C'][2:],n
 info=tarfile.open(fileobj=io.BytesIO(plain)).extractfile('.PKGINFO').read().decode()
 assert hashlib.sha256(data).hexdigest() in info
 return f
seen=set()
for name in ['python3','nodejs','icu-data-en']:resolve(name,seen)
print(sorted(seen),flush=True)
with futures.ThreadPoolExecutor(5) as p:Path("packages").write_text('\n'.join(p.map(fetch,sorted(seen))))
