package main

import (
	"errors"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

const credentialTarget = "ANKP:UseTheZoo/GTAIV-ANKP"
const ID_SAVE_TOKEN = 214
const ID_DELETE_TOKEN = 215
const ID_TOKEN_PAGE = 216
const ID_TOKEN_EDIT = 217

var credDLL = syscall.NewLazyDLL("advapi32.dll")
var tokenEdit, tokenStatus uintptr

type winCredential struct {
	Flags, Type             uint32
	TargetName, Comment     *uint16
	LastWritten             syscall.Filetime
	BlobSize                uint32
	Blob                    *byte
	Persist, AttributeCount uint32
	Attributes              uintptr
	TargetAlias, UserName   *uint16
}

func readToken() (string, error) {
	var c *winCredential
	target := syscall.StringToUTF16Ptr(credentialTarget)
	r, _, e := credDLL.NewProc("CredReadW").Call(uintptr(unsafe.Pointer(target)), 1, 0, uintptr(unsafe.Pointer(&c)))
	runtime.KeepAlive(target)
	if r == 0 {
		if e == syscall.Errno(1168) {
			return "", nil
		}
		return "", errors.New("Windows 자격 증명 읽기 실패")
	}
	defer credDLL.NewProc("CredFree").Call(uintptr(unsafe.Pointer(c)))
	if c == nil || c.Blob == nil || c.BlobSize == 0 || c.BlobSize > 255 {
		return "", errors.New("저장된 GitHub 인증 정보 오류")
	}
	token := string(unsafe.Slice(c.Blob, int(c.BlobSize)))
	if !validToken(token) {
		return "", errors.New("저장된 GitHub 토큰 형식 오류")
	}
	return token, nil
}
func writeToken(token string) error {
	if !validToken(token) {
		return errors.New("Fine-grained personal access token(github_pat_…) 형식이 필요합니다.")
	}
	b := []byte(token)
	defer clear(b)
	c := winCredential{Type: 1, TargetName: syscall.StringToUTF16Ptr(credentialTarget), BlobSize: uint32(len(b)), Blob: &b[0], Persist: 2, UserName: syscall.StringToUTF16Ptr("UseTheZoo")}
	r, _, _ := credDLL.NewProc("CredWriteW").Call(uintptr(unsafe.Pointer(&c)), 0)
	runtime.KeepAlive(c)
	runtime.KeepAlive(b)
	if r == 0 {
		return errors.New("Windows 자격 증명 저장 실패")
	}
	return nil
}
func deleteToken() error {
	target := syscall.StringToUTF16Ptr(credentialTarget)
	r, _, e := credDLL.NewProc("CredDeleteW").Call(uintptr(unsafe.Pointer(target)), 1, 0)
	runtime.KeepAlive(target)
	if r == 0 && e != syscall.Errno(1168) {
		return errors.New("Windows 자격 증명 삭제 실패")
	}
	return nil
}
func authStatus() string {
	t, e := readToken()
	if e != nil {
		return "인증 정보 오류 · 다시 저장하세요"
	}
	if t == "" {
		return "인증 미설정 · 공개 저장소만 조회 가능"
	}
	return "토큰 저장됨 · 업데이트 확인으로 권한 확인"
}
func saveAuth() {
	token := strings.TrimSpace(getText(tokenEdit))
	setText(tokenEdit, "")
	if e := writeToken(token); e != nil {
		notice(e.Error(), 0x30)
		return
	}
	availableUpdate = nil
	updateHeading = "최신 버전 확인"
	updateMessage = "인증 정보 저장 완료. 업데이트 확인을 눌러 주세요."
	render(4)
	notice(updateMessage, 0x40)
}
func clearAuth() {
	if notice("이 PC에 저장된 ANKP GitHub 인증 정보를 삭제할까요?", 0x34) != 6 {
		return
	}
	if e := deleteToken(); e != nil {
		notice(e.Error(), 0x30)
		return
	}
	availableUpdate = nil
	updateHeading = "최신 버전 확인"
	updateMessage = "저장된 인증 정보를 삭제했습니다."
	render(4)
	notice(updateMessage, 0x40)
}
