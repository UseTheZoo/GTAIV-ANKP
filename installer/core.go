package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

//go:embed payload/*.zip payload/legacy_manifest.json payload/legacy_14_manifest.json
var payload embed.FS

const gameHash = "08759a5516f9837920ea504436236bbab89d0826a8e4d04ff106345177b5345d"
const backupFolder = "_SelectiveKR_Backup"
const version = "1.6.4"

type Entry struct {
	Path     string `json:"path"`
	Original bool   `json:"original"`
	Before   string `json:"before,omitempty"`
	After    string `json:"after"`
}
type Record struct {
	Version string  `json:"version"`
	Mode    string  `json:"mode"`
	Backup  string  `json:"backup"`
	Created string  `json:"created"`
	Entries []Entry `json:"entries"`
	State   string  `json:"state"`
}
type Package struct {
	Files  map[string][]byte
	Hashes map[string]string
	Paths  []string
}

func digest(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func fileHash(p string) (string, error) {
	f, e := os.Open(p)
	if e != nil {
		return "", e
	}
	defer f.Close()
	h := sha256.New()
	_, e = io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil)), e
}
func validRel(s string) bool {
	if s == "" || strings.ContainsAny(s, "\\:\x00") || strings.HasPrefix(s, "/") {
		return false
	}
	for _, v := range strings.Split(s, "/") {
		if v == "" || v == "." || v == ".." || strings.HasSuffix(v, ".") || strings.HasSuffix(v, " ") {
			return false
		}
	}
	return true
}
func loadPackage(mode string) (Package, error) {
	p, e := loadPackage163(mode)
	if e != nil {
		return p, e
	}
	return applyMissionTitles164(mode, p)
}

func loadPackage163(mode string) (Package, error) {
	p, e := loadBasePackage(mode)
	if e != nil {
		return p, e
	}
	return applyMissionTitle163(mode, p)
}

// The embedded archives remain the verified 1.5–1.6.2 payloads.
func loadBasePackage(mode string) (Package, error) {
	var p Package
	p.Files = map[string][]byte{}
	if mode != "vanilla" && mode != "fusionfix" {
		return p, errors.New("알 수 없는 설치 유형")
	}
	b, e := payload.ReadFile("payload/" + mode + ".zip")
	if e != nil {
		return p, e
	}
	z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if e != nil {
		return p, e
	}
	for _, f := range z.File {
		if !validRel(f.Name) || f.UncompressedSize64 > 40<<20 || f.Mode()&os.ModeSymlink != 0 {
			return p, errors.New("잘못된 압축 파일 경로")
		}
		r, e := f.Open()
		if e != nil {
			return p, e
		}
		d, e := io.ReadAll(io.LimitReader(r, 40<<20))
		r.Close()
		if e != nil {
			return p, e
		}
		if f.Name == "manifest.json" {
			if e = json.Unmarshal(d, &p.Hashes); e != nil {
				return p, e
			}
			continue
		}
		if _, ok := p.Files[f.Name]; ok {
			return p, errors.New("중복 파일")
		}
		p.Files[f.Name] = d
		p.Paths = append(p.Paths, f.Name)
	}
	if len(p.Files) != 14 || len(p.Hashes) != 14 {
		return p, errors.New("설치 파일 개수 오류")
	}
	for n, d := range p.Files {
		if p.Hashes[n] != digest(d) {
			return p, fmt.Errorf("해시 불일치: %s", n)
		}
	}
	sort.Strings(p.Paths)
	return p, nil
}
func isFile(p string) bool { s, e := os.Stat(p); return e == nil && s.Mode().IsRegular() }
func exists(p string) bool { _, e := os.Lstat(p); return e == nil }
func gameRoot(p string) (string, error) {
	p = strings.Trim(strings.TrimSpace(p), "\"")
	if p == "" {
		return "", errors.New("게임 폴더를 선택하세요.")
	}
	p, e := filepath.Abs(p)
	if e != nil {
		return "", e
	}
	if !isFile(filepath.Join(p, "GTAIV.exe")) {
		q := filepath.Join(p, "GTAIV")
		if isFile(filepath.Join(q, "GTAIV.exe")) {
			p = q
		} else {
			return "", errors.New("GTAIV.exe가 있는 폴더를 선택하세요.")
		}
	}
	return p, nil
}
func fusionPresent(root string) bool {
	for _, p := range []string{"plugins/GTAIV.EFLC.FusionFix.asi", "GTAIV.EFLC.FusionFix.asi"} {
		if isFile(filepath.Join(root, filepath.FromSlash(p))) {
			return true
		}
	}
	return false
}
func safePath(root, rel string) (string, error) {
	if !validRel(rel) {
		return "", errors.New("잘못된 상대 경로")
	}
	p := root
	for _, part := range strings.Split(rel, "/") {
		p = filepath.Join(p, part)
		s, e := os.Lstat(p)
		if e == nil {
			if s.Mode()&os.ModeSymlink != 0 || isReparse(p) {
				return "", fmt.Errorf("링크/재분석 지점은 사용하지 않습니다: %s", p)
			}
		} else if !os.IsNotExist(e) {
			return "", e
		}
	}
	return p, nil
}
func atomicWrite(p string, b []byte) error {
	if e := os.MkdirAll(filepath.Dir(p), 0755); e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(p), ".selective-*")
	if e != nil {
		return e
	}
	name := f.Name()
	defer os.Remove(name)
	if _, e = f.Write(b); e != nil {
		f.Close()
		return e
	}
	if e = f.Sync(); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return replaceFile(name, p)
}
func recordPath(root string) string { return filepath.Join(root, backupFolder, "current.json") }
func saveRecord(root string, r Record) error {
	b, e := json.MarshalIndent(r, "", "  ")
	if e != nil {
		return e
	}
	p, e := safePath(root, backupFolder+"/current.json")
	if e != nil {
		return e
	}
	return atomicWrite(p, b)
}
func readRecord(root string) (Record, error) {
	var r Record
	p, e := safePath(root, backupFolder+"/current.json")
	if e != nil {
		return r, e
	}
	b, e := os.ReadFile(p)
	if e != nil {
		return r, e
	}
	if e = json.Unmarshal(b, &r); e != nil {
		return r, e
	}
	if r.Mode != "vanilla" && r.Mode != "fusionfix" || !validRel(r.Backup) || strings.Contains(r.Backup, "/") {
		return r, errors.New("손상된 설치 기록")
	}
	pkg, e := loadPackage(r.Mode)
	if e != nil {
		return r, e
	}
	if !recordMatches(r, pkg.Hashes) && !matchesLegacy(r) {
		return r, errors.New("설치 기록 검증 실패")
	}
	return r, nil
}

