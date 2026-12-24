"""Build separate, read-only Python and Node initramfs images in the output directory."""
from pathlib import Path
import zlib,tarfile,struct,sys,gzip,os
dest=Path(sys.argv[1])
kernel=Path('kernel').read_bytes()
if kernel[4:8]==b'zimg':kernel=zlib.decompress(kernel[int.from_bytes(kernel[8:12],'little'):],31)
assert kernel[56:60]==b'ARM\x64'
(dest/'Image').write_bytes(kernel)
exec(Path(__file__).with_name('fetch.py').read_text().split('seen=set()')[0])
for lang,pkg in [('python','python3'),('node','nodejs')]:
 seen=set();resolve(pkg,seen)
 if lang=='node':resolve('icu-data-en',seen)
 added=set()
 def put(name,mode,data=b'',dev=0):
  if name in added:return
  if '/' in name:put(name.rsplit('/',1)[0],0o40755)
  added.add(name)
  head='070701'+''.join('%08x'%x for x in (len(added),mode,0,0,1,0,len(data),0,0,5 if dev else 0,dev,len(name)+1,0))
  item=head.encode()+name.encode()+b'\x00'
  stream.write(item+b'\0'*(-len(item)%4)+data+b'\0'*(-len(data)%4))
 with gzip.open(dest/(lang+'.gz'),'wb',compresslevel=2) as stream:
  for folder in ['proc','tmp','dev','bot']:put(folder,0o40755)
  put('dev/console',0o20600,dev=1)
  put('init',0o100755,Path('init').read_bytes())
  for n in sorted(seen):
   f=fetch(n)
   with tarfile.open(f,ignore_zeros=True) as tf:
    for m in tf:
     if not m.name.startswith(('lib/','usr/lib/','usr/bin/','usr/share/icu/','etc/ssl/')) or '__pycache__' in m.name:continue
     if m.isfile():put(m.name,0o100755,tf.extractfile(m).read())
     elif m.issym():put(m.name,0o120777,m.linkname.encode())
  put('TRAILER!!!',0)
