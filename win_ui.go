//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	uxtheme  = syscall.NewLazyDLL("uxtheme.dll")
	wtsapi32 = syscall.NewLazyDLL("wtsapi32.dll")

	pGetKeyState          = user32.NewProc("GetKeyState")
	pGetDoubleClickTime   = user32.NewProc("GetDoubleClickTime")
	pGetModuleHandleW    = kernel32.NewProc("GetModuleHandleW")
	pGlobalAlloc         = kernel32.NewProc("GlobalAlloc")
	pGlobalFree          = kernel32.NewProc("GlobalFree")
	pGlobalLock          = kernel32.NewProc("GlobalLock")
	pGlobalUnlock        = kernel32.NewProc("GlobalUnlock")
	pCreateMutexW        = kernel32.NewProc("CreateMutexW")
	pCloseHandle         = kernel32.NewProc("CloseHandle")
	pOpenClipboard       = user32.NewProc("OpenClipboard")
	pCloseClipboard      = user32.NewProc("CloseClipboard")
	pEmptyClipboard      = user32.NewProc("EmptyClipboard")
	pGetClipboardData    = user32.NewProc("GetClipboardData")
	pSetClipboardData    = user32.NewProc("SetClipboardData")
	pGetClipboardSeqNo   = user32.NewProc("GetClipboardSequenceNumber")
	pKeybdEvent          = user32.NewProc("keybd_event")
	pRegisterHotKey      = user32.NewProc("RegisterHotKey")
	pUnregisterHotKey    = user32.NewProc("UnregisterHotKey")
	pRegisterClassExW    = user32.NewProc("RegisterClassExW")
	pCreateWindowExW     = user32.NewProc("CreateWindowExW")
	pDefWindowProcW      = user32.NewProc("DefWindowProcW")
	pDestroyWindow       = user32.NewProc("DestroyWindow")
	pShowWindow          = user32.NewProc("ShowWindow")
	pUpdateWindow        = user32.NewProc("UpdateWindow")
	pInvalidateRect      = user32.NewProc("InvalidateRect")
	pSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	pGetForegroundWindow = user32.NewProc("GetForegroundWindow")
	pSetWindowTextW       = user32.NewProc("SetWindowTextW")
	pGetWindowTextW       = user32.NewProc("GetWindowTextW")
	pGetWindowTextLengthW = user32.NewProc("GetWindowTextLengthW")
	pRegisterWindowMsgW   = user32.NewProc("RegisterWindowMessageW")
	pMonitorFromPoint     = user32.NewProc("MonitorFromPoint")
	pGetMonitorInfoW      = user32.NewProc("GetMonitorInfoW")
	pDestroyIcon          = user32.NewProc("DestroyIcon")
	pSetFocus            = user32.NewProc("SetFocus")
	pGetMessageW         = user32.NewProc("GetMessageW")
	pTranslateMessage    = user32.NewProc("TranslateMessage")
	pDispatchMessageW    = user32.NewProc("DispatchMessageW")
	pPostQuitMessage     = user32.NewProc("PostQuitMessage")
	pPostMessageW        = user32.NewProc("PostMessageW")
	pLoadIconW           = user32.NewProc("LoadIconW")
	pLoadCursorW         = user32.NewProc("LoadCursorW")
	pGetCursorPos        = user32.NewProc("GetCursorPos")
	pGetCursorInfo       = user32.NewProc("GetCursorInfo")
	pGetSystemMetrics    = user32.NewProc("GetSystemMetrics")
	pMoveWindow          = user32.NewProc("MoveWindow")
	pSendMessageW        = user32.NewProc("SendMessageW")
	pReleaseCapture      = user32.NewProc("ReleaseCapture")
	pShowScrollBar       = user32.NewProc("ShowScrollBar")
	pCreatePopupMenu     = user32.NewProc("CreatePopupMenu")
	pAppendMenuW         = user32.NewProc("AppendMenuW")
	pTrackPopupMenu      = user32.NewProc("TrackPopupMenu")
	pDestroyMenu         = user32.NewProc("DestroyMenu")
	pMessageBoxW         = user32.NewProc("MessageBoxW")
	pSetWindowsHookExW   = user32.NewProc("SetWindowsHookExW")
	pUnhookWindowsHookEx = user32.NewProc("UnhookWindowsHookEx")
	pCallNextHookEx      = user32.NewProc("CallNextHookEx")
	pGetWindowRect       = user32.NewProc("GetWindowRect")
	pGetClientRect       = user32.NewProc("GetClientRect")
	pIsWindowVisible     = user32.NewProc("IsWindowVisible")
	pSetTimer            = user32.NewProc("SetTimer")
	pKillTimer           = user32.NewProc("KillTimer")
	pBeginPaint          = user32.NewProc("BeginPaint")
	pEndPaint            = user32.NewProc("EndPaint")
	pFillRect            = user32.NewProc("FillRect")
	pDrawTextW           = user32.NewProc("DrawTextW")
	pGetDC               = user32.NewProc("GetDC")
	pReleaseDC           = user32.NewProc("ReleaseDC")
	pSetProcessDPIAware  = user32.NewProc("SetProcessDPIAware")
	pSetProcessDpiCtx    = user32.NewProc("SetProcessDpiAwarenessContext")
	pGetGUIThreadInfo    = user32.NewProc("GetGUIThreadInfo")
	pShellNotifyIconW    = shell32.NewProc("Shell_NotifyIconW")
	pSetWindowTheme      = uxtheme.NewProc("SetWindowTheme")
	pCreateFontW         = gdi32.NewProc("CreateFontW")
	pCreateSolidBrush    = gdi32.NewProc("CreateSolidBrush")
	pSetBkMode           = gdi32.NewProc("SetBkMode")
	pSetBkColor          = gdi32.NewProc("SetBkColor")
	pSetTextColor        = gdi32.NewProc("SetTextColor")
	pSelectObject        = gdi32.NewProc("SelectObject")
	pDeleteObject        = gdi32.NewProc("DeleteObject")
	pCreateCompatibleDC  = gdi32.NewProc("CreateCompatibleDC")
	pDeleteDC            = gdi32.NewProc("DeleteDC")
	pCreateBitmap        = gdi32.NewProc("CreateBitmap")
	pCreateIconIndirect  = user32.NewProc("CreateIconIndirect")
	pCreateRoundRectRgn  = gdi32.NewProc("CreateRoundRectRgn")
	pSetWindowRgn        = user32.NewProc("SetWindowRgn")
	pCreatePen           = gdi32.NewProc("CreatePen")
	pRoundRect           = gdi32.NewProc("RoundRect")
	pMoveToEx            = gdi32.NewProc("MoveToEx")
	pLineTo              = gdi32.NewProc("LineTo")
	pWtsRegSessionNotif  = wtsapi32.NewProc("WTSRegisterSessionNotification")
	pWtsUnregSession     = wtsapi32.NewProc("WTSUnRegisterSessionNotification")
)

var debugSelectionLog bool

const (
	cfUnicodeText  = 13
	gmemMoveable   = 0x0002
	keyeventfKeyUp = 0x0002

	modAlt     = 0x0001
	modControl = 0x0002
	modShift   = 0x0004
	modWin     = 0x0008

	whMouseLL = 14

	wmDestroy       = 0x0002
	wmSize          = 0x0005
	wmActivate      = 0x0006
	wmPaint         = 0x000F
	wmClose         = 0x0010
	wmMouseActivate = 0x0021
	wmGetMinMaxInfo = 0x0024
	wmDrawItem      = 0x002B
	wmMeasureItem   = 0x002C
	wmSetFont       = 0x0030
	wmNcHitTest     = 0x0084
	wmNcLButtonDown = 0x00A1
	wmCommand       = 0x0111
	wmTimer         = 0x0113
	wmCtlColorEdit  = 0x0133
	wmCtlColorList  = 0x0134
	wmCtlColorStat   = 0x0138
	wmMouseMove      = 0x0200
	wmLButtonDown    = 0x0201
	wmLButtonUp      = 0x0202
	wmRButtonUp      = 0x0205
	wmPowerBroadcast = 0x0218
	wmWtsSessionChg  = 0x02B1
	wmHotkey         = 0x0312
	wmUser          = 0x0400
	wmTray          = wmUser + 1
	wmShowBadge     = wmUser + 2
	wmHideBadge     = wmUser + 3
	wmBadgeClick    = wmUser + 4
	wmTranslateDone = wmUser + 5
	wmCheckSel      = wmUser + 6
	wmCopyReady     = wmUser + 7
	wmDragStart     = wmUser + 8

	htCaption     = 2
	htLeft        = 10
	htRight       = 11
	htTop         = 12
	htTopLeft     = 13
	htTopRight    = 14
	htBottom      = 15
	htBottomLeft  = 16
	htBottomRight = 17

	defaultPopupW = 540
	defaultPopupH = 256
	minPopupW     = 450
	minPopupH     = 180
	resizeGripPx  = 8

	wsPopup        = 0x80000000
	wsChild        = 0x40000000
	wsVisible      = 0x10000000
	wsVScroll      = 0x00200000
	wsTabStop      = 0x00010000
	wsClipChildren = 0x02000000
	wsExTopmost    = 0x00000008
	wsExToolWin    = 0x00000080
	wsExNoActivate = 0x08000000
	wsExComposited = 0x02000000

	esMultiline   = 0x0004
	esAutoVScroll = 0x0040
	esReadOnly    = 0x0800
	emGetLineCnt  = 0x00BA

	swShow         = 5
	swShowNoActive = 4
	swHide         = 0

	nimAdd     = 0x00000000
	nimDelete  = 0x00000002
	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004

	idHotkeyTranslate = 1
	idTimerHideBadge  = 2
	idTimerTrayRetry  = 3
	idLangSearch      = 104
	idLangList        = 105
	idMenuConfig      = 201
	idMenuExit        = 202
	idMenuAllLangs    = 203
	idMenuRestart     = 204
	idMenuLangBase    = 300
	idMenuProvBase    = 400
	mfPopup           = 0x0010
	mfChecked         = 0x0008
	mfSeparator       = 0x0800
	enChange          = 0x0300
	lbnDblClk         = 2
	lbAddString       = 0x0180
	lbResetContent    = 0x0184
	lbSetCurSel       = 0x0186
	lbGetCurSel       = 0x0188
	lbsNotify         = 0x0001
	lbsOwnerDrawFixed = 0x0010
	lbsHasStrings     = 0x0040
	lbsNoIntegralH    = 0x0100
	wmSetRedraw       = 0x000B
	emSetCueBanner    = 0x1501

	// links.dekrov.com palette (BGR COLORREF)
	colBg        = 0x00090909 // #090909
	colCardBg    = 0x00141414 // #141414 (subtle card surface)
	colBtnBg     = 0x001B1B1E // #1E1B1B
	colBorder    = 0x002B2B2B // rgba(255,255,255,.12) over #090909
	colAccent    = 0x00FF7465 // #6574FF (--ambient-color)
	colAccentBg  = 0x0042241E // subtle #6574FF tint
	colTextMain  = 0x00EFF0F0 // #F0F0EF (--fg)
	colTextMuted = 0x00858585 // #858585 (--muted)
)