// An existing 1.0–1.3 record can be verified using its exact, embedded legacy manifest.
func legacyHashes(mode string) (map[string]string, error) {
	b, e := payload.ReadFile("payload/legacy_manifest.json")
	if e != nil {
		return nil, e
	}
	var all map[string]map[string]string
	if e = json.Unmarshal(b, &all); e != nil {
		return nil, e
	}
	if len(all[mode]) != 14 {
		return nil, errors.New("이전 버전 목록 오류")
	}
	return all[mode], nil
}
func legacy14Hashes(mode string) (map[string]string, error) {
	b, e := payload.ReadFile("payload/legacy_14_manifest.json")
	if e != nil {
		return nil, e
	}
	var all map[string]map[string]string
	if e = json.Unmarshal(b, &all); e != nil {
		return nil, e
	}
	if len(all[mode]) != 14 {
		return nil, errors.New("이전 버전 목록 오류")
	}
	return all[mode], nil
}
func validLegacy14File(mode, path, hash string) bool {
	h, e := legacy14Hashes(mode)
	return e == nil && h[path] == hash
}
func matchesLegacy(r Record) bool {
	h, e := legacyHashes(r.Mode)
	if e == nil && recordMatches(r, h) {
		return true
	}
	h, e = legacy14Hashes(r.Mode)
	if e == nil && recordMatches(r, h) {
		return true
	}
	p, e := loadBasePackage(r.Mode)
	if e == nil && recordMatches(r, p.Hashes) {
		return true
	}
	p, e = loadPackage163(r.Mode)
	return e == nil && recordMatches(r, p.Hashes)
}
func recordMatches(r Record, hashes map[string]string) bool {
	if len(r.Entries) != len(hashes) {
		return false
	}
	seen := map[string]bool{}
	for _, v := range r.Entries {
		if seen[v.Path] || hashes[v.Path] == "" || hashes[v.Path] != v.After {
			return false
		}
		seen[v.Path] = true
	}
	return true
}
func canUpgrade(root, mode string) bool {
	r, e := readRecord(root)
	if e != nil || r.State != "installed" || r.Mode != mode {
		return false
	}
	return matchesLegacy(r)
}

