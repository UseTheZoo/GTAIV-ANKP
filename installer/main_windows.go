package main

import (
	"embed"
	"fmt"
	"image"
	_ "image/png"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var u = syscall.NewLazyDLL("user32.dll")
var g = syscall.NewLazyDLL("gdi32.dll")
var k = syscall.NewLazyDLL("kernel32.dll")
var sh = syscall.NewLazyDLL("shell32.dll")
var ole = syscall.NewLazyDLL("ole32.dll")
var com = syscall.NewLazyDLL("comctl32.dll")

func api(d *syscall.LazyDLL, n string, a ...uintptr) uintptr {
	r, _, _ := d.NewProc(n).Call(a...)
	return r
}
func w(s string) uintptr           { p, _ := syscall.UTF16PtrFromString(s); return uintptr(unsafe.Pointer(p)) }
func ptr(p unsafe.Pointer) uintptr { return uintptr(p) }
func rgb(r, g, b uint32) uintptr   { return uintptr(r | g<<8 | b<<16) }

var bg = rgb(24, 25, 27)
var ink = rgb(239, 239, 237)
var muted = rgb(157, 159, 163)
var blue = rgb(229, 183, 83)
var white = rgb(33, 34, 36)
var navy = rgb(17, 18, 20)
var border = rgb(49, 50, 53)
var bgBrush, whiteBrush, navBrush uintptr
var font, small, bold, large, brand, micro, hero uintptr
var splash = true
var splashStart time.Time
var fadePhase int
var fadeStart time.Time
var fontFamily = "Pretendard"
var privateFonts []uintptr
var fontStatus string

//go:embed font_assets/*.ttf font_assets/LICENSE.txt
var bundledFonts embed.FS

func registerPrivateFonts() {
	for _, name := range []string{"Regular", "Medium", "SemiBold", "Bold"} {
		data, err := bundledFonts.ReadFile("font_assets/Pretendard-" + name + ".ttf")
		if err != nil || len(data) == 0 {
			continue
		}
		var count uint32
		handle := api(g, "AddFontMemResourceEx", ptr(unsafe.Pointer(&data[0])), uintptr(len(data)), 0, ptr(unsafe.Pointer(&count)))
		runtime.KeepAlive(data)
		if handle != 0 {
			privateFonts = append(privateFonts, handle)
		}
	}
	fontStatus = fmt.Sprintf("Pretendard 1.3.9 내장 · %d/4 등록", len(privateFonts))
}
func releasePrivateFonts() {
	for _, f := range []uintptr{font, small, bold, large, brand, micro, hero} {
		if f != 0 {
			api(g, "DeleteObject", f)
		}
	}
	for _, h := range privateFonts {
		api(g, "RemoveFontMemResourceEx", h)
	}
}

var skipBtn uintptr
var artCache = map[string]image.Image{}

//go:embed art/*.png
var artwork embed.FS

const winW = 1000
const winH = 670
const ID_SKIP = 301
const ID_PATCH_NOTES = 106

//go:embed patchnotes.txt
var patchNotes string

var hwnd, inst, edit, logBox, status, progress, installBtn, removeBtn, pathStatus uintptr
var page = 0
var dpi = 96
var busy = false
var controls []uintptr
var tabBtns [6]uintptr
var buttonText = map[int]string{}
var buttons = map[int]uintptr{}
var logs string
var jobDone chan error
var jobLog chan string
var jobProgress chan int

const WM_COMMAND = 0x111
const WM_DRAWITEM = 0x2b
const WM_CTLCOLORSTATIC = 0x138
const WM_CTLCOLOREDIT = 0x133
const WM_TIMER = 0x113
const WS_CHILD = 0x40000000
const WS_VISIBLE = 0x10000000
const WS_TABSTOP = 0x10000
const ID_VAN = 101
const ID_FF = 102
const ID_CRED = 103
const ID_INFO = 104
const ID_BROWSE = 201
const ID_AUTO = 202
const ID_INSTALL = 203
const ID_REMOVE = 204
const ID_BACKUP = 205
const ID_REPO = 206
const ID_FFREPO = 207
const ID_ADMIN = 208
const ID_MYREPO = 209
const ID_FONTREPO = 210
const WM_SETFONT = 0x30

func s(v int) uintptr { return uintptr(int32(v * dpi / 96)) }
func fontMake(size, weight int) uintptr {
	family := fontFamily
	if family == "Pretendard" {
		switch weight {
		case 500:
			family = "Pretendard Medium"
		case 600:
			family = "Pretendard SemiBold"
		}
	}
	return api(g, "CreateFontW", uintptr(int32(-size*dpi/96)), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, w(family))
}

type rect struct{ L, T, R, B int32 }
type point struct{ X, Y int32 }
type msg struct {
	H       uintptr
	M       uint32
	W, L    uintptr
	Time    uint32
	Pt      point
	Private uint32
}
type wndclass struct {
	Size, Style                                             uint32
	Proc                                                    uintptr
	ClsExtra, WndExtra                                      int32
	Instance, Icon, Cursor, Background, Menu, Class, IconSm uintptr
}
type drawitem struct {
	CtlType, CtlID, ItemID, ItemAction, ItemState uint32
	Hwnd, Hdc                                     uintptr
	Rect                                          rect
	ItemData                                      uintptr
}
type paintstruct struct {
	Hdc                uintptr
	Erase              int32
	R                  rect
	Restore, IncUpdate int32
	Reserved           [32]byte
}

func setText(h uintptr, t string) { api(u, "SetWindowTextW", h, w(t)) }
func getText(h uintptr) string {
	n := int(api(u, "GetWindowTextLengthW", h))
	b := make([]uint16, n+1)
	api(u, "GetWindowTextW", h, ptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	return syscall.UTF16ToString(b)
}
func makeCtrl(class, text string, style, ex uintptr, x, y, ww, hh, id int, f uintptr, tracked bool) uintptr {
	h := api(u, "CreateWindowExW", ex, w(class), w(text), WS_CHILD|WS_VISIBLE|style, s(x), s(y), s(ww), s(hh), hwnd, uintptr(id), inst, 0)
	if h == 0 {
		panic("control: " + class)
	}
	api(u, "SendMessageW", h, WM_SETFONT, f, 1)
	if tracked {
		controls = append(controls, h)
	}
	return h
}
func label(text string, x, y, ww, hh int, f uintptr) uintptr {
	return makeCtrl("STATIC", text, 0, 0, x, y, ww, hh, 0, f, true)
}
func btn(id int, text string, x, y, ww, hh int, track bool) uintptr {
	h := makeCtrl("BUTTON", text, WS_TABSTOP|0xB, 0, x, y, ww, hh, id, bold, track)
	buttonText[id] = text
	buttons[id] = h
	return h
}
func box(text string, x, y, ww, hh int, readonly, multi bool) uintptr {
	st := uintptr(WS_TABSTOP | 0x80)
	if readonly {
		st |= 0x800
	}
	if multi {
		st |= 4 | 0x40 | 0x200000 | 0x100000 | 0x80
	}
	h := makeCtrl("EDIT", lineEnd(text), st, 0, x, y, ww, hh, 0, font, true)
	api(u, "SendMessageW", h, 0xD3, 3, s(9)|(s(9)<<16))
	return h
}
func fill(h uintptr, r rect, c uintptr) {
	b := api(g, "CreateSolidBrush", c)
	api(u, "FillRect", h, ptr(unsafe.Pointer(&r)), b)
	api(g, "DeleteObject", b)
}
func dtext(h uintptr, t string, r rect, f, c uintptr, flags uintptr) {
	old := api(g, "SelectObject", h, f)
	api(g, "SetBkMode", h, 1)
	api(g, "SetTextColor", h, c)
	api(u, "DrawTextW", h, w(t), ^uintptr(0), ptr(unsafe.Pointer(&r)), flags)
	api(g, "SelectObject", h, old)
}
func rc(x, y, ww, hh int) rect {
	return rect{int32(s(x)), int32(s(y)), int32(s(x + ww)), int32(s(y + hh))}
}
func roundBox(h uintptr, r rect, c, edge uintptr, rad int) {
	brush := api(g, "CreateSolidBrush", c)
	pen := api(g, "CreatePen", 0, 1, edge)
	ob := api(g, "SelectObject", h, brush)
	op := api(g, "SelectObject", h, pen)
	api(g, "RoundRect", h, uintptr(r.L), uintptr(r.T), uintptr(r.R), uintptr(r.B), s(rad), s(rad))
	api(g, "SelectObject", h, op)
	api(g, "SelectObject", h, ob)
	api(g, "DeleteObject", pen)
	api(g, "DeleteObject", brush)
}

type bmpHeader struct {
	Size                   uint32
	Width, Height          int32
	Planes, BitCount       uint16
	Compression, SizeImage uint32
	Xppm, Yppm             int32
	Colors, Important      uint32
}

func loadArt() {
	for _, name := range []string{"brand", "rockstar", "north", "gta", "iv"} {
		f, e := artwork.Open("art/" + name + ".png")
		if e != nil {
			continue
		}
		im, _, e := image.Decode(f)
		f.Close()
		if e == nil {
			artCache[name] = im
		}
	}
}
func picture(dc uintptr, name string, x, y, width, height int, background uintptr) {
	im := artCache[name]
	if im == nil {
		return
	}
	b := im.Bounds()
	iw, ih := b.Dx(), b.Dy()
	if iw < 1 || ih < 1 {
		return
	}
	pix := make([]byte, iw*ih*4)
	rr, gg, bb := uint32(background&255), uint32((background>>8)&255), uint32((background>>16)&255)
	for iy := 0; iy < ih; iy++ {
		for ix := 0; ix < iw; ix++ {
			r, g1, b1, a := im.At(b.Min.X+ix, b.Min.Y+iy).RGBA()
			off := (iy*iw + ix) * 4
			inv := 65535 - a
			pix[off] = byte((b1 + bb*257*inv/65535) >> 8)
			pix[off+1] = byte((g1 + gg*257*inv/65535) >> 8)
			pix[off+2] = byte((r + rr*257*inv/65535) >> 8)
		}
	}
	h := bmpHeader{Size: 40, Width: int32(iw), Height: -int32(ih), Planes: 1, BitCount: 32}
	api(g, "SetStretchBltMode", dc, 4)
	api(g, "StretchDIBits", dc, s(x), s(y), s(width), s(height), 0, 0, uintptr(iw), uintptr(ih), ptr(unsafe.Pointer(&pix[0])), ptr(unsafe.Pointer(&h)), 0, 0x00CC0020)
	runtime.KeepAlive(pix)
}
func drawButton(d *drawitem) {
	id := int(d.CtlID)
	c, fg, edge := white, ink, border
	nav := id >= 101 && id <= 106
	primary := id == ID_INSTALL
	base := bg
	if nav {
		base = navy
		c = navy
		edge = navy
		fg = muted
		if id == 101+page {
			c = rgb(38, 39, 42)
			edge = c
			fg = ink
		}
	}
	if primary {
		c = blue
		fg = rgb(19, 19, 20)
		edge = c
	}
	if id == ID_SKIP {
		c = rgb(25, 27, 31)
		edge = border
		fg = ink
	}
	if d.ItemState&4 != 0 {
		c = rgb(34, 36, 41)
		edge = c
		fg = rgb(111, 117, 127)
	} else if d.ItemState&1 != 0 {
		if primary {
			c = rgb(220, 158, 43)
			edge = c
		} else {
			c = rgb(48, 51, 57)
			edge = c
		}
	}
	fill(d.Hdc, d.Rect, base)
	roundBox(d.Hdc, d.Rect, c, edge, 7)
	r := d.Rect
	flags := uintptr(0x20 | 4 | 1)
	if nav {
		r.L += int32(s(15))
		flags = 0x20 | 4
		if id == 101+page {
			fill(d.Hdc, rect{d.Rect.L + int32(s(2)), d.Rect.T + int32(s(10)), d.Rect.L + int32(s(5)), d.Rect.B - int32(s(10))}, blue)
		}
	}
	f := font
	if primary || (nav && id == 101+page) {
		f = bold
	}
	dtext(d.Hdc, buttonText[id], r, f, fg, flags)
	if d.ItemState&0x10 != 0 {
		r = d.Rect
		r.L += 5
		r.T += 5
		r.R -= 5
		r.B -= 5
		api(u, "DrawFocusRect", d.Hdc, ptr(unsafe.Pointer(&r)))
	}
}
func setAlpha(v int) {
	if v < 0 {
		v = 0
	}
	if v > 255 {
		v = 255
	}
	api(u, "SetLayeredWindowAttributes", hwnd, 0, uintptr(v), 2)
}
func endSplash() {
	if !splash || fadePhase >= 2 {
		return
	}
	fadePhase = 2
	fadeStart = time.Now()
}
func showMain() {
	splash = false
	if skipBtn != 0 {
		api(u, "DestroyWindow", skipBtn)
		skipBtn = 0
		delete(buttons, ID_SKIP)
		delete(buttonText, ID_SKIP)
	}
	for i, t := range []string{"순정 게임 한글패치", "FusionFix 호환용 한글패치", "제작진", "프로그램 정보", "설치기 업데이트", "패치노트"} {
		tabBtns[i] = btn(101+i, t, 16, 170+i*48, 238, 42, false)
	}
	if f := detect(); len(f) == 1 {
		savedPath = f[0]
		if fusionPresent(f[0]) {
			page = 1
		}
	}
	render(page)
	api(u, "UpdateWindow", hwnd)
	fadePhase = 3
	fadeStart = time.Now()
}
func fadeTick() {
	now := time.Now()
	switch fadePhase {
	case 0:
		elapsed := now.Sub(splashStart)
		setAlpha(int(elapsed * 255 / (280 * time.Millisecond)))
		if elapsed >= 280*time.Millisecond {
			fadePhase = 1
			fadeStart = now
			setAlpha(255)
		}
	case 1:
		if now.Sub(fadeStart) >= 1550*time.Millisecond {
			endSplash()
		}
	case 2:
		elapsed := now.Sub(fadeStart)
		setAlpha(255 - int(elapsed*255/(260*time.Millisecond)))
		if elapsed >= 260*time.Millisecond {
			setAlpha(0)
			showMain()
		}
	case 3:
		elapsed := now.Sub(fadeStart)
		setAlpha(int(elapsed * 255 / (260 * time.Millisecond)))
		if elapsed >= 260*time.Millisecond {
			setAlpha(255)
			fadePhase = 4
			api(u, "KillTimer", hwnd, 2)
			ex := api(u, "GetWindowLongPtrW", hwnd, ^uintptr(19))
			api(u, "SetWindowLongPtrW", hwnd, ^uintptr(19), ex&^0x80000)
			api(u, "RedrawWindow", hwnd, 0, 0, 0x185)
		}
	}
}
func paintSplash(dc uintptr) {
	fill(dc, rc(0, 0, winW, winH), navy)
	picture(dc, "brand", 420, 125, 160, 160, navy)
	dtext(dc, "GTA IV 한국어 패치", rc(50, 313, 900, 52), large, ink, 0x20|1|4)
	dtext(dc, "All New Korean Patch (ANKP)", rc(50, 373, 900, 27), font, muted, 0x20|1|4)
	dtext(dc, "usezoo", rc(50, 411, 900, 25), small, muted, 0x20|1|4)
	picture(dc, "rockstar", 417, 552, 34, 32, navy)
	picture(dc, "north", 467, 552, 34, 32, navy)
	picture(dc, "gta", 517, 543, 58, 48, navy)
	dtext(dc, "비공식 커뮤니티 패치", rc(50, 614, 900, 22), small, muted, 0x20|1)
}
func paintMain(dc uintptr) {
	fill(dc, rc(0, 0, winW, winH), bg)
	fill(dc, rc(0, 0, 270, winH), navy)
	fill(dc, rc(270, 0, 1, winH), border)
	picture(dc, "brand", 24, 27, 60, 60, navy)
	dtext(dc, "GTA IV · ANKP", rc(96, 31, 160, 31), brand, ink, 0x20)
	dtext(dc, "한국어 패치", rc(96, 63, 160, 24), font, muted, 0x20)
	fill(dc, rc(24, 119, 222, 1), border)
	dtext(dc, "설치 및 관리", rc(28, 139, 210, 22), small, muted, 0x20)
	dtext(dc, "All New Korean Patch", rc(26, 580, 215, 22), small, muted, 0x20)
	dtext(dc, "usezoo  ·  v1.6.4", rc(26, 610, 215, 24), font, ink, 0x20)
	if page < 2 {
		fill(dc, rc(306, 124, 658, 1), border)
		fill(dc, rc(306, 192, 430, 41), white)
		fill(dc, rc(306, 288, 658, 1), border)
		fill(dc, rc(306, 464, 658, 1), border)
		fill(dc, rc(306, 527, 658, 94), white)
	} else if page < 4 {
		fill(dc, rc(306, 124, 658, 1), border)
		picture(dc, "rockstar", 308, 143, 41, 38, bg)
		picture(dc, "north", 366, 143, 41, 38, bg)
		picture(dc, "gta", 423, 134, 70, 55, bg)
		dtext(dc, "Rockstar Games / Rockstar North", rc(516, 148, 446, 25), small, muted, 0x20)
		fill(dc, rc(306, 199, 658, 354), white)
	} else {
		fill(dc, rc(306, 124, 658, 1), border)
		if page == 5 {
			fill(dc, rc(306, 144, 658, 414), white)
		} else {
			fill(dc, rc(306, 358, 658, 100), white)
		}
	}
	dtext(dc, "비공식 개인 수정판 · Rockstar Games 공식 설치기가 아닙니다.", rc(306, 644, 658, 18), micro, muted, 0x20)
}
func redraw() {
	api(u, "InvalidateRect", hwnd, 0, 1)
	for _, b := range tabBtns {
		if b != 0 {
			api(u, "InvalidateRect", b, 0, 1)
		}
	}
}

var savedPath = ""

func render(p int) {
	if busy {
		return
	}
	if edit != 0 {
		savedPath = getText(edit)
	}
	for id := range buttons {
		if id >= 201 {
			delete(buttons, id)
			delete(buttonText, id)
		}
	}
	for _, h := range controls {
		api(u, "DestroyWindow", h)
	}
	controls = nil
	edit = 0
	logBox = 0
	progress = 0
	status = 0
	page = p
	redraw()
	if p == 4 {
		renderUpdate()
		return
	}
	if p == 5 {
		label("업데이트 패치노트", 306, 40, 658, 45, large)
		label("ANKP 버전별 변경 기록", 306, 91, 658, 24, small)
		box(patchNotes, 306, 144, 658, 414, true, true)
		btn(ID_RELEASE_PAGE, "GitHub Releases 열기", 306, 581, 658, 40, true)
		return
	}
	if p == 2 {
		label("제작진", 306, 40, 658, 45, large)
		label("ANKP와 원본 한국어 패치의 기여자", 306, 91, 658, 24, small)
		box(credits, 306, 199, 658, 354, true, true)
		btn(ID_MYREPO, "usezoo GitHub", 306, 571, 208, 43, true)
		btn(ID_REPO, "원본 한글패치", 530, 571, 208, 43, true)
		btn(ID_FFREPO, "FusionFix", 754, 571, 210, 43, true)
		return
	}
	if p == 3 {
		label("프로그램 정보", 306, 40, 658, 45, large)
		label("ANKP Installer 1.6.4", 306, 91, 658, 24, small)
		box(info+"\n\n현재 글꼴 상태: "+fontStatus, 306, 199, 658, 354, true, true)
		btn(ID_ADMIN, "관리자 권한으로 다시 실행", 306, 571, 318, 43, true)
		btn(ID_FONTREPO, "Pretendard 글꼴", 640, 571, 324, 43, true)
		return
	}
	title := "순정 게임 한글패치"
	sub := "FusionFix를 사용하지 않는 GTA IV 설치 환경"
	modeText := "기존 파일을 백업하고 순정 게임용 패치를 설치합니다."
	if p == 1 {
		title = "FusionFix 호환용 한글패치"
		sub = "FusionFix가 이미 설치된 GTA IV 환경"
		modeText = "FusionFix 본체는 포함하지 않습니다. 먼저 설치해 주세요."
	}
	label(title, 306, 40, 658, 45, large)
	label(sub, 306, 91, 658, 24, small)
	label("게임 설치 폴더", 306, 151, 658, 27, bold)
	edit = box(savedPath, 306, 192, 430, 41, false, false)
	btn(ID_BROWSE, "찾기", 747, 192, 85, 41, true)
	btn(ID_AUTO, "자동 감지", 843, 192, 121, 41, true)
	pathStatus = label("", 306, 245, 658, 25, small)
	label("설치 및 복구", 306, 309, 658, 27, bold)
	label(modeText, 306, 343, 658, 25, small)
	installBtn = btn(ID_INSTALL, "한글패치 설치", 306, 387, 321, 48, true)
	removeBtn = btn(ID_REMOVE, "제거 / 복구", 643, 387, 321, 48, true)
	label("작업 기록", 306, 481, 200, 26, bold)
	status = label("설치 대기 중", 520, 482, 270, 24, small)
	btn(ID_BACKUP, "백업 폴더", 835, 478, 129, 31, true)
	progress = makeCtrl("msctls_progress32", "", 0, 0, 306, 516, 658, 4, 0, font, true)
	api(u, "SendMessageW", progress, 0x406, 0, 100)
	api(u, "SendMessageW", progress, 0x409, 0, blue)
	api(u, "SendMessageW", progress, 0x2001, 0, border)
	logBox = box(logs, 306, 527, 658, 94, true, true)
	checkPath()
}

const credits = `제작 / All New Korean Patch 및 설치 프로그램
usezoo — 개인 통합 수정판 · 설치 프로그램
https://github.com/UseTheZoo

최신 통합 한국어 패치
우민 (UMIN / umin135) — IV_KR 통합 및 개선

기존 GTA IV 본편 한국어 패치
촌닭투, 베타겜 참여 번역진
김성원, 남원석, 메이츠키, 박인호, 박종호, 배환, 서형욱, 신현빈, 신현우, 안상은, 이승규, 장선우, 정인수, 주가드, 최광성, 하루, 하얀간장, 하창우, HR, IL JU KIM, Jason_, KOSMOS, Kwon Yoo

The Lost and Damned
번역: 다스 루저, 김철영, CBmassmatic, 이홍기, 류윤식, S.A.S, 윤장원
패치 제작: 촌닭투 / 테스트: Kazanell, Alptraum, winay

The Ballad of Gay Tony
주관: 레갈마인드
번역: 탄스69, 푸우사마, 레스터(이홍기), 돞돞, 루아, 레갈마인드, 레베라스, 다스루저, 레글라스, 게이로드
검수: 스카라, 바버, 허스드, 그저웃지요, 래커, 코코넛들
번역 감수: 레스터 / 기술: 쩌새

기타 프로젝트
FusionFix: ThirteenAG 및 프로젝트 기여자
ASI Loader: Ultimate ASI Loader 프로젝트 기여자
게임 원작: Rockstar Games / Rockstar North
Pretendard: 길형진 (Kil Hyung-jin) · SIL Open Font License 1.1
https://github.com/orioncactus/pretendard

출처: https://github.com/umin135/IV_KR 의 크레딧
원본 번역과 기술에 대한 공로는 각 제작자에게 있습니다. 본 프로그램은 공식 배포판이 아닙니다.`
const info = `설치기 버전 1.6.4 | 오프라인 통합 설치기
설치기 업데이트 탭: 공개/비공개 GitHub Releases 지원. 토큰 저장 후 Windows에서 재조회합니다. 저장 상태와 GitHub 인증 상태를 별도로 표시하며 요청할 때만 최신 버전을 조회합니다.
제작: usezoo · https://github.com/UseTheZoo
글꼴: Pretendard 1.3.9 내장 (메모리 등록)
라이선스: SIL Open Font License 1.1
디지털 서명: 미서명 빌드 (코드 서명 인증서 필요)

본편, TLAD, TBoGT 지원. 미션명 누락 수정 및 순정 로딩 영문 문구를 내장했습니다.
· 미션명 추가 영문 복원: 본편 97개, TLAD 25개, TBoGT 106개 (1.4)\n· 1.6.3: One Last Thing... 미션 시작 제목 추가 영문 복원
· 1.6.4: 부가 미션 및 레이스 제목 278개 추가 영문 복원\n· 기존 설치기 1.0~1.6.3 설치 파일 검증 후 변경 텍스트 데이터만 업데이트
· 순정 게임 한글패치: 순정 게임용, 원본 파일 및 ASI 로더 포함
· FusionFix 호환용 한글패치: FusionFix 설치 환경용, update 폴더 방식
· 미션명 영어 복원, 선택적 Noto Sans, 차량명 정렬 v2, 이메일 WebFix

설치 전 기존 파일을 이전 버전과 호환되는 백업 폴더에 저장합니다. 이 프로그램으로 설치한 파일만 복구/제거합니다. 설치 후 외부에서 변경된 파일이 있으면 보호를 위해 제거를 중단합니다.

게임 실행 파일과 세이브 데이터는 수정하지 않습니다. FusionFix 본체를 설치하거나 업데이트하지 않습니다. 게임 언어는 English로 유지하세요.

FusionFix용은 기존 사용자 테스트 환경 기준이며 Vanilla 실제 게임 실행은 미검증입니다. 게임 업데이트 이후 호환성에 주의하세요. 이 설치기 자체도 Windows에서 직접 실행 검증하지 않았습니다.

개인 재설치용입니다. 원본 패치의 배포 조건을 확인한 후 공유하세요.

로고: 사용자 제공 태극 로고, 게임 화면에서 발췌한 Rockstar Games 및 GTA IV 표식, Rockstar North 색상 재현 표식. 상표권은 각 권리자에게 있습니다.`

func lineEnd(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n")
}
func notice(t string, flags uintptr) uintptr {
	return api(u, "MessageBoxW", hwnd, w(t), w("GTA IV · ANKP Installer"), flags)
}
func checkPath() {
	if edit == 0 {
		return
	}
	r, e := gameRoot(getText(edit))
	if e != nil {
		setText(pathStatus, "GTAIV.exe가 있는 폴더를 지정하세요.")
		api(u, "EnableWindow", installBtn, 0)
		api(u, "EnableWindow", removeBtn, 0)
		return
	}
	ff := fusionPresent(r)
	text := "게임 발견 · Vanilla 환경"
	if ff {
		text = "게임 발견 · FusionFix 환경"
	}
	rec := exists(recordPath(r))
	up := false
	if rec {
		mode := "vanilla"
		if page == 1 {
			mode = "fusionfix"
		}
		up = canUpgrade(r, mode)
		if up {
			text += " · 업데이트 가능"
		} else {
			text += " · 설치 기록 있음"
		}
	}
	if ff != (page == 1) {
		text += " · 선택한 탭과 불일치"
	}
	setText(pathStatus, text)
	if !busy {
		api(u, "EnableWindow", installBtn, boolv((!rec || up) && ff == (page == 1)))
		api(u, "EnableWindow", removeBtn, boolv(rec))
	}
}
func boolv(v bool) uintptr {
	if v {
		return 1
	}
	return 0
}
func appendLog(t string) {
	logs += t + "\r\n"
	if len(logs) > 30000 {
		logs = logs[len(logs)-25000:]
	}
	if logBox != 0 {
		setText(logBox, logs)
		api(u, "SendMessageW", logBox, 0xB1, ^uintptr(0), ^uintptr(0))
		api(u, "SendMessageW", logBox, 0xB7, 0, 0)
	}
}
func shellOpen(p string) { api(sh, "ShellExecuteW", hwnd, w("open"), w(p), 0, 0, 1) }
func browse() {
	var display [260]uint16
	type BI struct {
		Owner, Root, Display, Title uintptr
		Flags                       uint32
		Callback, Param             uintptr
		Image                       int32
	}
	b := BI{Owner: hwnd, Display: ptr(unsafe.Pointer(&display[0])), Title: w("GTAIV.exe가 있는 게임 폴더 선택"), Flags: 0x41}
	pidl := api(sh, "SHBrowseForFolderW", ptr(unsafe.Pointer(&b)))
	if pidl != 0 {
		var buf [32768]uint16
		if api(sh, "SHGetPathFromIDListW", pidl, ptr(unsafe.Pointer(&buf[0]))) != 0 {
			setText(edit, syscall.UTF16ToString(buf[:]))
		}
		api(ole, "CoTaskMemFree", pidl)
	}
	checkPath()
}
func regValue(root syscall.Handle, path, name string) string {
	var h syscall.Handle
	sp, _ := syscall.UTF16PtrFromString(path)
	if syscall.RegOpenKeyEx(root, sp, 0, 0x20019, &h) != nil {
		return ""
	}
	defer syscall.RegCloseKey(h)
	np, _ := syscall.UTF16PtrFromString(name)
	var typ, n uint32
	if syscall.RegQueryValueEx(h, np, nil, &typ, nil, &n) != nil || n == 0 || n > 65536 {
		return ""
	}
	b := make([]uint16, (n+1)/2)
	if syscall.RegQueryValueEx(h, np, nil, &typ, (*byte)(unsafe.Pointer(&b[0])), &n) != nil {
		return ""
	}
	return syscall.UTF16ToString(b)
}
func detect() []string {
	var candidates []string
	for _, pf := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramW6432")} {
		if pf != "" {
			candidates = append(candidates, filepath.Join(pf, "Rockstar Games", "Grand Theft Auto IV"), filepath.Join(pf, "Steam", "steamapps", "common", "Grand Theft Auto IV", "GTAIV"))
		}
	}
	for _, base := range []string{`SOFTWARE\Rockstar Games\Grand Theft Auto IV`, `SOFTWARE\WOW6432Node\Rockstar Games\Grand Theft Auto IV`, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\Steam App 12210`, `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\Steam App 12210`} {
		for _, key := range []string{"InstallFolder", "InstallLocation", "InstallPath"} {
			if v := regValue(syscall.HKEY_LOCAL_MACHINE, base, key); v != "" {
				candidates = append(candidates, v)
			}
		}
	}
	steam := regValue(syscall.HKEY_CURRENT_USER, `Software\Valve\Steam`, "SteamPath")
	if steam != "" {
		candidates = append(candidates, filepath.Join(steam, "steamapps", "common", "Grand Theft Auto IV", "GTAIV"))
		if b, e := os.ReadFile(filepath.Join(steam, "steamapps", "libraryfolders.vdf")); e == nil {
			for _, m := range regexp.MustCompile(`"path"\s*"([^"]+)"`).FindAllStringSubmatch(string(b), -1) {
				p := strings.ReplaceAll(m[1], `\\`, `\`)
				candidates = append(candidates, filepath.Join(p, "steamapps", "common", "Grand Theft Auto IV", "GTAIV"))
			}
		}
	}
	seen := map[string]bool{}
	var found []string
	for _, v := range candidates {
		if r, e := gameRoot(v); e == nil && !seen[strings.ToLower(r)] {
			seen[strings.ToLower(r)] = true
			found = append(found, r)
		}
	}
	return found
}
func auto() {
	f := detect()
	if len(f) == 0 {
		notice("자동으로 찾지 못했습니다. [찾기]로 게임 폴더를 지정하세요.", 0x40)
		return
	}
	if len(f) > 1 {
		for _, r := range f {
			if notice("이 게임에 설치하시겠습니까?\n\n"+r, 0x24) == 6 {
				setText(edit, r)
				checkPath()
				return
			}
		}
		return
	}
	setText(edit, f[0])
	checkPath()
}
func running() bool {
	type pe struct {
		Size, Usage, PID        uint32
		Heap                    uintptr
		Module, Threads, Parent uint32
		Pri                     int32
		Flags                   uint32
		Exe                     [260]uint16
	}
	h := api(k, "CreateToolhelp32Snapshot", 2, 0)
	if h == ^uintptr(0) {
		return true
	}
	defer api(k, "CloseHandle", h)
	var p pe
	p.Size = uint32(unsafe.Sizeof(p))
	for ok := api(k, "Process32FirstW", h, ptr(unsafe.Pointer(&p))); ok != 0; ok = api(k, "Process32NextW", h, ptr(unsafe.Pointer(&p))) {
		if strings.EqualFold(syscall.UTF16ToString(p.Exe[:]), "GTAIV.exe") {
			return true
		}
	}
	return false
}
func startJob(remove bool) {
	if busy {
		return
	}
	root, e := gameRoot(getText(edit))
	if e != nil {
		notice(e.Error(), 0x30)
		return
	}
	if running() {
		notice("GTA IV를 종료한 뒤 다시 시도하세요.", 0x30)
		return
	}
	if !remove {
		h, e := fileHash(filepath.Join(root, "GTAIV.exe"))
		if e != nil {
			notice(e.Error(), 0x10)
			return
		}
		if h != gameHash {
			if notice("테스트에 사용한 게임 실행 파일과 해시가 다릅니다. 업데이트 또는 다른 빌드에서 패치가 작동하지 않을 수 있습니다. 계속할까요?", 0x34) != 6 {
				return
			}
		}
	}
	action := "한국어 패치를 설치하고 기존 파일을 백업할까요?"
	if remove {
		action = "이 설치기의 기록으로 원본 파일을 복구할까요?"
	} else if exists(recordPath(root)) {
		action = "이전 ANKP의 변경된 텍스트 파일을 업데이트할까요? 기존 원본 백업은 유지됩니다."
	}
	if notice(action+"\n\n"+root, 0x24) != 6 {
		return
	}
	busy = true
	for _, h := range buttons {
		api(u, "EnableWindow", h, 0)
	}
	api(u, "EnableWindow", edit, 0)
	logs = ""
	setText(logBox, "")
	setText(status, "작업 중…")
	api(u, "SendMessageW", progress, 0x402, 0, 0)
	jobDone = make(chan error, 1)
	jobLog = make(chan string, 128)
	jobProgress = make(chan int, 128)
	mode := "vanilla"
	if page == 1 {
		mode = "fusionfix"
	}
	go func() {
		l := func(t string) { jobLog <- t }
		p := func(v int) { jobProgress <- v }
		if remove {
			jobDone <- uninstall(root, l, p)
		} else {
			jobDone <- install(root, mode, l, p)
		}
	}()
	api(u, "SetTimer", hwnd, 1, 70, 0)
}
func timer() {
	if !busy {
		return
	}
	for {
		select {
		case t := <-jobLog:
			appendLog(t)
		case n := <-jobProgress:
			api(u, "SendMessageW", progress, 0x402, uintptr(n), 0)
			setText(status, fmt.Sprintf("처리 중 · %d%%", n))
		case e := <-jobDone:
			for len(jobLog) > 0 {
				appendLog(<-jobLog)
			}
			for len(jobProgress) > 0 {
				n := <-jobProgress
				api(u, "SendMessageW", progress, 0x402, uintptr(n), 0)
			}
			busy = false
			api(u, "KillTimer", hwnd, 1)
			for _, h := range buttons {
				api(u, "EnableWindow", h, 1)
			}
			api(u, "EnableWindow", edit, 1)
			checkPath()
			if e != nil {
				appendLog("오류 · " + e.Error())
				setText(status, "작업 실패 · 로그 확인")
				notice(e.Error()+"\n\n권한 오류라면 정보 탭에서 관리자 권한으로 다시 실행하세요.", 0x10)
			} else {
				setText(status, "완료 · 100%")
				notice("작업이 완료되었습니다. 게임 언어는 English로 유지하세요.", 0x40)
			}
			return
		default:
			return
		}
	}
}
func isEditControl(h uintptr) bool {
	var b [32]uint16
	api(u, "GetClassNameW", h, ptr(unsafe.Pointer(&b[0])), 32)
	return strings.EqualFold(syscall.UTF16ToString(b[:]), "Edit")
}
func wndproc(h uintptr, m uint32, wp, lp uintptr) uintptr {
	switch m {
	case 0x14:
		return 1
	case 0xF:
		var p paintstruct
		dc := api(u, "BeginPaint", h, ptr(unsafe.Pointer(&p)))
		if splash {
			paintSplash(dc)
		} else {
			paintMain(dc)
		}
		api(u, "EndPaint", h, ptr(unsafe.Pointer(&p)))
		return 0
	case WM_DRAWITEM:
		drawButton((*drawitem)(unsafe.Pointer(lp)))
		return 1
	case WM_CTLCOLORSTATIC:
		api(g, "SetTextColor", wp, ink)
		api(g, "SetBkColor", wp, bg)
		if lp == logBox || (page >= 2 && lp != 0 && isEditControl(lp)) {
			api(g, "SetBkColor", wp, white)
			return whiteBrush
		}
		return bgBrush
	case WM_CTLCOLOREDIT:
		api(g, "SetTextColor", wp, ink)
		api(g, "SetBkColor", wp, white)
		return whiteBrush
	case WM_COMMAND:
		id := int(wp & 0xffff)
		if splash {
			if id == ID_SKIP {
				endSplash()
			}
			return 0
		}
		if edit != 0 && lp == edit && wp>>16 == 0x300 {
			checkPath()
			return 0
		}
		if busy {
			return 0
		}
		switch id {
		case ID_VAN, ID_FF, ID_CRED, ID_INFO, ID_UPDATE_TAB, ID_PATCH_NOTES:
			render(id - 101)
		case ID_CHECK_UPDATE:
			if wp>>16 == 0 {
				beginUpdateJob(false)
			}
		case ID_APPLY_UPDATE:
			if wp>>16 == 0 {
				beginUpdateJob(true)
			}
		case ID_RELEASE_PAGE:
			shellOpen(releasePage)
		case ID_SAVE_TOKEN:
			if wp>>16 == 0 {
				saveAuth()
			}
		case ID_DELETE_TOKEN:
			if wp>>16 == 0 {
				clearAuth()
			}
		case ID_REFRESH_TOKEN:
			if wp>>16 == 0 {
				checkStoredAuth()
			}
		case ID_TOKEN_PAGE:
			shellOpen("https://github.com/settings/personal-access-tokens/new")
		case ID_BROWSE:
			browse()
		case ID_AUTO:
			auto()
		case ID_INSTALL:
			startJob(false)
		case ID_REMOVE:
			startJob(true)
		case ID_BACKUP:
			if r, e := gameRoot(getText(edit)); e == nil {
				p := filepath.Join(r, backupFolder)
				if exists(p) {
					shellOpen(p)
				} else {
					notice("아직 백업 폴더가 없습니다.", 0x40)
				}
			}
		case ID_MYREPO:
			shellOpen("https://github.com/UseTheZoo")
		case ID_FONTREPO:
			shellOpen("https://github.com/orioncactus/pretendard/releases")
		case ID_REPO:
			shellOpen("https://github.com/umin135/IV_KR")
		case ID_FFREPO:
			shellOpen("https://github.com/ThirteenAG/GTAIV.EFLC.FusionFix/releases")
		case ID_ADMIN:
			exe, _ := os.Executable()
			r := api(sh, "ShellExecuteW", hwnd, w("runas"), w(exe), 0, 0, 1)
			if r > 32 {
				api(u, "DestroyWindow", h)
			} else {
				notice("관리자 권한 실행이 취소되었거나 실패했습니다.", 0x30)
			}
		}
		return 0
	case WM_UPDATE_DONE:
		updateTick()
		return 0
	case WM_TIMER:
		if wp == 3 {
			updateTick()
			return 0
		}
		if wp == 2 {
			fadeTick()
			return 0
		}
		timer()
		return 0
	case 0x100:
		if splash && wp == 27 {
			endSplash()
			return 0
		}
	case 0x10:
		if busy {
			notice("작업 중에는 종료할 수 없습니다.", 0x30)
			return 0
		}
		api(u, "DestroyWindow", h)
		return 0
	case 2:
		api(u, "PostQuitMessage", 0)
		return 0
	}
	return api(u, "DefWindowProcW", h, uintptr(m), wp, lp)
}
func isReparse(p string) bool {
	a := api(k, "GetFileAttributesW", w(p))
	return a != 0xffffffff && a&0x400 != 0
}
func replaceFile(a, b string) error {
	r, _, e := k.NewProc("MoveFileExW").Call(w(a), w(b), 1|8)
	if r == 0 {
		return e
	}
	return nil
}
func main() {
	runtime.LockOSThread()
	api(u, "SetProcessDPIAware")
	dc := api(u, "GetDC", 0)
	if v := api(g, "GetDeviceCaps", dc, 88); v >= 96 && v <= 240 {
		dpi = int(v)
	}
	api(u, "ReleaseDC", 0, dc)
	var work rect
	if api(u, "SystemParametersInfoW", 0x30, 0, ptr(unsafe.Pointer(&work)), 0) != 0 {
		maxD := int(work.R-work.L) * 96 / (winW + 30)
		if q := int(work.B-work.T) * 96 / (winH + 47); q < maxD {
			maxD = q
		}
		if maxD < dpi && maxD >= 70 {
			dpi = maxD
		}
	}
	api(ole, "CoInitializeEx", 0, 2)
	defer api(ole, "CoUninitialize")
	api(com, "InitCommonControls")
	inst = api(k, "GetModuleHandleW", 0)
	bgBrush = api(g, "CreateSolidBrush", bg)
	whiteBrush = api(g, "CreateSolidBrush", white)
	navBrush = api(g, "CreateSolidBrush", navy)
	// Register private fonts before creating GDI font handles. No system install.
	registerPrivateFonts()
	defer releasePrivateFonts()
	probe := fontMake(15, 400)
	fdc := api(u, "GetDC", 0)
	oldFont := api(g, "SelectObject", fdc, probe)
	var face [128]uint16
	api(g, "GetTextFaceW", fdc, 128, ptr(unsafe.Pointer(&face[0])))
	if !strings.Contains(strings.ToLower(syscall.UTF16ToString(face[:])), "pretendard") {
		fontFamily = "맑은 고딕"
		fontStatus += " · 글꼴 선택 실패: 맑은 고딕 대체"
	}
	api(g, "SelectObject", fdc, oldFont)
	api(u, "ReleaseDC", 0, fdc)
	api(g, "DeleteObject", probe)
	font = fontMake(16, 400)
	small = fontMake(14, 400)
	bold = fontMake(16, 600)
	large = fontMake(30, 600)
	brand = fontMake(24, 600)
	micro = fontMake(11, 500)
	hero = fontMake(55, 700)
	loadArt()
	cls := syscall.StringToUTF16Ptr("ANKPInstaller")
	wc := wndclass{Size: uint32(unsafe.Sizeof(wndclass{})), Proc: syscall.NewCallback(wndproc), Instance: inst, Cursor: api(u, "LoadCursorW", 0, 32512), Icon: api(u, "LoadIconW", inst, 1), IconSm: api(u, "LoadImageW", inst, 1, 1, 16, 16, 0), Background: bgBrush, Class: uintptr(unsafe.Pointer(cls))}
	if api(u, "RegisterClassExW", ptr(unsafe.Pointer(&wc))) == 0 {
		return
	}
	r := rc(0, 0, winW, winH)
	style := uintptr(0x00CA0000)
	api(u, "AdjustWindowRect", ptr(unsafe.Pointer(&r)), style, 0)
	ww := uintptr(r.R - r.L)
	hh := uintptr(r.B - r.T)
	hwnd = api(u, "CreateWindowExW", 0x80000, uintptr(unsafe.Pointer(cls)), w("GTA IV 한국어 패치 · ANKP Installer 1.6.4"), style, 0x80000000, 0x80000000, ww, hh, 0, 0, inst, 0)
	if hwnd == 0 {
		return
	}
	// Use a dark native caption on Windows builds supporting DWM immersive dark mode.
	dw := syscall.NewLazyDLL("dwmapi.dll")
	pr := dw.NewProc("DwmSetWindowAttribute")
	if pr.Find() == nil {
		v := int32(1)
		pr.Call(hwnd, 20, ptr(unsafe.Pointer(&v)), 4)
	}
	if icon := api(u, "LoadIconW", inst, 1); icon != 0 {
		api(u, "SendMessageW", hwnd, 0x80, 1, icon)
		api(u, "SendMessageW", hwnd, 0x80, 0, icon)
	}
	// Center window on working area.
	if work.R > work.L {
		api(u, "SetWindowPos", hwnd, 0, uintptr(int32(work.L+(work.R-work.L-int32(ww))/2)), uintptr(int32(work.T+(work.B-work.T-int32(hh))/2)), 0, 0, 0x15)
	}
	skipBtn = btn(ID_SKIP, "건너뛰기", 851, 25, 117, 36, false)
	splashStart = time.Now()
	setAlpha(0)
	api(u, "SetTimer", hwnd, 2, 16, 0)

	api(u, "ShowWindow", hwnd, 5)
	api(u, "UpdateWindow", hwnd)
	var message msg
	for api(u, "GetMessageW", ptr(unsafe.Pointer(&message)), 0, 0, 0) > 0 {
		if splash && message.M == 0x100 && message.W == 27 {
			endSplash()
			continue
		}
		if api(u, "IsDialogMessageW", hwnd, ptr(unsafe.Pointer(&message))) == 0 {
			api(u, "TranslateMessage", ptr(unsafe.Pointer(&message)))
			api(u, "DispatchMessageW", ptr(unsafe.Pointer(&message)))
		}
	}
}
