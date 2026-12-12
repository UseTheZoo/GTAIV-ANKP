from gxt_audit import *
from patch_titles import rewrite_main
sha=lambda b:hashlib.sha256(b).hexdigest()
keys={0x5b52d1de:'LOADING...',0x9b4efb51:'Starting a New Game...',0x6ec575c6:'Loading -',0x91e7c6e6:'Loading'}
old=(BASE/'payload/fusionfix.zip'); z=zipfile.ZipFile(old); report={}; updated={}; prev={}
for game,sp in STOCK.items():
 s=parse((ROOT/sp).read_bytes()); old=z.read('update/'+PATHS[game]); k=parse(old); repl={}
 for h,a in keys.items():
  if h in s['MAIN'][-1] and h in k['MAIN'][-1]:
   raw=s['MAIN'][-1][h][1]; assert txt(raw)==a; repl[h]=raw
 new=rewrite_main(old,repl) if repl else old; updated[PATHS[game]]=new
 report[game]={'strings':sum(len(v[-1]) for v in k.values()),'changes':[{'key':hex(h),'stock':txt(raw)} for h,raw in repl.items() if k['MAIN'][-1][h][1]!=raw],'other_changes':0,'old_sha256':sha(old),'new_sha256':sha(new)}
z.close()
for mode in ['vanilla','fusionfix']:
 p=BASE/'payload'/f'{mode}.zip'
 with zipfile.ZipFile(p) as z:
  files={n:z.read(n) for n in z.namelist() if n!='manifest.json'}; prev[mode]=json.loads(z.read('manifest.json'))
 assert {n:sha(b) for n,b in files.items()}==prev[mode]
 for rel,new in updated.items():
  n=('update/' if mode=='fusionfix' else '')+rel; game=next(g for g,v in PATHS.items() if v==rel); assert sha(files[n])==report[game]['old_sha256'];files[n]=new
 manifest={n:sha(b) for n,b in files.items()}; print(mode, [n for n in files if manifest[n]!=prev[mode][n]])
 tmp=p.with_suffix('.tmp')
 with zipfile.ZipFile(tmp,'w',zipfile.ZIP_DEFLATED,compresslevel=9) as z:
  for n,b in files.items():z.writestr(n,b)
  z.writestr('manifest.json',json.dumps(manifest,sort_keys=True,indent=2))
 with zipfile.ZipFile(tmp) as z: assert z.testzip() is None and all(sha(z.read(n))==h for n,h in manifest.items())
 tmp.replace(p)
(BASE/'payload/legacy_14_manifest.json').write_text(json.dumps(prev,indent=2))
(BASE/'LOADING_QA.json').write_text(json.dumps(report,indent=2)); print(report)
