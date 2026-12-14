package main

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"sort"
	"unicode/utf16"
)

// Exact selected table/key replacements, verified against the supplied stock GXT.
// This does not contain dialogue. The input and output digests bind the changes
// to the already audited 1.6.3 game text files, including custom font encoding.
const title164Data = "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"

type title164Entry struct {
	table string
	key uint32
	title string
}
type title164Spec struct {
	path, before, after string
	count int
}
var title164Specs = []title164Spec{
	{"common/text/american.gxt","eaaded5873b78a7426644cb10ecf1ac6c4428c07145979576af0d47db6d31954","8ce5b261c4ae3675e2d7c70fdcaa0aae48e305d5024ff8a0985b9746995449bd",173},
	{"TLAD/common/text/american.gxt","21c951f48a15272e6fe2ee085faf970bdbef4cee442ae3fff1567fb51f7d542d","55216c712de3ee0b7579b1862dc4fd49c014eecb49bfbd08aead0a84f3e88fb4",71},
	{"TBoGT/common/text/american.gxt","f35685f2e9731e4c72b1be4d2b08e8e974a20a903dc23ebf13e126a628ba36e1","548d62afee8c3e89f51b6e2325f1a28e6f69f9b3df8d47f7e79c1e2b32aa73cf",34},
}

func readTitle164Entries() ([][]title164Entry,error) {
	compressed,e:=base64.StdEncoding.DecodeString(title164Data)
	if e!=nil{return nil,e}
	z,e:=zlib.NewReader(bytes.NewReader(compressed))
	if e!=nil{return nil,e}
	defer z.Close()
	data,e:=io.ReadAll(io.LimitReader(z,65537))
	if e!=nil{return nil,e}
	if len(data)>65536{return nil,fmt.Errorf("title manifest too large")}
	var groups [][]title164Entry
	for _,spec:=range title164Specs {
		if len(data)<2{return nil,io.ErrUnexpectedEOF}
		n:=int(binary.LittleEndian.Uint16(data));data=data[2:]
		if n!=spec.count{return nil,fmt.Errorf("title manifest count mismatch")}
		var group []title164Entry
		for i:=0;i<n;i++{
			if len(data)<13{return nil,io.ErrUnexpectedEOF}
			sz:=int(data[12])
			if sz==0||len(data)<13+sz{return nil,io.ErrUnexpectedEOF}
			group=append(group,title164Entry{string(bytes.TrimRight(data[:8],"\x00")),binary.LittleEndian.Uint32(data[8:]),string(data[13:13+sz])})
			data=data[13+sz:]
		}
		groups=append(groups,group)
	}
	if len(data)!=0{return nil,fmt.Errorf("trailing title manifest data")}
	return groups,nil
}

type title164Edit struct {pos, old int; data []byte}
func rewriteTitle164(b []byte, entries []title164Entry)([]byte,error){
	if len(b)<12||!bytes.Equal(b[:8],[]byte{4,0,16,0,'T','A','B','L'}){return nil,fmt.Errorf("unexpected GXT header")}
	u:=func(i int)int{return int(binary.LittleEndian.Uint32(b[i:i+4]))}
	var edits []title164Edit
	put:=func(pos,v int){d:=make([]byte,4);binary.LittleEndian.PutUint32(d,uint32(v));edits=append(edits,title164Edit{pos,4,d})}
	tableBytes:=u(8)
	if tableBytes%12!=0||tableBytes<12||tableBytes>len(b)-12{return nil,fmt.Errorf("GXT table bounds")}
	added,changed:=0,0
	for i:=0;i<tableBytes/12;i++{
		off:=12+i*12
		table:=string(bytes.TrimRight(b[off:off+8],"\x00"))
		start:=u(off+8)
		if start<12+tableBytes||start>len(b)-8{return nil,fmt.Errorf("GXT table offset")}
		if added!=0{put(off+8,start+added)}
		a:=start
		if table!="MAIN"{a+=8}
		if a>len(b)-8||string(b[a:a+4])!="TKEY"{return nil,fmt.Errorf("GXT TKEY")}
		keyBytes:=u(a+4)
		if keyBytes%8!=0||keyBytes>len(b)-a-16{return nil,fmt.Errorf("GXT key bounds")}
		d:=a+8+keyBytes
		if string(b[d:d+4])!="TDAT"{return nil,fmt.Errorf("GXT TDAT")}
		size:=u(d+4)
		if size>len(b)-d-8{return nil,fmt.Errorf("GXT data bounds")}
		end:=d+8+size
		var extra []byte
		for _,entry:=range entries{
			if entry.table!=table{continue}
			found:=-1
			for pos:=a+8;pos<d;pos+=8{
				if uint32(u(pos+4))==entry.key{if found!=-1{return nil,fmt.Errorf("duplicate GXT key")};found=pos}
			}
			if found<0{return nil,fmt.Errorf("missing title key %s %08x",table,entry.key)}
			put(found,size+len(extra))
			for _,c:=range utf16.Encode([]rune(entry.title)){
				extra=append(extra,byte(c),byte(c>>8))
			}
			extra=append(extra,0,0)
			changed++
		}
		if len(extra)>0{put(d+4,size+len(extra));edits=append(edits,title164Edit{end,0,extra});added+=len(extra)}
	}
	if changed!=len(entries){return nil,fmt.Errorf("missing title table")}
	sort.SliceStable(edits,func(i,j int)bool{return edits[i].pos<edits[j].pos})
	out:=make([]byte,0,len(b)+added)
	cursor:=0
	for _,e:=range edits{
		if e.pos<cursor||e.pos+e.old>len(b){return nil,fmt.Errorf("overlapping title edit")}
		out=append(out,b[cursor:e.pos]...);out=append(out,e.data...);cursor=e.pos+e.old
	}
	return append(out,b[cursor:]...),nil
}

func applyMissionTitles164(mode string,p Package)(Package,error){
	groups,e:=readTitle164Entries()
	if e!=nil{return p,e}
	for i,s:=range title164Specs{
		path:=s.path
		if mode=="fusionfix"{path="update/"+path}
		old:=p.Files[path]
		if p.Hashes[path]!=s.before||digest(old)!=s.before{return p,fmt.Errorf("1.6.4 GXT 원본 해시 불일치: %s",path)}
		out,e:=rewriteTitle164(old,groups[i])
		if e!=nil{return p,e}
		if digest(out)!=s.after{return p,fmt.Errorf("1.6.4 GXT 결과 해시 불일치: %s",path)}
		p.Files[path]=out;p.Hashes[path]=s.after
	}
	return p,nil
}
