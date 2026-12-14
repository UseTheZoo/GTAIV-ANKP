package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestMissionTitles164(t *testing.T){
	for _,mode:=range []string{"vanilla","fusionfix"}{
		t.Run(mode,func(t *testing.T){
			old,e:=loadPackage163(mode);if e!=nil{t.Fatal(e)}
			p,e:=loadPackage(mode);if e!=nil{t.Fatal(e)}
			changed:=0
			for n,b:=range old.Files{if !bytes.Equal(b,p.Files[n]){changed++}}
			if changed!=3{t.Fatal("expected 3 changed GXT files",changed)}
			for _,s:=range title164Specs{
				n:=s.path;if mode=="fusionfix"{n="update/"+n}
				if digest(p.Files[n])!=s.after{t.Fatal("title output mismatch",n)}
			}
			root:=t.TempDir()
			if mode=="fusionfix"{if e=atomicWrite(filepath.Join(root,"plugins","GTAIV.EFLC.FusionFix.asi"),[]byte("fixture"));e!=nil{t.Fatal(e)}}
			r:=Record{Version:"1.6.3",Mode:mode,Backup:"legacy-163",State:"installed"}
			for _,n:=range old.Paths{
				v:=Entry{Path:n,After:old.Hashes[n]}
				if old.Hashes[n]!=p.Hashes[n]{
					v.Original=true;original:=[]byte("original "+n);v.Before=digest(original)
					if e=atomicWrite(filepath.Join(root,backupFolder,r.Backup,"original",filepath.FromSlash(n)),original);e!=nil{t.Fatal(e)}
				}
				if e=atomicWrite(filepath.Join(root,filepath.FromSlash(n)),old.Files[n]);e!=nil{t.Fatal(e)}
				r.Entries=append(r.Entries,v)
			}
			if e=saveRecord(root,r);e!=nil{t.Fatal(e)}
			if !canUpgrade(root,mode){t.Fatal("1.6.3 upgrade not accepted")}
			log:=func(string){};progress:=func(int){}
			if e=install(root,mode,log,progress);e!=nil{t.Fatal(e)}
			next,e:=readRecord(root);if e!=nil||next.Backup!=r.Backup||next.Version!=version{t.Fatal("upgrade record",e)}
			for _,n:=range p.Paths{b,e:=os.ReadFile(filepath.Join(root,filepath.FromSlash(n)));if e!=nil||!bytes.Equal(b,p.Files[n]){t.Fatal("upgrade mismatch",n,e)}}
			if e=uninstall(root,log,progress);e!=nil{t.Fatal(e)}
			for _,v:=range r.Entries{
				n:=filepath.Join(root,filepath.FromSlash(v.Path))
				if v.Original{b,e:=os.ReadFile(n);if e!=nil||digest(b)!=v.Before{t.Fatal("restore mismatch",n,e)}}else if exists(n){t.Fatal("leftover",n)}
			}
		})
	}
}
