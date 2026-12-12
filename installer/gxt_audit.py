import struct,zipfile,pathlib,re,collections,hashlib,json
ROOT=pathlib.Path('/mnt/data'); BASE=pathlib.Path(__file__).resolve().parent
U=lambda b,p:struct.unpack_from('<I',b,p)[0]
def key(s):
 h=0
 for c in s.lower().encode('ascii'):
  h=(h+c)&0xffffffff;h=(h+(h<<10))&0xffffffff;h^=h>>6
 h=(h+(h<<3))&0xffffffff;h^=h>>11;return (h+(h<<15))&0xffffffff
def parse(b):
 assert b[:8]==b'\x04\x00\x10\x00TABL'
 ts=list(struct.iter_unpack('<8sI',b[12:12+U(b,8)])); res={}
 for i,(t,p) in enumerate(ts):
  t=t.rstrip(b'\0').decode('ascii'); end=ts[i+1][1] if i+1<len(ts) else len(b); a=p+(8 if t!='MAIN' else 0); assert b[a:a+4]==b'TKEY'; d=a+8+U(b,a+4);assert b[d:d+4]==b'TDAT'; e=d+8+U(b,d+4); assert e<=end
  rows={}
  for j,(o,k) in enumerate(struct.iter_unpack('<II',b[a+8:d])):
   q=d+8+o; assert q<e and o%2==0
   n=q
   while n+2<=e and b[n:n+2]!=b'\0\0':n+=2
   assert n+2<=e and k not in rows
   rows[k]=(j,b[q:n])
  res[t]=(i,p,a,d,e,end,rows)
 return res
def txt(x): return x.decode('utf-16le',errors='replace')
def norm(x):return re.sub(r'[^a-z0-9]','',x.lower())
def english(s): return bool(s.strip()) and all(32<=ord(c)<127 for c in s)
STOCK={'IV':'american.gxt','TLAD':'american(2).gxt','TBoGT':'american(1).gxt'}
PATHS={'IV':'common/text/american.gxt','TLAD':'TLAD/common/text/american.gxt','TBoGT':'TBoGT/common/text/american.gxt'}
if __name__=='__main__':
 z=zipfile.ZipFile(BASE/'payload/fusionfix.zip')
 for game,sp in STOCK.items():
  s=parse((ROOT/sp).read_bytes()); k=parse(z.read('update/'+PATHS[game])); print('\nGAME',game,len(s),len(k)); family={'IV':'M_','TLAD':'E1M_','TBoGT':'E2M_'}[game]
  titlevals=set()
  for i in range(1,201):
   h=key(family+str(i))
   if h in s['MAIN'][-1]:
    a=txt(s['MAIN'][-1][h][1]); b=txt(k['MAIN'][-1][h][1]) if h in k['MAIN'][-1] else 'MISSING'; titlevals.add(norm(a)); print(family+str(i),a,'->',b)
  print('OTHER TITLE MATCHES')
  for t,st in s.items():
   if t not in k:continue
   for h,(_,raw) in st[-1].items():
    if h not in k[t][-1]:continue
    a=txt(raw); b=txt(k[t][-1][h][1]);
    if (norm(a) in titlevals or 'pest control' in a.lower() or '해충 구제' in b) and a!=b and len(a)<120: print(t,hex(h),repr(a),repr(b))