var trayLangs = []string{"RU", "EN-US", "UK", "DE", "PL", "ES", "FR", "IT", "JA", "ZH"}
var trayProviders = []string{"deepl", "google", "openai", "libre", "mymemory", "lingva"}

var (
	rectBtnSel = rect{216, 274, 306, 306}
)

type popupLayoutRects struct {
	W          int32
	H          int32
	Header     rect
	BtnGo      rect
	BtnLang    rect
	BtnReplace rect
	BtnCopy    rect
	Card       rect
	Edit       rect
}

func computePopupLayout(w, h int32) popupLayoutRects {
	if w < minPopupW {
		w = minPopupW
	}
	if h < minPopupH {
		h = minPopupH
	}
	copyR := rect{w - 86, 12, w - 16, 44}
	replaceR := rect{copyR.Left - 90, 12, copyR.Left - 8, 44}
	langR := rect{replaceR.Left - 138, 12, replaceR.Left - 8, 44}
	goR := rect{langR.Left - 56, 12, langR.Left - 8, 44}
	hdrW := goR.Left - 24
	if hdrW < 40 {
		hdrW = 40
	}
	return popupLayoutRects{
		W:          w,
		H:          h,
		Header:     rect{16, 18, 16 + hdrW, 42},
		BtnGo:      goR,
		BtnLang:    langR,
		BtnReplace: replaceR,
		BtnCopy:    copyR,
		Card:       rect{12, 52, w - 12, h - 12},
		Edit:       rect{22, 62, w - 22, h - 22},
	}
}

type point struct{ X, Y int32 }
type rect struct{ Left, Top, Right, Bottom int32 }

type msg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
}

type msllHookStruct struct {
	Pt          point
	MouseData   uint32
	Flags       uint32
	Time        uint32
	DwExtraInfo uintptr
}

type guiThreadInfo struct {
	CbSize        uint32
	Flags         uint32
	HwndActive    uintptr
	HwndFocus     uintptr
	HwndCapture   uintptr
	HwndMenuOwner uintptr
	HwndMoveSize  uintptr
	HwndCaret     uintptr
	RcCaret       rect
}

type drawItemStruct struct {
	CtlType    uint32
	CtlID      uint32
	ItemID     uint32
	ItemAction uint32
	ItemState  uint32
	HwndItem   uintptr
	HDC        uintptr
	RcItem     rect
	ItemData   uintptr
}

type measureItemStruct struct {
	CtlType    uint32
	CtlID      uint32
	ItemID     uint32
	ItemWidth  uint32
	ItemHeight uint32
	ItemData   uintptr
}

type paintStruct struct {
	Hdc         uintptr
	FErase      int32
	RcPaint     rect
	FRestore    int32
	FIncUpdate  int32
	RgbReserved [32]byte
}

type minMaxInfo struct {
	PtReserved     point
	PtMaxSize      point
	PtMaxPosition  point
	PtMinTrackSize point
	PtMaxTrackSize point
}

type wndClassExW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type notifyIconDataW struct {
	CbSize           uint32
	Hwnd             uintptr
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            uintptr
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UTimeoutVersion  uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         [16]byte
	HBalloonIcon     uintptr
}

type cursorInfo struct {
	CbSize      uint32
	Flags       uint32
	HCursor     uintptr
	PtScreenPos point
}

type monitorInfo struct {
	CbSize    uint32
	RcMonitor rect
	RcWork    rect
	DwFlags   uint32
}

func showFatalErrorBox(title, message string) {
	pMessageBoxW.Call(0, uintptr(unsafe.Pointer(utf16Ptr(message))), uintptr(unsafe.Pointer(utf16Ptr(title))), 0x10)
}

func monitorWorkArea(pt point) rect {
	ptPacked := uintptr(uint32(pt.X)) | (uintptr(uint32(pt.Y)) << 32)
	hMon, _, _ := pMonitorFromPoint.Call(ptPacked, 2) // MONITOR_DEFAULTTONEAREST
	if hMon != 0 {
		var mi monitorInfo
		mi.CbSize = uint32(unsafe.Sizeof(mi))
		ok, _, _ := pGetMonitorInfoW.Call(hMon, uintptr(unsafe.Pointer(&mi)))
		if ok != 0 {
			return mi.RcWork
		}
	}
	sw, _, _ := pGetSystemMetrics.Call(0)
	sh, _, _ := pGetSystemMetrics.Call(1)
	return rect{0, 0, int32(sw), int32(sh)}
}

