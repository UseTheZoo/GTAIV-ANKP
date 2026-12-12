package main

// Public and authenticated private release updater. Only the designated repository, HTTPS, stable releases,
// the exact versioned installer filename, and GitHub's SHA-256 digest are accepted.
import (
	"crypto/sha256"
	"debug/pe"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const releaseRepo = "UseTheZoo/GTAIV-ANKP"
const releaseAPI = "https://api.github.com/repos/" + releaseRepo + "/releases/latest"
const releasePage = "https://github.com/" + releaseRepo + "/releases"
const assetAPI = "https://api.github.com/repos/" + releaseRepo + "/releases/assets/"
const maxInstallerSize = 128 << 20

var versionRE = regexp.MustCompile(`^v?([0-9]{1,5})\.([0-9]{1,5})\.([0-9]{1,5})$`)
var digestRE = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

type releaseAsset struct {
	ID     int64  `json:"id"`
	APIURL string `json:"url"`
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	State  string `json:"state"`
	Digest string `json:"digest"`
	URL    string `json:"browser_download_url"`
}
type releaseData struct {
	Tag        string         `json:"tag_name"`
	Draft      bool           `json:"draft"`
	Prerelease bool           `json:"prerelease"`
	Assets     []releaseAsset `json:"assets"`
}
type updateInfo struct {
	Version, Tag string
	Asset        releaseAsset
}

func parseVersion(s string) ([3]int, error) {
	var v [3]int
	m := versionRE.FindStringSubmatch(s)
	if m == nil {
		return v, errors.New("릴리스 버전 형식 오류 (vX.Y.Z 필요)")
	}
	for i := range v {
		n, _ := strconv.Atoi(m[i+1])
		if strconv.Itoa(n) != m[i+1] {
			return v, errors.New("릴리스 버전 형식 오류")
		}
		v[i] = n
	}
	return v, nil
}
func newer(a, b [3]int) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}
func expectedName(v string) string { return "GTAIV_ANKP_Setup_" + v + ".exe" }
func selectUpdate(r releaseData, current string) (*updateInfo, error) {
	v, e := parseVersion(r.Tag)
	if e != nil {
		return nil, e
	}
	c, e := parseVersion(current)
	if e != nil {
		return nil, e
	}
	if r.Draft || r.Prerelease {
		return nil, errors.New("정식 릴리스만 지원합니다.")
	}
	if !newer(v, c) {
		return nil, nil
	}
	ver := fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2])
	name := expectedName(ver)
	for _, a := range r.Assets {
		if a.Name != name {
			continue
		}
		expected := "https://github.com/" + releaseRepo + "/releases/download/" + r.Tag + "/" + name
		if a.URL != expected || a.State != "uploaded" || a.Size <= 0 || a.Size > maxInstallerSize || !digestRE.MatchString(a.Digest) {
			return nil, errors.New("릴리스 파일의 주소, 크기 또는 SHA-256 정보가 올바르지 않습니다.")
		}
		return &updateInfo{Version: ver, Tag: r.Tag, Asset: a}, nil
	}
	return nil, fmt.Errorf("릴리스에 %s 파일이 없습니다.", name)
}
func safeURL(u *url.URL, apiOnly bool) bool {
	if u == nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Fragment != "" {
		return false
	}
	if apiOnly {
		return u.Host == "api.github.com" && u.String() == releaseAPI
	}
	switch u.Host {
	case "github.com":
		return strings.HasPrefix(u.Path, "/"+releaseRepo+"/releases/download/")
	case "release-assets.githubusercontent.com", "objects.githubusercontent.com":
		return true
	}
	return false
}
func updaterClient(apiOnly bool) *http.Client {
	return &http.Client{Timeout: 5 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		// Never send authorization through a redirect, including a GitHub CDN redirect.
		req.Header.Del("Authorization")
		if len(via) >= 5 || !safeURL(req.URL, apiOnly) {
			return errors.New("허용되지 않은 업데이트 리디렉션")
		}
		return nil
	}}
}
func fetchLatest(token string) (*updateInfo, string, error) {
	c := updaterClient(true)
	c.Timeout = 20 * time.Second
	return fetchLatestWithClient(token, c)
}
func fetchLatestWithClient(token string, c *http.Client) (*updateInfo, string, error) {
	if token != "" && !validToken(token) {
		return nil, "", errors.New("토큰 형식 오류")
	}
	req, e := http.NewRequest("GET", releaseAPI, nil)
	if e != nil {
		return nil, "", e
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("User-Agent", "GTAIV-ANKP/"+version)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	res, e := c.Do(req)
	if e != nil {
		return nil, "", errors.New("GitHub 연결에 실패했습니다. 네트워크를 확인하세요.")
	}
	defer res.Body.Close()
	if res.StatusCode == 404 {
		return nil, "", errors.New("릴리스가 없거나 비공개 저장소 접근 권한이 없습니다. 토큰과 릴리스를 확인하세요.")
	}
	if res.StatusCode == 401 || res.StatusCode == 403 {
		return nil, "", errors.New("GitHub 인증 또는 접근 권한 오류. 토큰 만료 및 저장소 읽기 권한을 확인하세요.")
	}
	if res.StatusCode != 200 {
		return nil, "", fmt.Errorf("GitHub 업데이트 확인 실패 (HTTP %d)", res.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, (2<<20)+1))
	if e != nil {
		return nil, "", e
	}
	if len(b) > 2<<20 {
		return nil, "", errors.New("릴리스 응답 크기 초과")
	}
	var r releaseData
	if e = json.Unmarshal(b, &r); e != nil {
		return nil, "", e
	}
	info, e := selectUpdate(r, version)
	if e == nil && info != nil && token != "" && !validAssetAPI(info.Asset) {
		return nil, "", errors.New("릴리스 자산 API 주소 오류")
	}
	return info, r.Tag, e
}

// Validate exact byte count/digest before anything is launched. PE validation is an
// additional format check, not a substitute for publisher code signing.
func verifyInstaller(path string, a releaseAsset) error {
	st, e := os.Stat(path)
	if e != nil {
		return e
	}
	if !st.Mode().IsRegular() || st.Size() != a.Size || a.Size > maxInstallerSize || a.Size <= 0 {
		return errors.New("업데이트 파일 크기가 일치하지 않습니다.")
	}
	h, e := fileHash(path)
	if e != nil {
		return e
	}
	if "sha256:"+h != a.Digest {
		return errors.New("업데이트 SHA-256 불일치")
	}
	p, e := pe.Open(path)
	if e != nil {
		return errors.New("업데이트가 올바른 Windows 실행 파일이 아닙니다.")
	}
	defer p.Close()
	if p.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || p.Characteristics&pe.IMAGE_FILE_DLL != 0 {
		return errors.New("Windows x64 설치 프로그램이 아닙니다.")
	}
	if _, ok := p.OptionalHeader.(*pe.OptionalHeader64); !ok {
		return errors.New("PE32+ 형식 오류")
	}
	return nil
}

// Use a fresh per-download directory beside the current installer. This preserves the
// existing executable for rollback, avoids overwriting a locked EXE and avoids a
// fixed, attacker-controlled temporary filename. The user can retain the new EXE.
func downloadUpdate(info updateInfo, base, token string, progress func(int)) (string, error) {
	// Re-validate structured input even if passed from another caller.
	v, e := selectUpdate(releaseData{Tag: info.Tag, Assets: []releaseAsset{info.Asset}}, version)
	if e != nil {
		return "", e
	}
	if v == nil || v.Version != info.Version {
		return "", errors.New("업데이트 버전 오류")
	}
	dir, e := os.MkdirTemp(base, "ANKP-update-"+info.Version+"-")
	if e != nil {
		return "", e
	}
	keep := false
	defer func() {
		if !keep {
			os.RemoveAll(dir)
		}
	}()
	path := filepath.Join(dir, info.Asset.Name)
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return "", e
	}
	req, e := assetRequest(info.Asset, token)
	if e != nil {
		f.Close()
		return "", e
	}
	res, e := updaterClient(false).Do(req)
	if e != nil {
		f.Close()
		return "", errors.New("GitHub 다운로드 연결 실패. 네트워크를 확인하세요.")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		f.Close()
		return "", fmt.Errorf("다운로드 실패 (HTTP %d)", res.StatusCode)
	}
	h := sha256.New()
	buf := make([]byte, 64<<10)
	var n int64
	last := -1
	for {
		m, er := res.Body.Read(buf)
		if m > 0 {
			n += int64(m)
			if n > info.Asset.Size {
				f.Close()
				return "", errors.New("다운로드 크기 초과")
			}
			if _, e = io.MultiWriter(f, h).Write(buf[:m]); e != nil {
				f.Close()
				return "", e
			}
			pct := int(n * 100 / info.Asset.Size)
			if pct != last {
				progress(pct)
				last = pct
			}
		}
		if er == io.EOF {
			break
		}
		if er != nil {
			f.Close()
			return "", er
		}
	}
	if e = f.Sync(); e != nil {
		f.Close()
		return "", e
	}
	if e = f.Close(); e != nil {
		return "", e
	}
	if n != info.Asset.Size || "sha256:"+hex.EncodeToString(h.Sum(nil)) != info.Asset.Digest {
		return "", errors.New("다운로드 파일 크기/SHA-256 불일치")
	}
	if e = verifyInstaller(path, info.Asset); e != nil {
		return "", e
	}
	keep = true
	return path, nil
}

func validAssetAPI(a releaseAsset) bool {
	return a.ID > 0 && a.APIURL == assetAPI+strconv.FormatInt(a.ID, 10)
}
func validToken(token string) bool {
	if len(token) < 20 || len(token) > 255 || !strings.HasPrefix(token, "github_pat_") {
		return false
	}
	for _, c := range token {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_') {
			return false
		}
	}
	return true
}
func assetRequest(a releaseAsset, token string) (*http.Request, error) {
	target := a.URL
	if token != "" {
		if !validToken(token) || !validAssetAPI(a) {
			return nil, errors.New("GitHub 인증 또는 자산 주소 오류")
		}
		target = a.APIURL
	}
	req, e := http.NewRequest("GET", target, nil)
	if e != nil {
		return nil, errors.New("잘못된 다운로드 주소")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Accept", "application/octet-stream")
		req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	} else if !safeURL(req.URL, false) {
		return nil, errors.New("허용되지 않은 다운로드 주소")
	}
	req.Header.Set("User-Agent", "GTAIV-ANKP/"+version)
	return req, nil
}
