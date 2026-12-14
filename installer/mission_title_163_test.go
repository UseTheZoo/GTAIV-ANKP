package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestMissionTitle163(t *testing.T) {
	for _, mode := range []string{"vanilla", "fusionfix"} {
		t.Run(mode, func(t *testing.T) {
			base, e := loadBasePackage(mode)
			if e != nil { t.Fatal(e) }
			p, e := loadPackage163(mode)
			if e != nil { t.Fatal(e) }
			changed := 0
			for n, b := range base.Files {
				if !bytes.Equal(b, p.Files[n]) {
					changed++
					if digest(b) != title163OldHash || digest(p.Files[n]) != title163NewHash { t.Fatal("unexpected change", n) }
				}
			}
			if changed != 1 { t.Fatal("expected exactly one changed GXT", changed) }
			p,e=loadPackage(mode)
			if e!=nil{t.Fatal(e)}

			root := t.TempDir()
			if mode == "fusionfix" {
				if e = atomicWrite(filepath.Join(root, "plugins", "GTAIV.EFLC.FusionFix.asi"), []byte("fixture")); e != nil { t.Fatal(e) }
			}
			r := Record{Version:"1.6.2", Mode:mode, Backup:"legacy-162", State:"installed"}
			for _, n := range base.Paths {
				v := Entry{Path:n, After:base.Hashes[n]}
				if base.Hashes[n] == title163OldHash {
					v.Original = true
					original := []byte("original game file")
					v.Before = digest(original)
					if e = atomicWrite(filepath.Join(root, backupFolder, r.Backup, "original", filepath.FromSlash(n)), original); e != nil { t.Fatal(e) }
				}
				if e = atomicWrite(filepath.Join(root, filepath.FromSlash(n)), base.Files[n]); e != nil { t.Fatal(e) }
				r.Entries = append(r.Entries, v)
			}
			if e = saveRecord(root, r); e != nil { t.Fatal(e) }
			if !canUpgrade(root, mode) { t.Fatal("1.6.2 record not accepted") }
			l := func(string){}
			progress := func(int){}
			if e = install(root, mode, l, progress); e != nil { t.Fatal(e) }
			next, e := readRecord(root)
			if e != nil || next.Backup != r.Backup || next.Version != version { t.Fatal("upgrade record", e) }
			for _, n := range p.Paths {
				b,e := os.ReadFile(filepath.Join(root,filepath.FromSlash(n)))
				if e != nil || !bytes.Equal(b,p.Files[n]) { t.Fatal("upgrade mismatch",n,e) }
			}
			if e = uninstall(root,l,progress); e != nil { t.Fatal(e) }
			for _, v := range r.Entries {
				path := filepath.Join(root,filepath.FromSlash(v.Path))
				if v.Original {
					b,e := os.ReadFile(path)
					if e != nil || string(b)!="original game file" { t.Fatal("restore mismatch",e) }
				} else if exists(path) { t.Fatal("leftover",v.Path) }
			}
		})
	}
}