func utf16Ptr(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func ptInRect(r rect, x, y int32) bool {
	return x >= r.Left && x <= r.Right && y >= r.Top && y <= r.Bottom
}

func clientXY(lParam uintptr) (int32, int32) {
	x := int32(int16(lParam & 0xFFFF))
	y := int32(int16((lParam >> 16) & 0xFFFF))
	return x, y
}

func getClipboardText() string {
	for i := 0; i < 5; i++ {
		r, _, _ := pOpenClipboard.Call(0)
		if r != 0 {
			defer pCloseClipboard.Call()
			h, _, _ := pGetClipboardData.Call(cfUnicodeText)
			if h == 0 {
				return ""
			}
			ptr, _, _ := pGlobalLock.Call(h)
			if ptr == 0 {
				return ""
			}
			defer pGlobalUnlock.Call(h)
			var u16 []uint16
			for off := uintptr(0); ; off += 2 {
				ch := *(*uint16)(unsafe.Pointer(ptr + off))
				if ch == 0 {
					break
				}
				u16 = append(u16, ch)
				if len(u16) > 512*1024 {
					break
				}
			}
			return syscall.UTF16ToString(u16)
		}
		time.Sleep(15 * time.Millisecond)
	}
	return ""
}

func setClipboardText(text string) {
	u16 := syscall.StringToUTF16(text)
	bytesLen := uintptr(len(u16) * 2)
	h, _, _ := pGlobalAlloc.Call(gmemMoveable, bytesLen)
	if h == 0 {
		return
	}
	ptr, _, _ := pGlobalLock.Call(h)
	if ptr == 0 {
		pGlobalFree.Call(h)
		return
	}
	dst := unsafe.Slice((*uint16)(unsafe.Pointer(ptr)), len(u16))
	copy(dst, u16)
	pGlobalUnlock.Call(h)

	for i := 0; i < 5; i++ {
		r, _, _ := pOpenClipboard.Call(0)
		if r != 0 {
			pEmptyClipboard.Call()
			res, _, _ := pSetClipboardData.Call(cfUnicodeText, h)
			pCloseClipboard.Call()
			if res == 0 {
				pGlobalFree.Call(h)
			}
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	pGlobalFree.Call(h)
}

func simulateCtrlKey(vk uintptr) {
	const (
		vkShift   = 0x10
		vkControl = 0x11
		vkMenu    = 0x12
	)
	pKeybdEvent.Call(vkMenu, 0, keyeventfKeyUp, 0)
	pKeybdEvent.Call(vkShift, 0, keyeventfKeyUp, 0)
	pKeybdEvent.Call(vkControl, 0, 0, 0)
	pKeybdEvent.Call(vk, 0, 0, 0)
	pKeybdEvent.Call(vk, 0, keyeventfKeyUp, 0)
	pKeybdEvent.Call(vkControl, 0, keyeventfKeyUp, 0)
}

func simulateCopy() {
	simulateCtrlKey('C')
}

func simulatePaste() {
	simulateCtrlKey('V')
}

func parseHotkey(spec string) (uint32, uint32) {
	var mods uint32
	var vk uint32 = 'T'
	for _, part := range strings.Split(spec, "+") {
		p := strings.TrimSpace(strings.ToUpper(part))
		switch p {
		case "CTRL", "CONTROL":
			mods |= modControl
		case "ALT":
			mods |= modAlt
		case "SHIFT":
			mods |= modShift
		case "WIN":
			mods |= modWin
		default:
			if len(p) == 1 && ((p[0] >= 'A' && p[0] <= 'Z') || (p[0] >= '0' && p[0] <= '9')) {
				vk = uint32(p[0])
			}
		}
	}
	if mods == 0 {
		mods = modControl | modAlt
	}
	return mods, vk
}

type appUI struct {
	cfg           Config
	cfgPath       string
	hInst         uintptr
	mainHwnd      uintptr
	headerHwnd    uintptr
	editHwnd      uintptr
	badgeHwnd     uintptr
	langHwnd      uintptr
	langSearchHw  uintptr
	langListHw    uintptr
	uiFont        uintptr
	smallFont     uintptr
	badgeFont     uintptr
	bgBrush       uintptr
	cardBrush     uintptr
	mouseHook     uintptr
	lastText      string
	lastSource    string
	shownLang     string
	filteredLang  []LangOption
	downPt           point
	downIBeam        bool
	isLDown          atomic.Bool
	dragSawIBeam     atomic.Bool
	dragSeq          atomic.Uint64
	lastSelStartPack atomic.Uint64
	lastUpPt         point
	lastUpMs         uint32
	downOnBdg        bool
	mu               sync.Mutex
	pendingTitle     string
	pendingBody      string
	pendingCopy      bool
	pendingSrc       string
	translatingID    uint64
	wmTaskbarCreated uint32
	trayIcon         uintptr
	ibeamCursor      uintptr
	trayRetryCount   int
	mutexHandle      uintptr
	winW             int32
	winH             int32
	targetHwnd       uintptr
	hookCallback     uintptr
	traceMu          sync.Mutex
	traceLines       int
}

var globalUI *appUI

func pointInBadge(pt point) bool {
	if globalUI == nil || globalUI.badgeHwnd == 0 {
		return false
	}
	vis, _, _ := pIsWindowVisible.Call(globalUI.badgeHwnd)
	if vis == 0 {
		return false
	}
	var r rect
	ok, _, _ := pGetWindowRect.Call(globalUI.badgeHwnd, uintptr(unsafe.Pointer(&r)))
	if ok == 0 {
		return false
	}
	return pt.X >= r.Left && pt.X <= r.Right && pt.Y >= r.Top && pt.Y <= r.Bottom
}

func abs32(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

func isDraggingWindowOrMenu() bool {
	var gti guiThreadInfo
	gti.CbSize = uint32(unsafe.Sizeof(gti))
	r, _, _ := pGetGUIThreadInfo.Call(0, uintptr(unsafe.Pointer(&gti)))
	if r == 0 {
		return false
	}
	return (gti.Flags & 0x1E) != 0
}

func (ui *appUI) isIBeamCursor() bool {
	if ui == nil || ui.ibeamCursor == 0 {
		return false
	}
	var ci cursorInfo
	ci.CbSize = uint32(unsafe.Sizeof(ci))
	ok, _, _ := pGetCursorInfo.Call(uintptr(unsafe.Pointer(&ci)))
	if ok == 0 || ci.Flags == 0 {
		return false
	}
	return ci.HCursor == ui.ibeamCursor
}

func shouldShowSelectionBadge(isDrag, hadIBeam bool, initial, retried uiaSelectionInfo) bool {
	if initial.HasText || retried.HasText {
		return true
	}
	if initial.NonTextControl || retried.NonTextControl {
		return false
	}
	if isDrag {
		// Allow drag fallback when pointer used I-beam OR drag started/ended directly on an Edit/Text element,
		// so deep browser pages / custom DPI cursors still work without firing on empty backgrounds or images.
		return hadIBeam || initial.DirectTextHit || retried.DirectTextHit
	}
	// Double-click fallback when pointer is on text (I-beam) and not on a non-text control,
	// so browsers/apps returning Window/Pane/Group without UIA TextPattern (e.g. Firefox ControlType 50032) still show the badge.
	return hadIBeam
}

func (ui *appUI) tracef(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	if debugSelectionLog {
		fmt.Fprintln(os.Stderr, msg)
	}
	if ui == nil || ui.cfgPath == "" {
		return
	}
	tracePath := filepath.Join(filepath.Dir(ui.cfgPath), "trace.log")
	line := time.Now().Format("15:04:05.000") + " " + msg + "\n"
	ui.traceMu.Lock()
	defer ui.traceMu.Unlock()
	if ui.traceLines >= 80 {
		_ = os.WriteFile(tracePath, []byte(line), 0o600)
		ui.traceLines = 1
		return
	}
	f, err := os.OpenFile(tracePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err == nil {
		_, _ = f.WriteString(line)
		_ = f.Close()
		ui.traceLines++
	}
}

func mouseHookProc(nCode int32, wParam, lParam uintptr) uintptr {
	if nCode >= 0 && (wParam == wmLButtonDown || wParam == wmLButtonUp) && globalUI != nil && lParam != 0 {
		fg, _, _ := pGetForegroundWindow.Call()
		if fg != 0 && (fg == globalUI.mainHwnd || fg == globalUI.langHwnd) {
			if wParam == wmLButtonUp {
				globalUI.isLDown.Store(false)
			}
			ret, _, _ := pCallNextHookEx.Call(0, uintptr(nCode), wParam, lParam)
			return ret
		}
		info := (*msllHookStruct)(unsafe.Pointer(lParam))
		switch wParam {
		case wmLButtonDown:
			if pointInBadge(info.Pt) {
				globalUI.downOnBdg = true
				globalUI.isLDown.Store(false)
			} else {
				globalUI.downOnBdg = false
				globalUI.downPt = info.Pt
				ibeam := globalUI.isIBeamCursor()
				globalUI.downIBeam = ibeam
				globalUI.dragSawIBeam.Store(ibeam)
				globalUI.isLDown.Store(true)
				seq := globalUI.dragSeq.Add(1)
				pPostMessageW.Call(globalUI.mainHwnd, wmHideBadge, 0, 0)
				if !ibeam {
					pPostMessageW.Call(globalUI.mainHwnd, wmDragStart, uintptr(seq), 0)
				}
			}
		case wmLButtonUp:
			globalUI.isLDown.Store(false)
			sawIBeam := globalUI.dragSawIBeam.Load()
			globalUI.dragSawIBeam.Store(false)
			if globalUI.downOnBdg && pointInBadge(info.Pt) {
				globalUI.downOnBdg = false
				pPostMessageW.Call(globalUI.mainHwnd, wmBadgeClick, 0, 0)
				ret, _, _ := pCallNextHookEx.Call(0, uintptr(nCode), wParam, lParam)
				return ret
			}
			globalUI.downOnBdg = false
			if isDraggingWindowOrMenu() {
				break
			}
			dx := abs32(info.Pt.X - globalUI.downPt.X)
			dy := abs32(info.Pt.Y - globalUI.downPt.Y)
			dragged := (dx > 14 && dy < 220) || dy > 16
			dblMs := uint32(500)
			if d, _, _ := pGetDoubleClickTime.Call(); d >= 300 && d <= 550 {
				dblMs = uint32(d)
			}
			dblClick := info.Time-globalUI.lastUpMs <= dblMs &&
				abs32(info.Pt.X-globalUI.lastUpPt.X) <= 4 &&
				abs32(info.Pt.Y-globalUI.lastUpPt.Y) <= 4
			globalUI.lastUpPt = info.Pt
			globalUI.lastUpMs = info.Time
			if dragged || dblClick {
				var flags uintptr
				if dragged {
					flags |= 1
				}
				if sawIBeam || globalUI.downIBeam || globalUI.isIBeamCursor() {
					flags |= 2
				}
				startPack := uint64(uint32(globalUI.downPt.X)) | (uint64(uint32(globalUI.downPt.Y)) << 32)
				globalUI.lastSelStartPack.Store(startPack)
				packedPt := uintptr(uint32(info.Pt.X)) | (uintptr(uint32(info.Pt.Y)) << 32)
				pPostMessageW.Call(globalUI.mainHwnd, wmCheckSel, flags, packedPt)
			}
		}
	}
	ret, _, _ := pCallNextHookEx.Call(0, uintptr(nCode), wParam, lParam)
	return ret
}

func badgeWndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	switch message {
	case wmMouseActivate:
		return 3
	case wmLButtonUp:
		return 0
	case wmPaint:
		var ps paintStruct
		hdc, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		brush, _, _ := pCreateSolidBrush.Call(colCardBg)
		pen, _, _ := pCreatePen.Call(0, 1, 0x003C3838) // crisp subtle hairline
		oldBrush, _, _ := pSelectObject.Call(hdc, brush)
		oldPen, _, _ := pSelectObject.Call(hdc, pen)
		pRoundRect.Call(hdc, 0, 0, 36, 36, 11, 11)
		pSelectObject.Call(hdc, oldBrush)
		pSelectObject.Call(hdc, oldPen)
		pDeleteObject.Call(brush)
		pDeleteObject.Call(pen)

		// Minimal #6574FF accent dot in bottom-right corner
		dotBrush, _, _ := pCreateSolidBrush.Call(colAccent)
		dotPen, _, _ := pCreatePen.Call(0, 1, colAccent)
		oldDB, _, _ := pSelectObject.Call(hdc, dotBrush)
		oldDP, _, _ := pSelectObject.Call(hdc, dotPen)
		pRoundRect.Call(hdc, 25, 25, 30, 30, 4, 4)
		pSelectObject.Call(hdc, oldDB)
		pSelectObject.Call(hdc, oldDP)
		pDeleteObject.Call(dotBrush)
		pDeleteObject.Call(dotPen)

		pSetBkMode.Call(hdc, 1)
		pSetTextColor.Call(hdc, colTextMain)
		if globalUI != nil && globalUI.badgeFont != 0 {
			pSelectObject.Call(hdc, globalUI.badgeFont)
		}
		tr := rect{0, 0, 36, 35}
		pDrawTextW.Call(hdc, uintptr(unsafe.Pointer(utf16Ptr("T"))), ^uintptr(0), uintptr(unsafe.Pointer(&tr)), 0x25)
		pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0
	}
	ret, _, _ := pDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return ret
}

func paintPillButton(hdc uintptr, r rect, label string, accent bool) {
	bg := uint32(colBtnBg)
	brd := uint32(colBorder)
	if accent {
		bg = colAccentBg
		brd = colAccent
	}
	brush, _, _ := pCreateSolidBrush.Call(uintptr(bg))
	pen, _, _ := pCreatePen.Call(0, 1, uintptr(brd))
	oldB, _, _ := pSelectObject.Call(hdc, brush)
	oldP, _, _ := pSelectObject.Call(hdc, pen)
	pRoundRect.Call(hdc, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right), uintptr(r.Bottom), 10, 10)
	pSelectObject.Call(hdc, oldB)
	pSelectObject.Call(hdc, oldP)
	pDeleteObject.Call(brush)
	pDeleteObject.Call(pen)

	pSetBkMode.Call(hdc, 1)
	pSetTextColor.Call(hdc, colTextMain)
	if globalUI != nil && globalUI.smallFont != 0 {
		pSelectObject.Call(hdc, globalUI.smallFont)
	}
	pDrawTextW.Call(hdc, uintptr(unsafe.Pointer(utf16Ptr(label))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0x25)
}

func addTrayIcon(hwnd, hIcon uintptr, hotkey string) bool {
	var nid notifyIconDataW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.Hwnd = hwnd
	nid.UID = 1
	nid.UFlags = nifMessage | nifIcon | nifTip
	nid.UCallbackMessage = wmTray
	nid.HIcon = hIcon
	tipText := "Tolk"
	if !isHotkeyDisabled(hotkey) {
		tipText = "Tolk (" + hotkey + ")"
	}
	tip := syscall.StringToUTF16(tipText)
	copy(nid.SzTip[:], tip)
	ret, _, _ := pShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
	return ret != 0
}

func popupClientSize(hwnd uintptr) (int32, int32) {
	var rc rect
	if ok, _, _ := pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc))); ok != 0 && rc.Right > 0 && rc.Bottom > 0 {
		return rc.Right, rc.Bottom
	}
	if globalUI != nil && globalUI.winW > 0 && globalUI.winH > 0 {
		return globalUI.winW, globalUI.winH
	}
	return defaultPopupW, defaultPopupH
}

func (ui *appUI) updateEditScrollBar(editH int32) {
	lines, _, _ := pSendMessageW.Call(ui.editHwnd, emGetLineCnt, 0, 0)
	visibleLines := int(editH) / 26
	if visibleLines < 4 {
		visibleLines = 4
	}
	if int(lines) > visibleLines {
		pShowScrollBar.Call(ui.editHwnd, 1, 1)
	} else {
		pShowScrollBar.Call(ui.editHwnd, 1, 0)
	}
}

func hitTestPopupBorder(hwnd uintptr, lParam uintptr) uintptr {
	var r rect
	if ok, _, _ := pGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r))); ok == 0 {
		return 0
	}
	x, y := clientXY(lParam)
	left := x < r.Left+resizeGripPx
	right := x >= r.Right-resizeGripPx
	top := y < r.Top+resizeGripPx
	bottom := y >= r.Bottom-resizeGripPx
	switch {
	case top && left:
		return htTopLeft
	case top && right:
		return htTopRight
	case bottom && left:
		return htBottomLeft
	case bottom && right:
		return htBottomRight
	case left:
		return htLeft
	case right:
		return htRight
	case top:
		return htTop
	case bottom:
		return htBottom
	}
	return 0
}

func wndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	if message != 0 && globalUI != nil && globalUI.wmTaskbarCreated != 0 && message == globalUI.wmTaskbarCreated {
		addTrayIcon(hwnd, globalUI.trayIcon, globalUI.cfg.Hotkey)
		return 0
	}
	switch message {
	case wmGetMinMaxInfo:
		if lParam != 0 {
			mmi := (*minMaxInfo)(unsafe.Pointer(lParam))
			mmi.PtMinTrackSize = point{X: minPopupW, Y: minPopupH}
			return 0
		}
	case wmNcHitTest:
		if ht := hitTestPopupBorder(hwnd, lParam); ht != 0 {
			return ht
		}
	case wmSize:
		w := int32(lParam & 0xFFFF)
		h := int32((lParam >> 16) & 0xFFFF)
		if w > 0 && h > 0 {
			if rgn, _, _ := pCreateRoundRectRgn.Call(0, 0, uintptr(w+1), uintptr(h+1), 16, 16); rgn != 0 {
				pSetWindowRgn.Call(hwnd, rgn, 1)
			}
			if globalUI != nil {
				globalUI.winW = w
				globalUI.winH = h
				ly := computePopupLayout(w, h)
				pMoveWindow.Call(globalUI.headerHwnd, uintptr(ly.Header.Left), uintptr(ly.Header.Top), uintptr(ly.Header.Right-ly.Header.Left), uintptr(ly.Header.Bottom-ly.Header.Top), 1)
				pMoveWindow.Call(globalUI.editHwnd, uintptr(ly.Edit.Left), uintptr(ly.Edit.Top), uintptr(ly.Edit.Right-ly.Edit.Left), uintptr(ly.Edit.Bottom-ly.Edit.Top), 1)
				globalUI.updateEditScrollBar(ly.Edit.Bottom - ly.Edit.Top)
				pInvalidateRect.Call(hwnd, 0, 1)
			}
		}
		return 0
	case wmActivate:
		if (wParam & 0xFFFF) == 0 && globalUI != nil {
			if lParam != globalUI.langHwnd {
				pShowWindow.Call(hwnd, swHide)
			}
		}
		return 0
	case wmLButtonDown:
		x, y := clientXY(lParam)
		w, h := popupClientSize(hwnd)
		ly := computePopupLayout(w, h)
		if !ptInRect(ly.BtnGo, x, y) && !ptInRect(ly.BtnLang, x, y) && !ptInRect(ly.BtnReplace, x, y) && !ptInRect(ly.BtnCopy, x, y) {
			pReleaseCapture.Call()
			pSendMessageW.Call(hwnd, wmNcLButtonDown, htCaption, 0)
		}
		return 0
	case wmLButtonUp:
		if globalUI != nil {
			x, y := clientXY(lParam)
			w, h := popupClientSize(hwnd)
			ly := computePopupLayout(w, h)
			if ptInRect(ly.BtnGo, x, y) {
				txt := strings.TrimSpace(getWindowText(globalUI.editHwnd))
				if txt != "" {
					globalUI.lastSource = txt
					globalUI.translateAndShow(txt)
				}
			} else if ptInRect(ly.BtnLang, x, y) {
				globalUI.openLangPicker()
			} else if ptInRect(ly.BtnReplace, x, y) {
				txt := getWindowText(globalUI.editHwnd)
				if txt == "" {
					txt = globalUI.lastText
				}
				if txt != "" {
					globalUI.replaceSelectionWith(txt)
				} else {
					pShowWindow.Call(hwnd, swHide)
				}
			} else if ptInRect(ly.BtnCopy, x, y) {
				txt := getWindowText(globalUI.editHwnd)
				if txt == "" {
					txt = globalUI.lastText
				}
				if txt != "" {
					setClipboardText(txt)
				}
				pShowWindow.Call(hwnd, swHide)
			}
		}
		return 0
	case wmPaint:
		if globalUI != nil {
			var ps paintStruct
			hdc, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
			w, h := popupClientSize(hwnd)
			ly := computePopupLayout(w, h)

			brush, _, _ := pCreateSolidBrush.Call(colBg)
			pen, _, _ := pCreatePen.Call(0, 1, colBorder)
			oldB, _, _ := pSelectObject.Call(hdc, brush)
			oldP, _, _ := pSelectObject.Call(hdc, pen)
			pRoundRect.Call(hdc, 0, 0, uintptr(ly.W), uintptr(ly.H), 16, 16)
			pSelectObject.Call(hdc, oldB)
			pSelectObject.Call(hdc, oldP)
			pDeleteObject.Call(brush)
			pDeleteObject.Call(pen)

			// Inner card surface behind EDIT
			cBrush, _, _ := pCreateSolidBrush.Call(colCardBg)
			cPen, _, _ := pCreatePen.Call(0, 1, colBorder)
			oldCB, _, _ := pSelectObject.Call(hdc, cBrush)
			oldCP, _, _ := pSelectObject.Call(hdc, cPen)
			pRoundRect.Call(hdc, uintptr(ly.Card.Left), uintptr(ly.Card.Top), uintptr(ly.Card.Right), uintptr(ly.Card.Bottom), 12, 12)
			pSelectObject.Call(hdc, oldCB)
			pSelectObject.Call(hdc, oldCP)
			pDeleteObject.Call(cBrush)
			pDeleteObject.Call(cPen)

			// Subtle bottom-right resize grip indicator
			gPen, _, _ := pCreatePen.Call(0, 1, colTextMuted)
			oldGP, _, _ := pSelectObject.Call(hdc, gPen)
			pMoveToEx.Call(hdc, uintptr(ly.W-10), uintptr(ly.H-4), 0)
			pLineTo.Call(hdc, uintptr(ly.W-4), uintptr(ly.H-10))
			pMoveToEx.Call(hdc, uintptr(ly.W-14), uintptr(ly.H-4), 0)
			pLineTo.Call(hdc, uintptr(ly.W-4), uintptr(ly.H-14))
			pSelectObject.Call(hdc, oldGP)
			pDeleteObject.Call(gPen)

			langLbl := globalUI.shownLang
			if langLbl == "" {
				langLbl = globalUI.cfg.TargetLang
			}
			paintPillButton(hdc, ly.BtnGo, "Go", false)
			paintPillButton(hdc, ly.BtnLang, "To: "+langLbl+" ▾", false)
			paintPillButton(hdc, ly.BtnReplace, "Replace", false)
			paintPillButton(hdc, ly.BtnCopy, "Copy", true)

			pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
			return 0
		}
	case wmCtlColorEdit:
		if globalUI != nil {
			pSetTextColor.Call(wParam, colTextMain)
			pSetBkColor.Call(wParam, colCardBg)
			return globalUI.cardBrush
		}
	case wmCtlColorStat:
		if globalUI != nil {
			pSetTextColor.Call(wParam, colTextMuted)
			pSetBkColor.Call(wParam, colBg)
			return globalUI.bgBrush
		}
	case wmHotkey:
		if wParam == idHotkeyTranslate && globalUI != nil {
			pShowWindow.Call(globalUI.badgeHwnd, swHide)
			globalUI.handleTranslateHotkey()
		}
		return 0
	case wmPowerBroadcast:
		// Re-arm WH_MOUSE_LL when Windows resumes from sleep/standby.
		if globalUI != nil && (wParam == 0x0012 || wParam == 0x0007) {
			globalUI.reinstallMouseHook()
		}
		return 1
	case wmWtsSessionChg:
		// Re-arm WH_MOUSE_LL after screen unlock (WTS_SESSION_UNLOCK = 0x8).
		if globalUI != nil && wParam == 0x8 {
			globalUI.reinstallMouseHook()
		}
		return 0
	case wmDragStart:
		if globalUI != nil {
			seq := uint64(wParam)
			go func() {
				// Sample cursor off the hook thread while LButton is held so margin drags across text still catch I-beam.
				for i := 0; i < 45; i++ {
					time.Sleep(45 * time.Millisecond)
					if !globalUI.isLDown.Load() || globalUI.dragSeq.Load() != seq || globalUI.dragSawIBeam.Load() {
						return
					}
					if globalUI.isIBeamCursor() {
						globalUI.dragSawIBeam.Store(true)
						return
					}
				}
			}()
		}
		return 0
	case wmCheckSel:
		if globalUI != nil {
			isDrag := (wParam & 1) != 0
			hadIBeam := (wParam & 2) != 0
			pt := point{X: int32(uint32(lParam & 0xFFFFFFFF)), Y: int32(uint32((lParam >> 32) & 0xFFFFFFFF))}
			startPack := globalUI.lastSelStartPack.Load()
			startPt := point{X: int32(uint32(startPack & 0xFFFFFFFF)), Y: int32(uint32((startPack >> 32) & 0xFFFFFFFF))}
			go func() {
				// Small delay lets target app finalize selection state after mouse up
				time.Sleep(40 * time.Millisecond)
				proc := foregroundProcessName()
				if !isDrag && proc == "telegram.exe" {
					return
				}
				info := inspectUIADragSelection(startPt, pt, proc)
				var info2 uiaSelectionInfo
				if !info.HasText && !info.NonTextControl && (isDrag || hadIBeam || info.TextLikeTarget) {
					time.Sleep(60 * time.Millisecond)
					info2 = inspectUIADragSelection(startPt, pt, proc)
				}
				show := shouldShowSelectionBadge(isDrag, hadIBeam, info, info2)
				globalUI.tracef("sel proc=%s drag=%v ibeam=%v start=(%d,%d) end=(%d,%d) info1=%+v info2=%+v show=%v",
					proc, isDrag, hadIBeam, startPt.X, startPt.Y, pt.X, pt.Y, info, info2, show)
				if show {
					pPostMessageW.Call(hwnd, wmShowBadge, uintptr(pt.X), uintptr(pt.Y))
				}
			}()
		}
		return 0
	case wmShowBadge:
		if globalUI != nil && globalUI.badgeHwnd != 0 {
			curPt := point{X: int32(wParam), Y: int32(lParam)}
			wa := monitorWorkArea(curPt)
			x := curPt.X + 12
			y := curPt.Y + 14
			if x+38 > wa.Right-8 {
				x = wa.Right - 46
			}
			if x < wa.Left+8 {
				x = wa.Left + 8
			}
			if y+38 > wa.Bottom-8 {
				y = curPt.Y - 42
			}
			if y < wa.Top+8 {
				y = wa.Top + 8
			}
			pMoveWindow.Call(globalUI.badgeHwnd, uintptr(x), uintptr(y), 36, 36, 1)
			pShowWindow.Call(globalUI.badgeHwnd, swShowNoActive)
			pSetTimer.Call(hwnd, idTimerHideBadge, 4500, 0)
		}
		return 0
	case wmHideBadge:
		if globalUI != nil && globalUI.badgeHwnd != 0 {
			pKillTimer.Call(hwnd, idTimerHideBadge)
			pShowWindow.Call(globalUI.badgeHwnd, swHide)
		}
		return 0
	case wmBadgeClick:
		if globalUI != nil {
			if vis, _, _ := pIsWindowVisible.Call(globalUI.badgeHwnd); vis == 0 {
				return 0
			}
			pKillTimer.Call(hwnd, idTimerHideBadge)
			pShowWindow.Call(globalUI.badgeHwnd, swHide)
			globalUI.handleTranslateHotkey()
		}
		return 0
	case wmTranslateDone:
		if globalUI != nil {
			globalUI.mu.Lock()
			title := globalUI.pendingTitle
			body := globalUI.pendingBody
			doCopy := globalUI.pendingCopy
			globalUI.mu.Unlock()
			if doCopy && body != "" {
				setClipboardText(body)
			}
			globalUI.lastText = body
			globalUI.showPopup(title, body)
		}
		return 0
	case wmCopyReady:
		if globalUI != nil {
			globalUI.mu.Lock()
			src := globalUI.pendingSrc
			globalUI.pendingSrc = ""
			globalUI.mu.Unlock()
			if src != "" {
				globalUI.lastSource = src
				globalUI.translateAndShow(src)
			}
		}
		return 0
	case wmTimer:
		if globalUI != nil {
			switch wParam {
			case idTimerHideBadge:
				pKillTimer.Call(hwnd, idTimerHideBadge)
				pShowWindow.Call(globalUI.badgeHwnd, swHide)
			case idTimerTrayRetry:
				globalUI.trayRetryCount++
				if addTrayIcon(hwnd, globalUI.trayIcon, globalUI.cfg.Hotkey) || globalUI.trayRetryCount >= 10 {
					pKillTimer.Call(hwnd, idTimerTrayRetry)
				}
			}
		}
		return 0
	case wmCommand:
		id := uint16(wParam & 0xffff)
		switch id {
		case idMenuConfig:
			if globalUI != nil {
				_ = exec.Command("notepad.exe", globalUI.cfgPath).Start()
			}
		case idMenuAllLangs:
			if globalUI != nil {
				globalUI.openLangPicker()
			}
		case idMenuRestart:
			if globalUI != nil {
				globalUI.restartSelf()
			}
		case idMenuExit:
			pDestroyWindow.Call(hwnd)
		default:
			if globalUI != nil {
				if id >= idMenuLangBase && int(id-idMenuLangBase) < len(trayLangs) {
					globalUI.cfg.TargetLang = trayLangs[id-idMenuLangBase]
					_ = saveConfig(globalUI.cfgPath, globalUI.cfg)
					pInvalidateRect.Call(hwnd, 0, 1)
				} else if id >= idMenuProvBase && int(id-idMenuProvBase) < len(trayProviders) {
					globalUI.cfg.Provider = trayProviders[id-idMenuProvBase]
					_ = saveConfig(globalUI.cfgPath, globalUI.cfg)
				}
			}
		}
		return 0
	case wmClose:
		pShowWindow.Call(hwnd, swHide)
		return 0
	case wmTray:
		if lParam == wmRButtonUp || lParam == wmLButtonUp {
			var pt point
			pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
			menu, _, _ := pCreatePopupMenu.Call()

			langMenu, _, _ := pCreatePopupMenu.Call()
			pAppendMenuW.Call(langMenu, 0, idMenuAllLangs, uintptr(unsafe.Pointer(utf16Ptr("All languages (Search)..."))))
			pAppendMenuW.Call(langMenu, mfSeparator, 0, 0)
			for idx, lang := range trayLangs {
				var flags uintptr
				if globalUI != nil && strings.EqualFold(globalUI.cfg.TargetLang, lang) {
					flags = mfChecked
				}
				pAppendMenuW.Call(langMenu, flags, uintptr(idMenuLangBase+idx), uintptr(unsafe.Pointer(utf16Ptr(lang))))
			}
			pAppendMenuW.Call(menu, mfPopup, langMenu, uintptr(unsafe.Pointer(utf16Ptr("Target Language"))))

			provMenu, _, _ := pCreatePopupMenu.Call()
			for idx, prov := range trayProviders {
				var flags uintptr
				if globalUI != nil && strings.EqualFold(globalUI.cfg.Provider, prov) {
					flags = mfChecked
				}
				pAppendMenuW.Call(provMenu, flags, uintptr(idMenuProvBase+idx), uintptr(unsafe.Pointer(utf16Ptr(prov))))
			}
			pAppendMenuW.Call(menu, mfPopup, provMenu, uintptr(unsafe.Pointer(utf16Ptr("API Provider"))))

			pAppendMenuW.Call(menu, mfSeparator, 0, 0)
			pAppendMenuW.Call(menu, 0, idMenuConfig, uintptr(unsafe.Pointer(utf16Ptr("Open config.json"))))
			pAppendMenuW.Call(menu, 0, idMenuRestart, uintptr(unsafe.Pointer(utf16Ptr("Restart Tolk"))))
			pAppendMenuW.Call(menu, 0, idMenuExit, uintptr(unsafe.Pointer(utf16Ptr("Exit Tolk"))))
			pSetForegroundWindow.Call(hwnd)
			pTrackPopupMenu.Call(menu, 0, uintptr(pt.X), uintptr(pt.Y), 0, hwnd, 0)
			pDestroyMenu.Call(menu)
		}
		return 0
	case wmDestroy:
		if pWtsUnregSession.Find() == nil {
			pWtsUnregSession.Call(hwnd)
		}
		if globalUI != nil {
			if globalUI.mouseHook != 0 {
				pUnhookWindowsHookEx.Call(globalUI.mouseHook)
				globalUI.mouseHook = 0
			}
			if !isHotkeyDisabled(globalUI.cfg.Hotkey) {
				pUnregisterHotKey.Call(hwnd, idHotkeyTranslate)
			}
			for _, obj := range []uintptr{globalUI.uiFont, globalUI.smallFont, globalUI.badgeFont, globalUI.bgBrush, globalUI.cardBrush} {
				if obj != 0 {
					pDeleteObject.Call(obj)
				}
			}
			if globalUI.trayIcon != 0 {
				pDestroyIcon.Call(globalUI.trayIcon)
				globalUI.trayIcon = 0
			}
		}
		var nid notifyIconDataW
		nid.CbSize = uint32(unsafe.Sizeof(nid))
		nid.Hwnd = hwnd
		nid.UID = 1
		pShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
		pPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := pDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return ret
}