// Update only changed files, preserving the original pre-install backups and mode.
// A durable upgrading record allows removal to restore originals if interrupted.
func upgrade(root, mode string, p Package, log func(string), progress func(int)) error {
	r, e := readRecord(root)
	if e != nil {
		return e
	}
	if r.State != "installed" || r.Mode != mode || !matchesLegacy(r) {
		return errors.New("설치 기록이 있습니다. 기존 설치를 먼저 복구/제거하세요.")
	}
	type change struct {
		ent    Entry
		path   string
		before []byte
	}
	var changes []change
	for _, v := range r.Entries {
		dst, e := safePath(root, v.Path)
		if e != nil {
			return e
		}
		b, e := os.ReadFile(dst)
		if e != nil || digest(b) != v.After {
			return fmt.Errorf("기존 설치 파일이 변경되었습니다. 업데이트 중단: %s", v.Path)
		}
		if v.Original {
			q, e := safePath(root, backupFolder+"/"+r.Backup+"/original/"+v.Path)
			if e != nil {
				return e
			}
			h, e := fileHash(q)
			if e != nil || h != v.Before {
				return fmt.Errorf("백업 검증 실패: %s", v.Path)
			}
		}
		if p.Hashes[v.Path] != v.After {
			changes = append(changes, change{v, dst, b})
		}
	}
	if len(changes) == 0 || len(changes) > 3 {
		return errors.New("업데이트 대상 파일 개수 오류")
	}
	staged := r
	staged.State = "upgrading"
	if e = saveRecord(root, staged); e != nil {
		return e
	}
	written := 0
	rollback := func(cause error) error {
		for i := written - 1; i >= 0; i-- {
			if e := atomicWrite(changes[i].path, changes[i].before); e != nil {
				return fmt.Errorf("%v; 복구/제거로 원본을 복구하세요: %v", cause, e)
			}
		}
		if e := saveRecord(root, r); e != nil {
			return fmt.Errorf("%v; 기록 복구 실패: %v", cause, e)
		}
		return fmt.Errorf("%v (기존 설치 복구 완료)", cause)
	}
	for i, c := range changes {
		if e = atomicWrite(c.path, p.Files[c.ent.Path]); e != nil {
			return rollback(e)
		}
		written++
		h, e := fileHash(c.path)
		if e != nil || h != p.Hashes[c.ent.Path] {
			return rollback(fmt.Errorf("업데이트 검증 실패: %s", c.ent.Path))
		}
		log("텍스트 업데이트 · " + c.ent.Path)
		progress((i + 1) * 90 / len(changes))
	}
	next := r
	next.Entries = append([]Entry(nil), r.Entries...)
	next.Version = version
	next.State = "installed"
	for i := range next.Entries {
		next.Entries[i].After = p.Hashes[next.Entries[i].Path]
	}
	if e = saveRecord(root, next); e != nil {
		return rollback(e)
	}
	progress(100)
	log("업데이트 완료 · 기존 원본 백업 유지")
	return nil
}
func restoreEntry(root string, r Record, v Entry) error {
	p, e := safePath(root, v.Path)
	if e != nil {
		return e
	}
	if !v.Original {
		if !exists(p) {
			return nil
		}
		return os.Remove(p)
	}
	q, e := safePath(root, backupFolder+"/"+r.Backup+"/original/"+v.Path)
	if e != nil {
		return e
	}
	b, e := os.ReadFile(q)
	if e != nil {
		return e
	}
	if digest(b) != v.Before {
		return fmt.Errorf("백업 해시 불일치: %s", v.Path)
	}
	return atomicWrite(p, b)
}
func install(root, mode string, log func(string), progress func(int)) error {
	p, e := loadPackage(mode)
	if e != nil {
		return e
	}
	if fusionPresent(root) != (mode == "fusionfix") {
		return errors.New("FusionFix 설치 여부와 선택한 탭이 일치하지 않습니다.")
	}
	if isFile(filepath.Join(root, "plugins", "GTAIV.CE.JapaneseFix.asi")) {
		return errors.New("구 일본어 기반 패치가 발견되었습니다. 먼저 기존 패치를 제거하세요.")
	}
	for _, rel := range []string{"plugins/KoreanPatchFontProbe.asi", "plugins/KoreanPatchFontFix.asi"} {
		if isFile(filepath.Join(root, filepath.FromSlash(rel))) {
			return fmt.Errorf("이전 실험용 플러그인을 먼저 별도 백업 후 제거하세요: %s", rel)
		}
	}
	if exists(recordPath(root)) {
		return upgrade(root, mode, p, log, progress)
	}
	if _, e = safePath(root, backupFolder+"/current.json"); e != nil {
		return e
	}
	r := Record{Version: version, Mode: mode, Backup: time.Now().Format("20060102-150405.000000000"), Created: time.Now().Format(time.RFC3339), State: "prepared"}
	log("설치 파일 14개 SHA-256 확인 완료")
	for i, rel := range p.Paths {
		dst, e := safePath(root, rel)
		if e != nil {
			return e
		}
		v := Entry{Path: rel, After: p.Hashes[rel]}
		if s, e := os.Stat(dst); e == nil {
			if !s.Mode().IsRegular() {
				return fmt.Errorf("일반 파일이 아닙니다: %s", rel)
			}
			d, e := os.ReadFile(dst)
			if e != nil {
				return e
			}
			v.Original = true
			v.Before = digest(d)
			q, e := safePath(root, backupFolder+"/"+r.Backup+"/original/"+rel)
			if e != nil {
				return e
			}
			if e = atomicWrite(q, d); e != nil {
				return e
			}
		} else if !os.IsNotExist(e) {
			return e
		}
		r.Entries = append(r.Entries, v)
		progress((i + 1) * 35 / len(p.Paths))
	}
	if e = saveRecord(root, r); e != nil {
		return e
	}
	log("기존 파일 백업 완료")
	written := []Entry{}
	rollback := func(cause error) error {
		var errs []string
		for i := len(written) - 1; i >= 0; i-- {
			if e := restoreEntry(root, r, written[i]); e != nil {
				errs = append(errs, e.Error())
			}
		}
		if len(errs) == 0 {
			if e := os.Remove(recordPath(root)); e != nil {
				errs = append(errs, e.Error())
			}
		}
		if len(errs) > 0 {
			return fmt.Errorf("%v; 자동 복구 일부 실패: %s. 백업과 기록을 보존했습니다.", cause, strings.Join(errs, "; "))
		}
		return fmt.Errorf("%v (변경 파일 복구 완료)", cause)
	}
	for i, v := range r.Entries {
		dst, e := safePath(root, v.Path)
		if e != nil {
			return rollback(e)
		}
		if e = atomicWrite(dst, p.Files[v.Path]); e != nil {
			return rollback(e)
		}
		written = append(written, v)
		h, e := fileHash(dst)
		if e != nil || h != v.After {
			return rollback(fmt.Errorf("설치 파일 확인 실패: %s", v.Path))
		}
		log("설치 · " + v.Path)
		progress(35 + (i+1)*60/len(r.Entries))
	}
	r.State = "installed"
	if e = saveRecord(root, r); e != nil {
		return rollback(e)
	}
	progress(100)
	log("설치 완료 · 백업과 설치 기록 저장")
	return nil
}
func uninstall(root string, log func(string), progress func(int)) error {
	r, e := readRecord(root)
	if e != nil {
		return e
	}
	pkg, e := loadPackage(r.Mode)
	if e != nil {
		return e
	}
	for _, v := range r.Entries {
		p, e := safePath(root, v.Path)
		if e != nil {
			return e
		}
		if exists(p) {
			h, e := fileHash(p)
			if e != nil {
				return e
			}
			if h != v.After && (!v.Original || h != v.Before) && !(r.State == "upgrading" && (h == pkg.Hashes[v.Path] || validLegacy14File(r.Mode, v.Path, h))) {
				return fmt.Errorf("설치 후 변경된 파일이 있습니다. 보호를 위해 제거를 중단합니다: %s", v.Path)
			}
		}
		if v.Original {
			q, e := safePath(root, backupFolder+"/"+r.Backup+"/original/"+v.Path)
			if e != nil {
				return e
			}
			h, e := fileHash(q)
			if e != nil || h != v.Before {
				return fmt.Errorf("백업 검증 실패: %s", v.Path)
			}
		}
	}
	for i, v := range r.Entries {
		if e = restoreEntry(root, r, v); e != nil {
			return fmt.Errorf("복구 중단: %w. 기록과 백업을 유지합니다.", e)
		}
		log("복구 · " + v.Path)
		progress((i + 1) * 95 / len(r.Entries))
	}
	if e = os.Remove(recordPath(root)); e != nil {
		return e
	}
	progress(100)
	log("제거 완료 · 원래 파일 복구, 백업은 유지")
	return nil
}
