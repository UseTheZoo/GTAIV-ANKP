from pathlib import Path
import struct
P=Path(__file__).resolve().parent

def align(n):return (n+3)&~3
def z(s):return (s+'\0').encode('utf-16le')
def pad(b):return b+b'\0'*(-len(b)%4)
def block(key,value=b'',typ=0,children=(),vl=None):
    head=pad(struct.pack('<HHH',0, (len(value)//2 if typ else len(value)) if vl is None else vl,typ)+z(key))
    b=pad(head+value)
    for child in children:b=pad(b+child)
    return struct.pack('<H',len(b))+b[2:]
values={'CompanyName':'usezoo','FileDescription':'GTA IV 한국어 패치 통합 설치 프로그램','FileVersion':'1.6.4.0','InternalName':'GTAIV_ANKP_Setup','LegalCopyright':'Copyright © 2026 usezoo (installer and ANKP modifications). Original rights belong to their respective owners.','OriginalFilename':'GTAIV_ANKP_Setup_1.6.4.exe','ProductName':'GTA IV All New Korean Patch (ANKP)','ProductVersion':'1.6.4','Comments':'Unofficial community patch installer | https://github.com/UseTheZoo','LegalTrademarks':'Grand Theft Auto and Rockstar trademarks belong to their respective owners.'}
fixed=struct.pack('<13I',0xfeef04bd,0x10000,0x10006,0x40000,0x10006,0x40000,0x3f,0,0x40004,1,0,0,0)
ver=block('VS_VERSION_INFO',fixed,children=[block('StringFileInfo',typ=1,children=[block('041204b0',typ=1,children=[block(k,z(v),1) for k,v in values.items()])]),block('VarFileInfo',typ=1,children=[block('Translation',struct.pack('<HH',0x412,1200))])])
(P/'art/version.bin').write_bytes(ver)
# Build PE resource hierarchy and RVA relocations. No external dependencies.
res={3:{i:{1033:P/f'art/icon{i}.bin'} for i in range(1,8)},14:{1:{1033:P/'art/group.bin'}},16:{1:{1042:P/'art/version.bin'}}}
buf=bytearray(); entries=[]; leaves=[]
def alloc(n):
    o=len(buf);buf.extend(b'\0'*n);return o
def directory(tree):
    o=alloc(16+8*len(tree));struct.pack_into('<HH',buf,o+12,0,len(tree))
    for i,(key,child) in enumerate(sorted(tree.items())):
        if isinstance(child,dict):v=directory(child)|0x80000000
        else:v=alloc(16);leaves.append((v,child))
        struct.pack_into('<II',buf,o+16+i*8,key,v)
    return o
directory(res)
for loc,path in leaves:
    data=path.read_bytes();off=align(len(buf));buf.extend(b'\0'*(off-len(buf)));buf.extend(data);struct.pack_into('<IIII',buf,loc,0,len(data),0,0);entries.append((loc,off))
# Emit COFF relocation at each data entry RVA.
lines=['.section .rsrc,"dr"','.balign 4','root:']; cur=0
for loc,off in sorted(entries):
    for i in range(cur,loc,32):lines.append('.byte '+','.join(map(str,buf[i:min(i+32,loc)])))
    lines.append(f'.rva root + {off}');cur=loc+4
for i in range(cur,len(buf),32):lines.append('.byte '+','.join(map(str,buf[i:i+32])))
(P/'icon_resource.s.txt').write_text('\n'.join(lines)+'\n')
