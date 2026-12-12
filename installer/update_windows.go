package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const ID_UPDATE_TAB = 105
const ID_CHECK_UPDATE = 211
const ID_APPLY_UPDATE = 212
const ID_RELEASE_PAGE = 213
const WM_UPDATE_DONE = 0x8001

var updateStatus, updateDetail, updateBar, checkUpdateBtn, applyUpdateBtn uintptr
var availableUpdate *updateInfo
var updateBusy bool
var updateDone chan updateResult
var updateProgress chan int
var updateHeading = "최신 버전 확인"
var updateMessage = "업데이트 확인을 누르면 GitHub의 최신 정식 버전을 조회합니다."

type updateResult struct {
	info        *updateInfo
	latest      string
	path        string
	err         error
	downloading bool
}

func renderUpdate() {
	label("설치기 업데이트", 306, 40, 658, 45, large)
	label("GitHub Releases · ANKP 정식 버전", 306, 91, 658, 24, small)
	label("GitHub 인증 · 비공개 저장소", 306, 132, 658, 25, bold)
	tokenStatus = label(authStatus(), 306, 160, 658, 24, bold)
	tokenRemoteStatus = label("GitHub 인증 상태: 미확인 · 업데이트 확인 필요", 306, 186, 658, 24, small)
	tokenEdit = makeCtrl("EDIT", "", WS_TABSTOP|0x80|0x20, 0, 306, 215, 420, 36, ID_TOKEN_EDIT, font, true)
	api(u, "SendMessageW", tokenEdit, 0xC5, 255, 0)
	api(u, "SendMessageW", tokenEdit, 0x1501, 0, w("Fine-grained 토큰 입력 (저장 후 표시하지 않음)"))
	btn(ID_SAVE_TOKEN, "토큰 저장", 736, 215, 108, 36, true)
	btn(ID_DELETE_TOKEN, "토큰 삭제", 854, 215, 110, 36, true)
	btn(ID_TOKEN_PAGE, "GitHub 토큰 생성", 306, 259, 321, 34, true)
	btn(ID_REFRESH_TOKEN, "저장 상태 다시 확인", 643, 259, 321, 34, true)
	label("현재 설치기 v"+version+" · Windows x64", 306, 298, 658, 24, small)
	heading := updateHeading
	if availableUpdate != nil {
		heading = "새 버전 v" + availableUpdate.Version
	}
	updateStatus = label(heading, 306, 323, 658, 27, bold)
	updateDetail = box(updateMessage, 306, 358, 658, 100, true, true)
	checkUpdateBtn = btn(ID_CHECK_UPDATE, "업데이트 확인", 306, 475, 321, 46, true)
	applyUpdateBtn = btn(ID_APPLY_UPDATE, "업데이트", 643, 475, 321, 46, true)
	updateBar = makeCtrl("msctls_progress32", "", 0, 0, 306, 533, 658, 6, 0, font, true)
	api(u, "SendMessageW", updateBar, 0x406, 0, 100)
	api(u, "SendMessageW", updateBar, 0x409, 0, blue)
	api(u, "SendMessageW", updateBar, 0x2001, 0, border)
	label("배포: "+releaseRepo, 306, 551, 658, 24, small)
	btn(ID_RELEASE_PAGE, "GitHub Releases 열기", 306, 581, 658, 40, true)
	api(u, "EnableWindow", applyUpdateBtn, boolv(availableUpdate != nil))
}
func beginUpdateJob(download bool) {
	if busy || updateBusy {
		return
	}
	if strings.TrimSpace(getText(tokenEdit)) != "" {
		notice("입력한 GitHub 토큰이 아직 저장되지 않았습니다. 저장 버튼을 누른 뒤 업데이트를 확인하세요.", 0x30)
		return
	}
	token, e := readToken()
	refreshAuthStatus()
	if e != nil {
		setRemoteAuthStatus("미확인 · 저장 정보 읽기 실패")
		notice(e.Error(), 0x30)
		return
	}
	if token == "" {
		setRemoteAuthStatus("미확인 · 토큰 미저장")
		notice("현재 저장소는 비공개입니다. GitHub 토큰을 입력하고 저장한 뒤 업데이트를 확인하세요.", 0x30)
		return
	}
	if download {
		if availableUpdate == nil {
			return
		}
		if api(sh, "IsUserAnAdmin") != 0 {
			notice("보안을 위해 관리자 권한으로 실행 중에는 설치기 자동 업데이트를 하지 않습니다. 프로그램을 일반 권한으로 다시 실행하세요.", 0x30)
			return
		}
		if notice("GitHub의 v"+availableUpdate.Version+" 설치기를 내려받고 SHA-256 및 실행 파일 형식을 검사한 뒤 자동으로 실행합니다.\n\n배포처: "+releaseRepo+"\n이 설치기는 코드 서명 인증서가 없습니다. GitHub 계정과 릴리스 게시자를 신뢰할 때만 진행하세요.\n\n현재 실행 파일은 백업으로 유지합니다. 계속할까요?", 0x34) != 6 {
			return
		}
	}
	updateBusy = true
	busy = true
	for _, h := range buttons {
		api(u, "EnableWindow", h, 0)
	}
	api(u, "EnableWindow", tokenEdit, 0)
	updateDone = make(chan updateResult, 1)
	updateProgress = make(chan int, 128)
	api(u, "SendMessageW", updateBar, 0x402, 0, 0)
	if download {
		setText(updateStatus, "다운로드 중…")
	} else {
		setRemoteAuthStatus("확인 중…")
		setText(updateStatus, "최신 릴리스 확인 중…")
		setText(updateDetail, "GitHub에 연결 중입니다. 최대 20초 이내에 결과를 표시합니다.")
		availableUpdate = nil
	}
	api(u, "UpdateWindow", hwnd)
	api(u, "SetTimer", hwnd, 3, 70, 0)
	if !download {
		api(u, "EnableWindow", applyUpdateBtn, 0)
		go func() {
			a, latest, e := fetchLatest(token)
			finishUpdate(updateResult{info: a, latest: latest, err: e})
		}()
		return
	}
	info := *availableUpdate
	go func() {
		exe, e := os.Executable()
		if e != nil {
			finishUpdate(updateResult{err: e, downloading: true})
			return
		}
		path, e := downloadUpdate(info, filepath.Dir(exe), token, func(n int) { updateProgress <- n })
		finishUpdate(updateResult{info: &info, path: path, err: e, downloading: true})
	}()
}
func finishUpdate(r updateResult) {
	updateDone <- r
	api(u, "PostMessageW", hwnd, WM_UPDATE_DONE, 0, 0)
}
func updateTick() {
	if !updateBusy {
		return
	}
	for {
		select {
		case n := <-updateProgress:
			api(u, "SendMessageW", updateBar, 0x402, uintptr(n), 0)
			setText(updateStatus, fmt.Sprintf("다운로드 중 · %d%%", n))
		case r := <-updateDone:
			api(u, "KillTimer", hwnd, 3)
			updateBusy = false
			busy = false
			for _, h := range buttons {
				api(u, "EnableWindow", h, 1)
			}
			api(u, "EnableWindow", tokenEdit, 1)
			refreshAuthStatus()
			if r.err != nil {
				if !r.downloading {
					setRemoteAuthStatus("확인 실패 · 아래 오류를 확인하세요")
				}
				updateHeading = "업데이트 작업 실패"
				setText(updateStatus, updateHeading)
				updateMessage = r.err.Error() + "\n기존 설치기는 변경하지 않았습니다."
				setText(updateDetail, lineEnd(updateMessage))
				api(u, "EnableWindow", applyUpdateBtn, boolv(availableUpdate != nil))
				notice(updateMessage, 0x30)
				return
			}
			if !r.downloading {
				setRemoteAuthStatus("인증 성공 · 릴리스 접근 확인")
				availableUpdate = r.info
				if r.info == nil {
					updateHeading = "최신 버전 사용 중"
					setText(updateStatus, updateHeading)
					updateMessage = "GitHub 연결 및 인증 성공.\n현재 설치기: v" + version + "\nGitHub 최신 릴리스: " + r.latest + "\n업데이트할 새 버전이 없습니다."
				} else {
					updateHeading = "새 버전 v" + r.info.Version
					setText(updateStatus, updateHeading)
					updateMessage = fmt.Sprintf("GitHub 연결 및 인증 성공.\nv%s → v%s\n다운로드: %.1f MB\n업데이트 버튼을 누르면 GitHub 릴리스 파일을 검증한 뒤 실행합니다.", version, r.info.Version, float64(r.info.Asset.Size)/(1024*1024))
				}
				setText(updateDetail, lineEnd(updateMessage))
				api(u, "EnableWindow", applyUpdateBtn, boolv(availableUpdate != nil))
				notice(updateMessage, 0x40)
				return
			}
			api(u, "SendMessageW", updateBar, 0x402, 100, 0)
			// Keep the validated new EXE in its unique directory. Start it directly;
			// the original EXE remains untouched for rollback (no locked-EXE replacement).
			if e := verifyInstaller(r.path, r.info.Asset); e != nil {
				setText(updateStatus, "검증 실패")
				setText(updateDetail, e.Error())
				return
			}
			cmd := exec.Command(r.path)
			cmd.Dir = filepath.Dir(r.path)
			if e := cmd.Start(); e != nil {
				setText(updateStatus, "새 설치기 실행 실패")
				setText(updateDetail, lineEnd(e.Error()+"\n다운로드된 파일: "+r.path))
				return
			}
			cmd.Process.Release()
			setText(updateStatus, "업데이트 완료")
			updateMessage = "새 설치기를 실행했습니다. 이전 설치기는 복구용으로 보존됩니다.\n" + r.path
			setText(updateDetail, lineEnd(updateMessage))
			// Close only after a new process has been successfully started.
			api(u, "DestroyWindow", hwnd)
			return
		default:
			return
		}
	}
}

// Keep imports stable on the windows build; versioned downloads don't need scripts,
// special elevation, or shell execution.
