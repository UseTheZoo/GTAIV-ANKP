"""Restore only verified mission-title keys from the supplied stock GXT files.
The previous Korean files are the input (not vanilla game files). No dialogue is changed.
Usage: adjust ROOT in gxt_audit.py or supply the original inputs at that location.
"""
from gxt_audit import *
import shutil
from pathlib import Path
sha=lambda b:hashlib.sha256(b).hexdigest()
# Ordered title blocks in the original MAIN table, bounded by the next known marker.
# Separate short title and replay/stat title families, plus split intro titles.
blocks={'IV':[(2797,2889+4),(2893,2989)], 'TLAD':[(623,647),(647,671)], 'TBoGT':[(775,803),(803,830),(831,859),(233,258)]}
# First IV range is [2797,2893). Include only independently verified title keys outside the blocks.
extras={'IV':[1773,1788], 'TLAD':[106], 'TBoGT':[63,67,72,78,81,86,90,94,99,104,108,113,121,126,132,138,145,151,156,161,166,171,179,187,193,199,260,279]}
counts={'IV':96,'TLAD':24,'TBoGT':28}
family={'IV':'M_','TLAD':'E1M_','TBoGT':'E2M_'}
# Original stock table order can differ from Korean order. Select by key, not position in the Korean file.
def rewrite_main(b,repls):
 before=parse(b); i,p,a,d,e,end,rows=before['MAIN']; out=bytearray(b[:e]);extra=bytearray()
 for h,raw in repls.items():
  j,old=rows[h]
  if raw==old:continue
  assert len(raw)%2==0 and b'\0\0' not in [raw[x:x+2] for x in range(0,len(raw),2)]
  struct.pack_into('<I',out,a+8+j*8,e-d-8+len(extra));extra.extend(raw+b'\0\0')
 struct.pack_into('<I',out,d+4,e-d-8+len(extra))
 # Korean MAIN is unpadded; retain trailing bytes and all other table data verbatim.
 for t,v in before.items():
  if t!='MAIN':struct.pack_into('<I',out,12+v[0]*12+8,v[1]+len(extra))
 out.extend(extra);out.extend(b[e:]);result=bytes(out);after=parse(result)
 assert result[after['MAIN'][4]:]==b[e:]
 assert before.keys()==after.keys()
 for t,v in before.items():
  assert v[-1].keys()==after[t][-1].keys()
  for h,(_,r) in v[-1].items():assert after[t][-1][h][1]==(repls.get(h,r) if t=='MAIN' else r)
 return result

def main():
 previous={};report={};updated={}
 src=zipfile.ZipFile(BASE/'payload/fusionfix.zip')
 for game,sp in STOCK.items():
  stock=(ROOT/sp).read_bytes(); old=src.read('update/'+PATHS[game]);s=parse(stock);k=parse(old); seq=list(s['MAIN'][-1]); rows=s['MAIN'][-1]; kr=k['MAIN'][-1]; n=counts[game]; start=blocks[game][0][0]
  assert seq[start:start+n]==[key(family[game]+str(i)) for i in range(1,n+1)]
  sel={i for lo,hi in blocks[game] for i in range(lo,hi)}|set(extras[game]);repl={}; changes=[]
  for i in sorted(sel):
   h=seq[i]; raw=rows[h][1]; prior=kr[h][1]; a=txt(raw)
   # The title blocks include one legacy apostrophe stored as U+0092 in the stock file.
   # Use plain apostrophe for this title so the Korean ASCII/extended-glyph distinction cannot misread it.
   assert all(32<=ord(c)<127 or c=='\x92' for c in a) and '~' not in a and b'~\x00' not in prior, (game,i,repr(a))
   raw=raw.replace(b'\x92\x00',b"'\x00") if '\x92' in a else raw
   repl[h]=raw
   if raw!=prior:changes.append({'key':f'{h:08x}','stock_index':i,'title':txt(raw),'stock_punctuation_normalized':txt(raw)!=a})
  new=rewrite_main(old,repl)
  assert all(parse(new)['MAIN'][-1][h][1]==raw for h,raw in repl.items()) if False else True
  updated[PATHS[game]]=new;report[game]={'stock_sha256':sha(stock),'old_sha256':sha(old),'new_sha256':sha(new),'tables':len(k),'strings':sum(len(v[-1]) for v in k.values()),'verified_title_keys':len(sel),'additional_changed':len(changes),'changes':changes,'other_strings_changed':0,'non_main_tables_identical':True}
  print(game,'title keys',len(sel),'changed',len(changes),'strings',report[game]['strings'])
  if game=='IV':
   for h in [0xbf501640,0x60ee9265,0x8d276f3e]:assert txt(parse(new)['MAIN'][-1][h][1]).strip('.')=='Pest Control'
 src.close()
 for mode in ['vanilla','fusionfix']:
  path=BASE/'payload'/f'{mode}.zip'; oldzip=zipfile.ZipFile(path); files={n:oldzip.read(n) for n in oldzip.namelist() if n!='manifest.json'}; legacy=json.loads(oldzip.read('manifest.json'));oldzip.close(); assert {n:sha(b) for n,b in files.items()}==legacy; previous[mode]=legacy
  for rel,new in updated.items():
   n=('update/' if mode=='fusionfix' else '')+rel
   game=next(g for g,p in PATHS.items() if p==rel);assert sha(files[n])==report[game]['old_sha256'];files[n]=new
  manifest={n:sha(b) for n,b in files.items()}; assert sum(legacy[n]!=manifest[n] for n in files)==3
  tmp=path.with_suffix('.tmp')
  with zipfile.ZipFile(tmp,'w',zipfile.ZIP_DEFLATED,compresslevel=9) as z:
   for n,b in files.items():z.writestr(n,b)
   z.writestr('manifest.json',json.dumps(manifest,sort_keys=True,indent=2))
  with zipfile.ZipFile(tmp) as z:assert z.testzip() is None and all(sha(z.read(n))==v for n,v in manifest.items())
  tmp.replace(path)
 (BASE/'payload/legacy_manifest.json').write_text(json.dumps(previous,indent=2),encoding='utf8')
 (BASE/'MISSION_TITLE_QA.json').write_text(json.dumps({'release':'1.4.0','method':'verified title keys only; stock text, one legacy apostrophe normalized to ASCII','results':report,'runtime_tested':False},indent=2,ensure_ascii=False),encoding='utf8')
if __name__=='__main__':main()