func (ui *appUI) reinstallMouseHook() {
	if ui == nil || ui.hookCallback == 0 {
		return
	}
	if ui.mouseHook != 0 {
		pUnhookWindowsHookEx.Call(ui.mouseHook)
		ui.mouseHook = 0
	}
	ui.downOnBdg = false
	ui.isLDown.Store(false)
	ui.dragSawIBeam.Store(false)
	if hook, _, _ := pSetWindowsHookExW.Call(whMouseLL, ui.hookCallback, 0, 0); hook != 0 {
		ui.mouseHook = hook
	}
	ui.tracef("reinstallMouseHook hook=0x%x", ui.mouseHook)
}

func (ui *appUI) restartSelf() {
	exe, err := os.Executable()
	if err != nil {
		showFatalErrorBox("Tolk", fmt.Sprintf("Could not locate executable: %v", err))
		return
	}
	if ui.mouseHook != 0 {
		pUnhookWindowsHookEx.Call(ui.mouseHook)
		ui.mouseHook = 0
	}
	if !isHotkeyDisabled(ui.cfg.Hotkey) {
		pUnregisterHotKey.Call(ui.mainHwnd, idHotkeyTranslate)
	}
	var nid notifyIconDataW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.Hwnd = ui.mainHwnd
	nid.UID = 1
	pShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))

	// Release single-instance mutex before launching the replacement process so it never hits ERROR_ALREADY_EXISTS.
	if ui.mutexHandle != 0 {
		pCloseHandle.Call(ui.mutexHandle)
		ui.mutexHandle = 0
	}
	if err := exec.Command(exe).Start(); err != nil {
		showFatalErrorBox("Tolk", fmt.Sprintf("Could not restart Tolk: %v", err))
		pDestroyWindow.Call(ui.mainHwnd)
		return
	}
	pDestroyWindow.Call(ui.mainHwnd)
}

