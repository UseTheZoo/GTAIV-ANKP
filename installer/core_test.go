package main

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestBoth(t *testing.T) {
	for _, mode := range []string{"vanilla", "fusionfix"} {
		t.Run(mode, func(t *testing.T) {
			r := t.TempDir()
			os.WriteFile(filepath.Join(r, "GTAIV.exe"), []byte("fake"), 0644)
			os.MkdirAll(filepath.Join(r, "plugins"), 0755)
			if mode == "fusionfix" {
				os.WriteFile(filepath.Join(r, "plugins", "GTAIV.EFLC.FusionFix.asi"), []byte("test"), 0644)
			}
			p, e := loadPackage(mode)
			if e != nil {
				t.Fatal(e)
			}
			old := filepath.Join(r, filepath.FromSlash(p.Paths[0]))
			os.MkdirAll(filepath.Dir(old), 0755)
			os.WriteFile(old, []byte("original"), 0644)
			log := func(string) {}
			pr := func(int) {}
			if e = install(r, mode, log, pr); e != nil {
				t.Fatal(e)
			}
			for n, b := range p.Files {
				d, e := os.ReadFile(filepath.Join(r, filepath.FromSlash(n)))
				if e != nil || !bytes.Equal(d, b) {
					t.Fatal(n, e)
				}
			}
			if e = install(r, mode, log, pr); e == nil {
				t.Fatal("duplicate accepted")
			}
			if e = uninstall(r, log, pr); e != nil {
				t.Fatal(e)
			}
			d, e := os.ReadFile(old)
			if e != nil || string(d) != "original" {
				t.Fatal("restore", e)
			}
			for _, n := range p.Paths[1:] {
				if exists(filepath.Join(r, filepath.FromSlash(n))) {
					t.Fatal("leftover", n)
				}
			}
		})
	}
}
func TestModified(t *testing.T) {
	r := t.TempDir()
	log := func(string) {}
	pr := func(int) {}
	if e := install(r, "vanilla", log, pr); e != nil {
		t.Fatal(e)
	}
	p, _ := loadPackage("vanilla")
	os.WriteFile(filepath.Join(r, filepath.FromSlash(p.Paths[0])), []byte("changed"), 0644)
	if e := uninstall(r, log, pr); e == nil {
		t.Fatal("overwrote altered file")
	}
	if !exists(recordPath(r)) {
		t.Fatal("record lost")
	}
}
func TestModeMismatch(t *testing.T) {
	r := t.TempDir()
	log := func(string) {}
	pr := func(int) {}
	if e := install(r, "fusionfix", log, pr); e == nil {
		t.Fatal("accepted absent FusionFix")
	}
	if exists(recordPath(r)) {
		t.Fatal("unexpected record")
	}
}
func TestSymlinkProtection(t *testing.T) {
	r := t.TempDir()
	other := t.TempDir()
	if e := os.Symlink(other, filepath.Join(r, "plugins")); e != nil {
		t.Skip(e)
	}
	if _, e := safePath(r, "plugins/KoreanPatch.asi"); e == nil {
		t.Fatal("accepted symlink")
	}
}
func TestBackupProtection(t *testing.T) {
	r := t.TempDir()
	p, _ := loadPackage("vanilla")
	first := p.Paths[0]
	dst := filepath.Join(r, filepath.FromSlash(first))
	os.MkdirAll(filepath.Dir(dst), 0755)
	os.WriteFile(dst, []byte("original"), 0644)
	log := func(string) {}
	pr := func(int) {}
	if e := install(r, "vanilla", log, pr); e != nil {
		t.Fatal(e)
	}
	record, e := readRecord(r)
	if e != nil {
		t.Fatal(e)
	}
	backup := filepath.Join(r, backupFolder, record.Backup, "original", filepath.FromSlash(first))
	os.WriteFile(backup, []byte("tampered"), 0644)
	if e := uninstall(r, log, pr); e == nil {
		t.Fatal("accepted altered backup")
	}
	if h, _ := fileHash(dst); h != p.Hashes[first] {
		t.Fatal("modified installed file")
	}
}

