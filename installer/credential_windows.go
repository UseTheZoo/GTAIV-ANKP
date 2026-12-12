package main

import (
	"errors"
	"fmt"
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
const ID_REFRESH_TOKEN = 218

var credDLL = syscall.NewLazyDLL("advapi32.dll")
var tokenEdit, tokenStatus, tokenRemoteStatus uintptr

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
		return "", fmt.Errorf("Windows 자격 증명 읽기 실패 (%v)", e)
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
	r, _, e := credDLL.NewProc("CredWriteW").Call(uintptr(unsafe.Pointer(&c)), 0)
	runtime.KeepAlive(c)
	runtime.KeepAlive(b)
	if r == 0 {
		return fmt.Errorf("Windows 자격 증명 저장 실패 (%v)", e)
	}
	return nil
}
func deleteToken() error {
	target := syscall.StringToUTF16Ptr(credentialTarget)
	r, _, e := credDLL.NewProc("CredDeleteW").Call(uintptr(unsafe.Pointer(target)), 1, 0)
	runtime.KeepAlive(target)
	if r == 0 && e != syscall.Errno(1168) {
		return fmt.Errorf("Windows 자격 증명 삭제 실패 (%v)", e)
	}
	return nil
}
func authStatus() string {
	t, e := readToken()
	return tokenStorageStatus(t, e)
}
func refreshAuthStatus() {
	setText(tokenStatus, authStatus())
	api(u, "InvalidateRect", tokenStatus, 0, 1)
	api(u, "UpdateWindow", tokenStatus)
}
func setRemoteAuthStatus(message string) {
	setText(tokenRemoteStatus, "GitHub 인증 상태: "+message)
	api(u, "InvalidateRect", tokenRemoteStatus, 0, 1)
	api(u, "UpdateWindow", tokenRemoteStatus)
}
func resetAuthCheck(message string) {
	availableUpdate = nil
	updateHeading = "최신 버전 확인"
	updateMessage = message
	setText(updateStatus, updateHeading)
	setText(updateDetail, lineEnd(updateMessage))
	api(u, "EnableWindow", applyUpdateBtn, 0)
	api(u, "SendMessageW", updateBar, 0x402, 0, 0)
	refreshAuthStatus()
	setRemoteAuthStatus("미확인 · 업데이트 확인 필요")
}
func saveAuth() {
	token := strings.TrimSpace(getText(tokenEdit))
	if token == "" {
		refreshAuthStatus()
		notice("새 토큰을 입력한 뒤 토큰 저장을 누르세요. 기존 저장 상태는 화면에서 확인할 수 있습니다.", 0x30)
		return
	}
	setText(tokenEdit, "")
	if e := writeToken(token); e != nil {
		resetAuthCheck("토큰 저장 실패. 기존 저장 상태를 확인하세요.")
		notice(e.Error(), 0x30)
		return
	}
	stored, e := readToken()
	if e = verifyCredentialState(token, stored, e); e != nil {
		resetAuthCheck("저장 후 확인 실패. 저장 상태를 다시 확인하세요.")
		notice(e.Error(), 0x30)
		return
	}
	resetAuthCheck("토큰 저장 완료. Windows 자격 증명 관리자에서 다시 읽어 일치함을 확인했습니다.\nGitHub 권한은 업데이트 확인으로 검사하세요.")
	notice(updateMessage, 0x40)
}
func clearAuth() {
	if notice("이 PC에 저장된 ANKP GitHub 인증 정보를 삭제할까요?", 0x34) != 6 {
		return
	}
	setText(tokenEdit, "")
	if e := deleteToken(); e != nil {
		resetAuthCheck("토큰 삭제 실패. 저장 상태를 확인하세요.")
		notice(e.Error(), 0x30)
		return
	}
	stored, e := readToken()
	if e = verifyCredentialState("", stored, e); e != nil {
		resetAuthCheck("삭제 후 확인 실패. 저장 상태를 다시 확인하세요.")
		notice(e.Error(), 0x30)
		return
	}
	resetAuthCheck("저장된 인증 정보를 삭제했습니다. Windows에서 토큰이 없음을 확인했습니다.")
	notice(updateMessage, 0x40)
}
func checkStoredAuth() {
	resetAuthCheck("Windows 자격 증명 관리자에서 저장 상태를 다시 조회했습니다. GitHub 권한은 업데이트 확인으로 검사하세요.")
	notice(authStatus()+"\n토큰 원문은 표시하지 않습니다.", 0x40)
}