func (ui *appUI) handleTranslateHotkey() {
	cfg, _, err := loadOrCreateConfig()
	if err == nil {
		ui.cfg = cfg
	}
	fg, _, _ := pGetForegroundWindow.Call()
	if fg != 0 && fg != ui.mainHwnd && fg != ui.langHwnd && fg != ui.badgeHwnd {
		ui.mu.Lock()
		ui.targetHwnd = fg
		ui.mu.Unlock()
	}
	seqBefore, _, _ := pGetClipboardSeqNo.Call()
	simulateCopy()
	hwnd := ui.mainHwnd
	// Poll clipboard off the UI thread so the WH_MOUSE_LL hook thread stays responsive.
	go func() {
		copied := false
		for i := 0; i < 25; i++ {
			time.Sleep(15 * time.Millisecond)
			seqNow, _, _ := pGetClipboardSeqNo.Call()
			if seqNow != seqBefore {
				copied = true
				break
			}
		}
		if !copied {
			return
		}
		src := strings.TrimSpace(getClipboardText())
		if src == "" {
			return
		}
		ui.mu.Lock()
		ui.pendingSrc = src
		ui.mu.Unlock()
		pPostMessageW.Call(hwnd, wmCopyReady, 0, 0)
	}()
}

func (ui *appUI) replaceSelectionWith(txt string) {
	setClipboardText(txt)
	ui.mu.Lock()
	target := ui.targetHwnd
	ui.mu.Unlock()
	if target != 0 {
		pSetForegroundWindow.Call(target)
	}
	pShowWindow.Call(ui.mainHwnd, swHide)
	if target == 0 {
		return
	}
	go func() {
		for i := 0; i < 30; i++ {
			fg, _, _ := pGetForegroundWindow.Call()
			if fg == target {
				time.Sleep(35 * time.Millisecond)
				simulatePaste()
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
}

func (ui *appUI) translateAndShow(src string) {
	ui.translateWithMode(src, false)
}

func (ui *appUI) translateWithMode(src string, manualLang bool) {
	pSetWindowTextW.Call(ui.headerHwnd, uintptr(unsafe.Pointer(utf16Ptr("Translating..."))))
	pInvalidateRect.Call(ui.mainHwnd, 0, 1)
	cfgCopy := ui.cfg
	ui.mu.Lock()
	ui.translatingID++
	reqID := ui.translatingID
	ui.mu.Unlock()

	go func() {
		res, err := translate(cfgCopy, src)
		ui.mu.Lock()
		if reqID != ui.translatingID {
			ui.mu.Unlock()
			return
		}
		if err != nil {
			ui.pendingTitle = "Error"
			ui.pendingBody = err.Error()
			ui.pendingCopy = false
		} else {
			// Easter egg: user manually picked the exact same language the text is already in
			srcBase := strings.SplitN(strings.ToUpper(res.SourceLang), "-", 2)[0]
			tgtBase := strings.SplitN(strings.ToUpper(cfgCopy.TargetLang), "-", 2)[0]
			if manualLang && srcBase == tgtBase && srcBase != "AUTO" {
				ui.shownLang = cfgCopy.TargetLang
				ui.pendingTitle = fmt.Sprintf("%s → %s · 100%% match", res.SourceLang, cfgCopy.TargetLang)
				ui.pendingBody = "Уже идеально. Перевод с " + res.SourceLang + " на " + cfgCopy.TargetLang + " выполнен с точностью 100%:\n\n" + src
				ui.pendingCopy = false
			} else {
				ui.shownLang = res.TargetLang
				ui.pendingTitle = fmt.Sprintf("%s → %s", res.SourceLang, res.TargetLang)
				ui.pendingBody = res.Text
				ui.pendingCopy = cfgCopy.AutoCopy
			}
		}
		ui.mu.Unlock()
		pPostMessageW.Call(ui.mainHwnd, wmTranslateDone, 0, 0)
	}()
}

func (ui *appUI) showPopup(title, body string) {
	bodyCRLF := strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\n", "\r\n")
	pSetWindowTextW.Call(ui.headerHwnd, uintptr(unsafe.Pointer(utf16Ptr(title))))
	pSetWindowTextW.Call(ui.editHwnd, uintptr(unsafe.Pointer(utf16Ptr(bodyCRLF))))

	w := ui.winW
	h := ui.winH
	if w < minPopupW {
		w = defaultPopupW
	}
	if h < minPopupH {
		h = defaultPopupH
	}

	vis, _, _ := pIsWindowVisible.Call(ui.mainHwnd)
	if vis == 0 {
		var pt point
		pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
		wa := monitorWorkArea(pt)
		maxW := wa.Right - wa.Left - 24
		maxH := wa.Bottom - wa.Top - 24
		if maxW >= minPopupW && w > maxW {
			w = maxW
		}
		if maxH >= minPopupH && h > maxH {
			h = maxH
		}
		x := pt.X + 12
		y := pt.Y + 14
		if x+w > wa.Right-16 {
			x = wa.Right - w - 16
		}
		if x < wa.Left+8 {
			x = wa.Left + 8
		}
		if y+h > wa.Bottom-16 {
			y = wa.Bottom - h - 16
		}
		if y < wa.Top+8 {
			y = wa.Top + 8
		}
		pMoveWindow.Call(ui.mainHwnd, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 1)
		pShowWindow.Call(ui.mainHwnd, swShow)
		pSetForegroundWindow.Call(ui.mainHwnd)
	}
	cw, ch := popupClientSize(ui.mainHwnd)
	ly := computePopupLayout(cw, ch)
	ui.updateEditScrollBar(ly.Edit.Bottom - ly.Edit.Top)
	pInvalidateRect.Call(ui.mainHwnd, 0, 1)
	pUpdateWindow.Call(ui.mainHwnd)
}

func getWindowText(hwnd uintptr) string {
	nLen, _, _ := pGetWindowTextLengthW.Call(hwnd)
	if nLen == 0 {
		return ""
	}
	buf := make([]uint16, int(nLen)+1)
	n, _, _ := pGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

func (ui *appUI) populateLangList(query string) {
	pSendMessageW.Call(ui.langListHw, wmSetRedraw, 0, 0)
	pSendMessageW.Call(ui.langListHw, lbResetContent, 0, 0)
	ui.filteredLang = filterLanguages(ui.cfg.Provider, query)
	selIdx := 0
	for i, l := range ui.filteredLang {
		pSendMessageW.Call(ui.langListHw, lbAddString, 0, uintptr(unsafe.Pointer(utf16Ptr(l.Label))))
		if strings.EqualFold(l.Code, ui.cfg.TargetLang) {
			selIdx = i
		}
	}
	if len(ui.filteredLang) > 0 {
		pSendMessageW.Call(ui.langListHw, lbSetCurSel, uintptr(selIdx), 0)
	}
	pSendMessageW.Call(ui.langListHw, wmSetRedraw, 1, 0)
	pInvalidateRect.Call(ui.langListHw, 0, 1)
}

func (ui *appUI) openLangPicker() {
	pSetWindowTextW.Call(ui.langSearchHw, uintptr(unsafe.Pointer(utf16Ptr(""))))
	ui.populateLangList("")
	w, h := int32(320), int32(320)
	var x, y int32
	var anchor point
	vis, _, _ := pIsWindowVisible.Call(ui.mainHwnd)
	if vis != 0 {
		var r rect
		pGetWindowRect.Call(ui.mainHwnd, uintptr(unsafe.Pointer(&r)))
		cw, ch := popupClientSize(ui.mainHwnd)
		ly := computePopupLayout(cw, ch)
		x, y = r.Left+ly.BtnLang.Left, r.Top+44
		anchor = point{X: x, Y: y}
	} else {
		pGetCursorPos.Call(uintptr(unsafe.Pointer(&anchor)))
		x, y = anchor.X-w/2, anchor.Y-h-20
	}
	wa := monitorWorkArea(anchor)
	if x < wa.Left+8 {
		x = wa.Left + 8
	}
	if y < wa.Top+8 {
		y = wa.Top + 8
	}
	if x+w > wa.Right-8 {
		x = wa.Right - w - 8
	}
	if y+h > wa.Bottom-8 {
		y = wa.Bottom - h - 8
	}
	pMoveWindow.Call(ui.langHwnd, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 1)
	pShowWindow.Call(ui.langHwnd, swShow)
	pInvalidateRect.Call(ui.langHwnd, 0, 1)
	pSetForegroundWindow.Call(ui.langHwnd)
	pSetFocus.Call(ui.langSearchHw)
}

func (ui *appUI) applySelectedLang() {
	idx, _, _ := pSendMessageW.Call(ui.langListHw, lbGetCurSel, 0, 0)
	i := int(int32(idx))
	if i < 0 || i >= len(ui.filteredLang) {
		return
	}
	ui.cfg.TargetLang = ui.filteredLang[i].Code
	_ = saveConfig(ui.cfgPath, ui.cfg)
	pShowWindow.Call(ui.langHwnd, swHide)
	pInvalidateRect.Call(ui.mainHwnd, 0, 1)
	if ui.lastSource != "" {
		ui.translateWithMode(ui.lastSource, true)
	}
}

func langPickerWndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	switch message {
	case wmActivate:
		if (wParam & 0xFFFF) == 0 && globalUI != nil {
			pShowWindow.Call(hwnd, swHide)
			if vis, _, _ := pIsWindowVisible.Call(globalUI.mainHwnd); vis != 0 && lParam != globalUI.mainHwnd {
				pShowWindow.Call(globalUI.mainHwnd, swHide)
			}
		}
		return 0
	case wmLButtonDown:
		x, y := clientXY(lParam)
		if !ptInRect(rectBtnSel, x, y) {
			pReleaseCapture.Call()
			pSendMessageW.Call(hwnd, wmNcLButtonDown, htCaption, 0)
		}
		return 0
	case wmLButtonUp:
		if globalUI != nil {
			x, y := clientXY(lParam)
			if ptInRect(rectBtnSel, x, y) {
				globalUI.applySelectedLang()
			}
		}
		return 0
	case wmPaint:
		if globalUI != nil {
			var ps paintStruct
			hdc, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
			brush, _, _ := pCreateSolidBrush.Call(colBg)
			pen, _, _ := pCreatePen.Call(0, 1, colBorder)
			oldB, _, _ := pSelectObject.Call(hdc, brush)
			oldP, _, _ := pSelectObject.Call(hdc, pen)
			pRoundRect.Call(hdc, 0, 0, 320, 320, 16, 16)
			pSelectObject.Call(hdc, oldB)
			pSelectObject.Call(hdc, oldP)
			pDeleteObject.Call(brush)
			pDeleteObject.Call(pen)

			// Search box card + list card
			cBrush, _, _ := pCreateSolidBrush.Call(colCardBg)
			cPen, _, _ := pCreatePen.Call(0, 1, colBorder)
			oldCB, _, _ := pSelectObject.Call(hdc, cBrush)
			oldCP, _, _ := pSelectObject.Call(hdc, cPen)
			pRoundRect.Call(hdc, 12, 12, 308, 46, 10, 10)
			pRoundRect.Call(hdc, 12, 54, 308, 266, 12, 12)
			pSelectObject.Call(hdc, oldCB)
			pSelectObject.Call(hdc, oldCP)
			pDeleteObject.Call(cBrush)
			pDeleteObject.Call(cPen)

			// Hint text bottom-left
			pSetBkMode.Call(hdc, 1)
			pSetTextColor.Call(hdc, colTextMuted)
			if globalUI.smallFont != 0 {
				pSelectObject.Call(hdc, globalUI.smallFont)
			}
			hintR := rect{14, 274, 200, 306}
			pDrawTextW.Call(hdc, uintptr(unsafe.Pointer(utf16Ptr("Enter · Select"))), ^uintptr(0), uintptr(unsafe.Pointer(&hintR)), 0x24)

			paintPillButton(hdc, rectBtnSel, "Select", true)
			pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
			return 0
		}
	case wmMeasureItem:
		if lParam != 0 {
			mis := (*measureItemStruct)(unsafe.Pointer(lParam))
			if mis.CtlID == idLangList {
				mis.ItemHeight = 30
				return 1
			}
		}
	case wmDrawItem:
		if lParam != 0 && globalUI != nil {
			dis := (*drawItemStruct)(unsafe.Pointer(lParam))
			if dis.CtlID == idLangList {
				idx := int(int32(dis.ItemID))
				if idx < 0 || idx >= len(globalUI.filteredLang) {
					return 1
				}
				lang := globalUI.filteredLang[idx]
				selected := (dis.ItemState & 1) != 0
				if selected {
					b, _, _ := pCreateSolidBrush.Call(colBtnBg)
					p, _, _ := pCreatePen.Call(0, 1, colAccent)
					ob, _, _ := pSelectObject.Call(dis.HDC, b)
					op, _, _ := pSelectObject.Call(dis.HDC, p)
					pRoundRect.Call(dis.HDC, uintptr(dis.RcItem.Left+2), uintptr(dis.RcItem.Top+1), uintptr(dis.RcItem.Right-2), uintptr(dis.RcItem.Bottom-1), 8, 8)
					pSelectObject.Call(dis.HDC, ob)
					pSelectObject.Call(dis.HDC, op)
					pDeleteObject.Call(b)
					pDeleteObject.Call(p)
				} else {
					b, _, _ := pCreateSolidBrush.Call(colCardBg)
					pFillRect.Call(dis.HDC, uintptr(unsafe.Pointer(&dis.RcItem)), b)
					pDeleteObject.Call(b)
				}
				pSetBkMode.Call(dis.HDC, 1)
				if globalUI.smallFont != 0 {
					pSelectObject.Call(dis.HDC, globalUI.smallFont)
				}
				parts := strings.SplitN(lang.Label, " — ", 2)
				codeStr := lang.Code
				nameStr := lang.Label
				if len(parts) == 2 {
					codeStr = parts[0]
					nameStr = parts[1]
				}
				codeR := rect{dis.RcItem.Left + 10, dis.RcItem.Top, dis.RcItem.Left + 84, dis.RcItem.Bottom}
				nameR := rect{dis.RcItem.Left + 84, dis.RcItem.Top, dis.RcItem.Right - 8, dis.RcItem.Bottom}
				pSetTextColor.Call(dis.HDC, colTextMuted)
				pDrawTextW.Call(dis.HDC, uintptr(unsafe.Pointer(utf16Ptr(codeStr))), ^uintptr(0), uintptr(unsafe.Pointer(&codeR)), 0x24)
				pSetTextColor.Call(dis.HDC, colTextMain)
				pDrawTextW.Call(dis.HDC, uintptr(unsafe.Pointer(utf16Ptr(nameStr))), ^uintptr(0), uintptr(unsafe.Pointer(&nameR)), 0x24)
				return 1
			}
		}
	case wmCtlColorEdit, wmCtlColorList:
		if globalUI != nil {
			pSetTextColor.Call(wParam, colTextMain)
			pSetBkColor.Call(wParam, colCardBg)
			return globalUI.cardBrush
		}
	case wmClose:
		pShowWindow.Call(hwnd, swHide)
		return 0
	case wmCommand:
		id := uint16(wParam & 0xffff)
		code := uint16((wParam >> 16) & 0xffff)
		if id == idLangSearch && code == enChange && globalUI != nil {
			globalUI.populateLangList(getWindowText(globalUI.langSearchHw))
			return 0
		}
		if id == idLangList && code == lbnDblClk && globalUI != nil {
			globalUI.applySelectedLang()
			return 0
		}
	}
	ret, _, _ := pDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return ret
}

func createTolkTrayIcon() uintptr {
	type iconInfo struct {
		FIcon    int32
		XHotspot uint32
		YHotspot uint32
		HbmMask  uintptr
		HbmColor uintptr
	}
	screenDC, _, _ := pGetDC.Call(0)
	memDC, _, _ := pCreateCompatibleDC.Call(screenDC)
	colorBmp, _, _ := pCreateBitmap.Call(32, 32, 1, 32, 0)
	maskBmp, _, _ := pCreateBitmap.Call(32, 32, 1, 1, 0)
	oldBmp, _, _ := pSelectObject.Call(memDC, colorBmp)

	r := rect{0, 0, 32, 32}
	brush, _, _ := pCreateSolidBrush.Call(colCardBg)
	pen, _, _ := pCreatePen.Call(0, 1, 0x003C3838)
	oldB, _, _ := pSelectObject.Call(memDC, brush)
	oldP, _, _ := pSelectObject.Call(memDC, pen)
	pRoundRect.Call(memDC, 0, 0, 32, 32, 10, 10)
	pSelectObject.Call(memDC, oldB)
	pSelectObject.Call(memDC, oldP)
	pDeleteObject.Call(brush)
	pDeleteObject.Call(pen)

	dotBrush, _, _ := pCreateSolidBrush.Call(colAccent)
	dotPen, _, _ := pCreatePen.Call(0, 1, colAccent)
	oldDB, _, _ := pSelectObject.Call(memDC, dotBrush)
	oldDP, _, _ := pSelectObject.Call(memDC, dotPen)
	pRoundRect.Call(memDC, 22, 22, 27, 27, 4, 4)
	pSelectObject.Call(memDC, oldDB)
	pSelectObject.Call(memDC, oldDP)
	pDeleteObject.Call(dotBrush)
	pDeleteObject.Call(dotPen)

	// fdwQuality = 4 (ANTIALIASED_QUALITY) prevents ClearType color fringing on dark background
	fnt, _, _ := pCreateFontW.Call(22, 0, 0, 0, 700, 0, 0, 0, 1, 0, 0, 4, 0, uintptr(unsafe.Pointer(utf16Ptr("Segoe UI"))))
	oldFnt, _, _ := pSelectObject.Call(memDC, fnt)
	pSetBkMode.Call(memDC, 1)
	pSetTextColor.Call(memDC, colTextMain)
	pDrawTextW.Call(memDC, uintptr(unsafe.Pointer(utf16Ptr("T"))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0x25)
	pSelectObject.Call(memDC, oldFnt)
	pDeleteObject.Call(fnt)
	pSelectObject.Call(memDC, oldBmp)

	pDeleteDC.Call(memDC)
	pReleaseDC.Call(0, screenDC)

	ii := iconInfo{FIcon: 1, HbmMask: maskBmp, HbmColor: colorBmp}
	hIcon, _, _ := pCreateIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	pDeleteObject.Call(colorBmp)
	pDeleteObject.Call(maskBmp)
	return hIcon
}

func runTrayApp(cfg Config, cfgPath string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if r, _, _ := pSetProcessDpiCtx.Call(^uintptr(3)); r == 0 {
		pSetProcessDPIAware.Call()
	}

	mutexHandle, _, mutexErr := pCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(utf16Ptr("Local\\TolkTranslatorMutex"))))
	if mutexHandle != 0 {
		defer func() {
			if globalUI != nil && globalUI.mutexHandle != 0 {
				pCloseHandle.Call(globalUI.mutexHandle)
				globalUI.mutexHandle = 0
			} else if globalUI == nil && mutexHandle != 0 {
				pCloseHandle.Call(mutexHandle)
			}
		}()
		if errno, ok := mutexErr.(syscall.Errno); ok && errno == 183 {
			return nil
		}
	}

	hInst, _, _ := pGetModuleHandleW.Call(0)
	hIcon := createTolkTrayIcon()
	if hIcon == 0 {
		hIcon, _, _ = pLoadIconW.Call(0, 32512)
	}
	hCursor, _, _ := pLoadCursorW.Call(0, 32512)
	hHandCursor, _, _ := pLoadCursorW.Call(0, 32649)
	hIBeamCursor, _, _ := pLoadCursorW.Call(0, 32513)
	clsName := utf16Ptr("TolkWindow")
	badgeCls := utf16Ptr("TolkBadge")
	langCls := utf16Ptr("TolkLangPicker")

	bgBrush, _, _ := pCreateSolidBrush.Call(colBg)
	cardBrush, _, _ := pCreateSolidBrush.Call(colCardBg)

	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		LpfnWndProc:   syscall.NewCallback(wndProc),
		HInstance:     hInst,
		HIcon:         hIcon,
		HCursor:       hCursor,
		HbrBackground: bgBrush,
		LpszClassName: clsName,
	}
	pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	bwc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		LpfnWndProc:   syscall.NewCallback(badgeWndProc),
		HInstance:     hInst,
		HCursor:       hHandCursor,
		LpszClassName: badgeCls,
	}
	pRegisterClassExW.Call(uintptr(unsafe.Pointer(&bwc)))

	lwc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		LpfnWndProc:   syscall.NewCallback(langPickerWndProc),
		HInstance:     hInst,
		HCursor:       hCursor,
		HbrBackground: bgBrush,
		LpszClassName: langCls,
	}
	pRegisterClassExW.Call(uintptr(unsafe.Pointer(&lwc)))

	hwnd, _, err := pCreateWindowExW.Call(
		wsExTopmost|wsExToolWin|wsExComposited,
		uintptr(unsafe.Pointer(clsName)),
		uintptr(unsafe.Pointer(utf16Ptr("Tolk"))),
		wsPopup|wsClipChildren,
		100, 100, defaultPopupW, defaultPopupH,
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return err
	}
	if rgn, _, _ := pCreateRoundRectRgn.Call(0, 0, defaultPopupW+1, defaultPopupH+1, 16, 16); rgn != 0 {
		pSetWindowRgn.Call(hwnd, rgn, 1)
	}

	badgeHwnd, _, _ := pCreateWindowExW.Call(
		wsExTopmost|wsExToolWin|wsExNoActivate,
		uintptr(unsafe.Pointer(badgeCls)),
		0,
		wsPopup,
		0, 0, 36, 36,
		hwnd, 0, hInst, 0,
	)
	if rgn, _, _ := pCreateRoundRectRgn.Call(0, 0, 37, 37, 12, 12); rgn != 0 {
		pSetWindowRgn.Call(badgeHwnd, rgn, 1)
	}

	uiFont, _, _ := pCreateFontW.Call(20, 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 0, 0, uintptr(unsafe.Pointer(utf16Ptr("Segoe UI"))))
	smallFont, _, _ := pCreateFontW.Call(17, 0, 0, 0, 600, 0, 0, 0, 1, 0, 0, 0, 0, uintptr(unsafe.Pointer(utf16Ptr("Segoe UI"))))
	badgeFont, _, _ := pCreateFontW.Call(21, 0, 0, 0, 700, 0, 0, 0, 1, 0, 0, 4, 0, uintptr(unsafe.Pointer(utf16Ptr("Segoe UI"))))

	headerHwnd, _, _ := pCreateWindowExW.Call(
		0, uintptr(unsafe.Pointer(utf16Ptr("STATIC"))),
		uintptr(unsafe.Pointer(utf16Ptr("Tolk"))),
		wsChild|wsVisible,
		16, 18, 140, 24,
		hwnd, 100, hInst, 0,
	)
	defLy := computePopupLayout(defaultPopupW, defaultPopupH)
	editHwnd, _, _ := pCreateWindowExW.Call(
		0, uintptr(unsafe.Pointer(utf16Ptr("EDIT"))),
		0,
		wsChild|wsVisible|wsVScroll|esMultiline|esAutoVScroll,
		uintptr(defLy.Edit.Left), uintptr(defLy.Edit.Top), uintptr(defLy.Edit.Right-defLy.Edit.Left), uintptr(defLy.Edit.Bottom-defLy.Edit.Top),
		hwnd, 107, hInst, 0,
	)
	pSetWindowTheme.Call(editHwnd, uintptr(unsafe.Pointer(utf16Ptr("DarkMode_Explorer"))), 0)

	langHwnd, _, _ := pCreateWindowExW.Call(
		wsExTopmost|wsExToolWin|wsExComposited,
		uintptr(unsafe.Pointer(langCls)),
		uintptr(unsafe.Pointer(utf16Ptr("Select Language"))),
		wsPopup|wsClipChildren,
		120, 120, 320, 320,
		hwnd, 0, hInst, 0,
	)
	if rgn, _, _ := pCreateRoundRectRgn.Call(0, 0, 321, 321, 16, 16); rgn != 0 {
		pSetWindowRgn.Call(langHwnd, rgn, 1)
	}

	langSearchHw, _, _ := pCreateWindowExW.Call(
		0, uintptr(unsafe.Pointer(utf16Ptr("EDIT"))),
		0,
		wsChild|wsVisible|wsTabStop,
		22, 18, 276, 22,
		langHwnd, idLangSearch, hInst, 0,
	)
	pSendMessageW.Call(langSearchHw, emSetCueBanner, 1, uintptr(unsafe.Pointer(utf16Ptr("Search language..."))))
	langListHw, _, _ := pCreateWindowExW.Call(
		0, uintptr(unsafe.Pointer(utf16Ptr("LISTBOX"))),
		0,
		wsChild|wsVisible|wsVScroll|wsTabStop|lbsNotify|lbsOwnerDrawFixed|lbsHasStrings|lbsNoIntegralH,
		18, 60, 284, 200,
		langHwnd, idLangList, hInst, 0,
	)
	pSetWindowTheme.Call(langListHw, uintptr(unsafe.Pointer(utf16Ptr("DarkMode_Explorer"))), 0)

	if uiFont != 0 {
		pSendMessageW.Call(editHwnd, wmSetFont, uiFont, 1)
		pSendMessageW.Call(langSearchHw, wmSetFont, smallFont, 1)
		pSendMessageW.Call(langListHw, wmSetFont, smallFont, 1)
	}
	if smallFont != 0 {
		pSendMessageW.Call(headerHwnd, wmSetFont, smallFont, 1)
	}

	hookCb := syscall.NewCallback(mouseHookProc)
	hook, _, _ := pSetWindowsHookExW.Call(whMouseLL, hookCb, 0, 0)

	wmTaskbarCreated, _, _ := pRegisterWindowMsgW.Call(uintptr(unsafe.Pointer(utf16Ptr("TaskbarCreated"))))
	if pWtsRegSessionNotif.Find() == nil {
		pWtsRegSessionNotif.Call(hwnd, 0)
	}

	globalUI = &appUI{
		cfg:              cfg,
		cfgPath:          cfgPath,
		hInst:            hInst,
		mainHwnd:         hwnd,
		headerHwnd:       headerHwnd,
		editHwnd:         editHwnd,
		badgeHwnd:        badgeHwnd,
		langHwnd:         langHwnd,
		langSearchHw:     langSearchHw,
		langListHw:       langListHw,
		uiFont:           uiFont,
		smallFont:        smallFont,
		badgeFont:        badgeFont,
		bgBrush:          bgBrush,
		cardBrush:        cardBrush,
		mouseHook:        hook,
		hookCallback:     hookCb,
		wmTaskbarCreated: uint32(wmTaskbarCreated),
		trayIcon:         hIcon,
		ibeamCursor:      hIBeamCursor,
		mutexHandle:      mutexHandle,
		winW:             defaultPopupW,
		winH:             defaultPopupH,
	}

	if !isHotkeyDisabled(cfg.Hotkey) {
		mods, vk := parseHotkey(cfg.Hotkey)
		ok, _, _ := pRegisterHotKey.Call(hwnd, idHotkeyTranslate, uintptr(mods), uintptr(vk))
		if ok == 0 {
			pMessageBoxW.Call(0, uintptr(unsafe.Pointer(utf16Ptr("Could not register hotkey "+cfg.Hotkey))), uintptr(unsafe.Pointer(utf16Ptr("Tolk"))), 0x10)
		}
	}

	if !addTrayIcon(hwnd, hIcon, cfg.Hotkey) {
		pSetTimer.Call(hwnd, idTimerTrayRetry, 1000, 0)
	}
	if cfgPath != "" {
		_ = os.Remove(filepath.Join(filepath.Dir(cfgPath), "trace.log"))
	}
	globalUI.tracef("started pid=%d hook=0x%x ibeam=0x%x", os.Getpid(), hook, hIBeamCursor)

	const (
		wmKeyDown = 0x0100
		vkReturn  = 0x0D
		vkEscape  = 0x1B
		vkUp      = 0x26
		vkDown    = 0x28
		vkControl = 0x11
	)
	var m msg
	for {
		ret, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		if m.Message == wmKeyDown {
			if m.WParam == vkEscape {
				if vis, _, _ := pIsWindowVisible.Call(langHwnd); vis != 0 {
					pShowWindow.Call(langHwnd, swHide)
					continue
				}
				if vis, _, _ := pIsWindowVisible.Call(hwnd); vis != 0 {
					pShowWindow.Call(hwnd, swHide)
					continue
				}
			} else if m.WParam == vkReturn {
				if vis, _, _ := pIsWindowVisible.Call(langHwnd); vis != 0 {
					globalUI.applySelectedLang()
					continue
				}
				if m.Hwnd == editHwnd {
					ctrlState, _, _ := pGetKeyState.Call(vkControl)
					if (ctrlState & 0x8000) != 0 {
						txt := strings.TrimSpace(getWindowText(editHwnd))
						if txt != "" {
							globalUI.lastSource = txt
							globalUI.translateAndShow(txt)
						}
						continue
					}
				}
			} else if (m.WParam == vkDown || m.WParam == vkUp) && m.Hwnd == langSearchHw {
				pSendMessageW.Call(langListHw, wmKeyDown, m.WParam, m.LParam)
				continue
			}
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	return nil
}
