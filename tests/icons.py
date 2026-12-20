"""Validate linked Windows icon resources against the exported ICO directory."""
import pathlib
import struct
import sys
root=pathlib.Path(sys.argv[1])
exe=(root/'Qingdu.exe').read_bytes()
ico=(root/'Qingdu.ico').read_bytes()
def read(fmt,offset):
    return struct.unpack_from('<'+fmt,exe,offset)
pe,=read('I',60)
assert exe[pe:pe+4]==b'PE\0\0'
count,=read('H',pe+6)
optional,=read('H',pe+20)
rva,size=read('II',pe+24+112+16)
for i in range(count):
    name,extent,va,_,start=read('8sIIII',pe+24+optional+40*i)
    if name.startswith(b'.rsrc'):
        break
else:
    raise AssertionError('missing PE resources')
assert va==rva and size==extent
def children(offset):
    n,=read('H',start+offset+14)
    return dict(read('II',start+offset+16+8*i) for i in range(n))
def payload(kind,resource):
    d=children(0)[kind]&0x7fffffff
    lang=children(d)[resource]&0x7fffffff
    addr,n=read('II',start+children(lang)[0])
    assert va<=addr and addr+n<=va+extent
    return exe[start+addr-va:start+addr-va+n]
group=payload(14,1)
assert group[:6]==ico[:6]
assert b'PerMonitorV2' in payload(24,1)
sizes=set()
for i in range(struct.unpack_from('<H',group,4)[0]):
    dim,_,_,_,_,_,length,offset=struct.unpack_from('<BBBBHHII',ico,6+i*16)
    blob=payload(3,i+1)
    assert group[6+i*14:18+i*14]==ico[6+i*16:18+i*16]
    assert blob.startswith(b'\x89PNG') and blob==ico[offset:offset+length]
    n = dim or 256
    assert struct.unpack_from('>II',blob,16)==(n,n)
    assert struct.unpack_from('<H',group,18+i*14)[0] == i+1
    sizes.add(n)
assert {16,20,24,28,30,32,36,40,42,48,56,60,64,72,80,96,128,256} <= sizes
print('Verified DPI manifest and icon sizes:',sorted(sizes))
