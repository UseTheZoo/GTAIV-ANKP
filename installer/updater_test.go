package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testRelease(v string) releaseData {
	a := releaseAsset{Name: expectedName(v), Size: 12345, State: "uploaded", Digest: "sha256:" + strings.Repeat("a", 64), URL: "https://github.com/" + releaseRepo + "/releases/download/v" + v + "/" + expectedName(v)}
	return releaseData{Tag: "v" + v, Assets: []releaseAsset{a}}
}
func TestUpdateVersionSelection(t *testing.T) {
	for _, tc := range []struct {
		v    string
		want bool
	}{{"1.5.0", false}, {"1.4.9", false}, {"1.5.1", true}, {"1.10.0", true}, {"2.0.0", true}} {
		r, e := selectUpdate(testRelease(tc.v), "1.5.0")
		if e != nil || (r != nil) != tc.want {
			t.Fatalf("%s: %v %v", tc.v, r, e)
		}
	}
	for _, v := range []string{"1.05.0", "1.6", "1.6.0-beta", "../1.6.0", "v1.6.0"} {
		if _, e := selectUpdate(testRelease(v), "1.5.0"); e == nil {
			t.Fatal("invalid version accepted", v)
		}
	}
}
func TestUpdateRejectBadAsset(t *testing.T) {
	for _, change := range []func(*releaseData){
		func(r *releaseData) { r.Draft = true }, func(r *releaseData) { r.Prerelease = true }, func(r *releaseData) { r.Assets[0].URL = "https://example.com/evil.exe" }, func(r *releaseData) { r.Assets[0].Digest = "" }, func(r *releaseData) { r.Assets[0].Size = maxInstallerSize + 1 }, func(r *releaseData) { r.Assets[0].Size = 0 }, func(r *releaseData) { r.Assets[0].Name = "other.exe" }, func(r *releaseData) { r.Assets[0].State = "new" }} {
		r := testRelease("1.6.0")
		change(&r)
		if _, e := selectUpdate(r, "1.5.0"); e == nil {
			t.Fatal("bad asset accepted")
		}
	}
}
func TestUpdateHosts(t *testing.T) {
	for _, tc := range []struct {
		s         string
		api, want bool
	}{{releaseAPI, true, true}, {"https://api.github.com/repos/Other/Repo/releases/latest", true, false}, {"https://github.com/" + releaseRepo + "/releases/download/v1.6.0/test.exe", false, true}, {"https://github.com/Other/Repo/releases/download/v1.6.0/test.exe", false, false}, {"https://release-assets.githubusercontent.com/path?token=abc", false, true}, {"https://release-assets.githubusercontent.com.evil.net/path", false, false}, {"http://github.com/" + releaseRepo + "/releases/download/v1.6.0/test.exe", false, false}, {"https://evil@github.com/" + releaseRepo + "/releases/download/v1.6.0/test.exe", false, false}, {"https://objects.githubusercontent.com:8443/path", false, false}} {
		u, e := url.Parse(tc.s)
		if e != nil {
			t.Fatal(e)
		}
		if safeURL(u, tc.api) != tc.want {
			t.Fatal(tc.s)
		}
	}
}
func TestUpdateVerifyPE(t *testing.T) {
	p := os.Getenv("ANKP_TEST_EXE")
	if p == "" {
		t.Skip("PE fixture unavailable")
	}
	s, e := os.Stat(p)
	if e != nil {
		t.Fatal(e)
	}
	h, e := fileHash(p)
	if e != nil {
		t.Fatal(e)
	}
	a := releaseAsset{Size: s.Size(), Digest: "sha256:" + h}
	if e = verifyInstaller(p, a); e != nil {
		t.Fatal(e)
	}
	a.Digest = "sha256:" + strings.Repeat("0", 64)
	if e = verifyInstaller(p, a); e == nil {
		t.Fatal("wrong hash accepted")
	}
	a.Digest = "sha256:" + h
	a.Size++
	if e = verifyInstaller(p, a); e == nil {
		t.Fatal("wrong size accepted")
	}
	fake := filepath.Join(t.TempDir(), "fake.exe")
	if e = os.WriteFile(fake, []byte("not a PE file"), 0600); e != nil {
		t.Fatal(e)
	}
	s, _ = os.Stat(fake)
	h, _ = fileHash(fake)
	a.Size = s.Size()
	a.Digest = "sha256:" + h
	if e = verifyInstaller(fake, a); e == nil {
		t.Fatal("invalid PE accepted")
	}
}

func TestPrivateAssetRequest(t *testing.T) {
	a := testRelease("1.7.0").Assets[0]
	a.ID = 123
	a.APIURL = assetAPI + "123"
	token := "github_pat_" + strings.Repeat("x", 40)
	req, e := assetRequest(a, token)
	if e != nil || req.URL.String() != a.APIURL || req.Header.Get("Authorization") != "Bearer "+token || req.Header.Get("Accept") != "application/octet-stream" {
		t.Fatal("private request invalid")
	}
	for _, target := range []string{"https://evil.example/assets/123", assetAPI + "124", "https://api.github.com/repos/Other/Repo/releases/assets/123"} {
		b := a
		b.APIURL = target
		if _, e = assetRequest(b, token); e == nil {
			t.Fatal("unsafe asset API")
		}
	}
	if _, e = assetRequest(a, "github_pat_bad\nheader"); e == nil {
		t.Fatal("invalid token")
	}
	req, e = assetRequest(a, "")
	if e != nil || req.Header.Get("Authorization") != "" || req.URL.String() != a.URL {
		t.Fatal("public request invalid")
	}
}
func TestRedirectStripsAuth(t *testing.T) {
	c := updaterClient(false)
	for _, target := range []string{"https://release-assets.githubusercontent.com/file?sig=fake", "https://evil.example/path"} {
		req, _ := http.NewRequest("GET", target, nil)
		req.Header.Set("Authorization", "Bearer dummy")
		e := c.CheckRedirect(req, nil)
		if req.Header.Get("Authorization") != "" {
			t.Fatal("credential forwarded")
		}
		if (e == nil) != strings.Contains(target, "release-assets.githubusercontent.com/") {
			t.Fatal("redirect validation failed")
		}
	}
}

// Mock the HTTP transport without using real credentials or a network connection.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestAuthenticatedLatestResult(t *testing.T) {
	token := "github_pat_" + strings.Repeat("x", 40)
	for _, tc := range []struct {
		code                  int
		tag                   string
		wantUpdate, wantError bool
	}{{200, "1.6.0", false, false}, {200, version, false, false}, {200, "1.6.4", true, false}, {401, "", false, true}, {403, "", false, true}, {404, "", false, true}, {500, "", false, true}} {
		t.Run(fmt.Sprintf("%d-%s", tc.code, tc.tag), func(t *testing.T) {
			c := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if req.URL.String() != releaseAPI || req.Header.Get("Authorization") != "Bearer "+token {
					t.Fatal("incorrect authenticated request")
				}
				r := testRelease(tc.tag)
				r.Assets[0].ID = 123
				r.Assets[0].APIURL = assetAPI + "123"
				b, _ := json.Marshal(r)
				return &http.Response{StatusCode: tc.code, Body: io.NopCloser(bytes.NewReader(b)), Header: make(http.Header)}, nil
			})}
			info, tag, e := fetchLatestWithClient(token, c)
			if (e != nil) != tc.wantError || (info != nil) != tc.wantUpdate {
				t.Fatalf("unexpected result: %v %v", info, e)
			}
			if !tc.wantError && tag != "v"+tc.tag {
				t.Fatalf("latest tag was lost: %s", tag)
			}
		})
	}
}