// Legacy fixture is the original 1.3 payload folder supplied for release QA.
// It is optional for subsequent source builds, which do not need the old ZIPs.
func legacyFixture(t *testing.T, mode string) (string, Record, map[string][]byte) {
	t.Helper()
	base := os.Getenv("ANKP_LEGACY_PAYLOAD_DIR")
	if base == "" {
		t.Skip("legacy fixture not supplied")
	}
	z, e := zip.OpenReader(filepath.Join(base, mode+".zip"))
	if e != nil {
		t.Fatal(e)
	}
	defer z.Close()
	r := t.TempDir()
	os.WriteFile(filepath.Join(r, "GTAIV.exe"), []byte("fixture"), 0644)
	if mode == "fusionfix" {
		os.MkdirAll(filepath.Join(r, "plugins"), 0755)
		os.WriteFile(filepath.Join(r, "plugins", "GTAIV.EFLC.FusionFix.asi"), []byte("fixture"), 0644)
	}
	hashes, e := legacyHashes(mode)
	if os.Getenv("ANKP_LEGACY_FIXTURE_VERSION") == "1.4" {
		hashes, e = legacy14Hashes(mode)
	}
	if e != nil {
		t.Fatal(e)
	}
	record := Record{Version: "1.0.0", Mode: mode, Backup: "legacy-test", Created: "fixture", State: "installed"}
	originals := map[string][]byte{}
	for i, f := range z.File {
		if f.Name == "manifest.json" {
			continue
		}
		h, e := f.Open()
		if e != nil {
			t.Fatal(e)
		}
		b, e := io.ReadAll(h)
		h.Close()
		if e != nil {
			t.Fatal(e)
		}
		if digest(b) != hashes[f.Name] {
			t.Fatal("legacy fixture mismatch", f.Name)
		}
		v := Entry{Path: f.Name, After: digest(b), Original: i%2 == 0}
		if v.Original {
			old := []byte("pre-install original " + f.Name)
			originals[f.Name] = old
			v.Before = digest(old)
			if e = atomicWrite(filepath.Join(r, backupFolder, record.Backup, "original", filepath.FromSlash(f.Name)), old); e != nil {
				t.Fatal(e)
			}
		}
		if e = atomicWrite(filepath.Join(r, filepath.FromSlash(f.Name)), b); e != nil {
			t.Fatal(e)
		}
		record.Entries = append(record.Entries, v)
	}
	if e = saveRecord(r, record); e != nil {
		t.Fatal(e)
	}
	return r, record, originals
}
func checkOriginals(t *testing.T, root string, record Record, originals map[string][]byte) {
	t.Helper()
	for _, v := range record.Entries {
		path := filepath.Join(root, filepath.FromSlash(v.Path))
		if b, ok := originals[v.Path]; ok {
			d, e := os.ReadFile(path)
			if e != nil || !bytes.Equal(d, b) {
				t.Fatal("old backup not restored", v.Path, e)
			}
		} else if exists(path) {
			t.Fatal("added file not removed", v.Path)
		}
	}
	if exists(recordPath(root)) {
		t.Fatal("record remains")
	}
}
func TestLegacyUpgrade(t *testing.T) {
	for _, mode := range []string{"vanilla", "fusionfix"} {
		t.Run(mode, func(t *testing.T) {
			root, r, originals := legacyFixture(t, mode)
			if !canUpgrade(root, mode) {
				t.Fatal("upgrade not available")
			}
			l := func(string) {}
			p := func(int) {}
			if e := install(root, mode, l, p); e != nil {
				t.Fatal(e)
			}
			now, e := readRecord(root)
			if e != nil {
				t.Fatal(e)
			}
			if now.Backup != r.Backup || now.Version != version || now.State != "installed" {
				t.Fatal("record not upgraded")
			}
			pack, e := loadPackage(mode)
			if e != nil {
				t.Fatal(e)
			}
			for _, v := range now.Entries {
				b, e := os.ReadFile(filepath.Join(root, filepath.FromSlash(v.Path)))
				if e != nil || digest(b) != pack.Hashes[v.Path] || v.After != pack.Hashes[v.Path] {
					t.Fatal("new file mismatch", v.Path, e)
				}
			}
			if canUpgrade(root, mode) {
				t.Fatal("upgrade still enabled")
			}
			if e = uninstall(root, l, p); e != nil {
				t.Fatal(e)
			}
			checkOriginals(t, root, r, originals)
		})
	}
}
func TestLegacyRemoval(t *testing.T) {
	root, r, originals := legacyFixture(t, "fusionfix")
	if e := uninstall(root, func(string) {}, func(int) {}); e != nil {
		t.Fatal(e)
	}
	checkOriginals(t, root, r, originals)
}
func TestInterruptedUpgradeRecovery(t *testing.T) {
	root, r, originals := legacyFixture(t, "vanilla")
	pkg, e := loadPackage("vanilla")
	if e != nil {
		t.Fatal(e)
	}
	r.State = "upgrading"
	if e = saveRecord(root, r); e != nil {
		t.Fatal(e)
	}
	for _, v := range r.Entries {
		if pkg.Hashes[v.Path] != v.After {
			if e = atomicWrite(filepath.Join(root, filepath.FromSlash(v.Path)), pkg.Files[v.Path]); e != nil {
				t.Fatal(e)
			}
			break
		}
	}
	if e = uninstall(root, func(string) {}, func(int) {}); e != nil {
		t.Fatal(e)
	}
	checkOriginals(t, root, r, originals)
}
func TestLegacyModifiedProtection(t *testing.T) {
	root, r, _ := legacyFixture(t, "vanilla")
	path := filepath.Join(root, filepath.FromSlash(r.Entries[0].Path))
	if e := os.WriteFile(path, []byte("user modification"), 0644); e != nil {
		t.Fatal(e)
	}
	if e := install(root, "vanilla", func(string) {}, func(int) {}); e == nil {
		t.Fatal("changed files accepted")
	}
	b, _ := os.ReadFile(path)
	if string(b) != "user modification" {
		t.Fatal("user modification lost")
	}
	now, e := readRecord(root)
	if e != nil || now.State != "installed" {
		t.Fatal("record altered", e)
	}
}
