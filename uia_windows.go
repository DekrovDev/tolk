//go:build windows

package main

import (
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

var (
	ole32    = syscall.NewLazyDLL("ole32.dll")
	oleaut32 = syscall.NewLazyDLL("oleaut32.dll")
	psapi    = syscall.NewLazyDLL("kernel32.dll")

	pCoInitializeEx   = ole32.NewProc("CoInitializeEx")
	pCoUninitialize   = ole32.NewProc("CoUninitialize")
	pCoCreateInstance = ole32.NewProc("CoCreateInstance")
	pSysStringLen     = oleaut32.NewProc("SysStringLen")
	pSysFreeString    = oleaut32.NewProc("SysFreeString")

	pGetWindowThreadProcessId  = user32.NewProc("GetWindowThreadProcessId")
	pOpenProcess               = kernel32.NewProc("OpenProcess")
	pQueryFullProcessImageName = kernel32.NewProc("QueryFullProcessImageNameW")
)

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	clsidCUIAutomation = guid{0xff48dba4, 0x60ef, 0x4201, [8]byte{0xaa, 0x87, 0x54, 0x10, 0x3e, 0xef, 0x59, 0x4e}}
	iidIUIAutomation   = guid{0x30cbe57d, 0xd9d0, 0x452a, [8]byte{0xab, 0x13, 0x7a, 0xc5, 0xac, 0x48, 0x25, 0xee}}
)

type comObj struct {
	vtbl *uintptr
}

func vtblCall(obj uintptr, index uintptr, args ...uintptr) uintptr {
	vtbl := *(*uintptr)(unsafe.Pointer(obj))
	fn := *(*uintptr)(unsafe.Pointer(vtbl + index*unsafe.Sizeof(uintptr(0))))
	all := make([]uintptr, 0, len(args)+1)
	all = append(all, obj)
	all = append(all, args...)
	r, _, _ := syscall.SyscallN(fn, all...)
	return r
}

func comRelease(obj uintptr) {
	if obj != 0 {
		vtblCall(obj, 2) // IUnknown::Release
	}
}

func patternHasSelection(pattern uintptr) (hasText bool, ok bool) {
	var arr uintptr
	hr := vtblCall(pattern, 5, uintptr(unsafe.Pointer(&arr))) // IUIAutomationTextPattern::GetSelection
	if hr != 0 || arr == 0 {
		return false, false
	}
	defer comRelease(arr)

	var count int32
	hr = vtblCall(arr, 3, uintptr(unsafe.Pointer(&count))) // IUIAutomationTextRangeArray::get_Length
	if hr != 0 {
		return false, false
	}
	if count <= 0 {
		return false, true
	}

	for i := int32(0); i < count; i++ {
		var rng uintptr
		if vtblCall(arr, 4, uintptr(i), uintptr(unsafe.Pointer(&rng))) == 0 && rng != 0 { // GetElement
			var bstr uintptr
			// IUIAutomationTextRange::GetText is vtable index 12 (index 13 is Move).
			if vtblCall(rng, 12, 16, uintptr(unsafe.Pointer(&bstr))) == 0 && bstr != 0 {
				l, _, _ := pSysStringLen.Call(bstr)
				pSysFreeString.Call(bstr)
				if l > 0 {
					comRelease(rng)
					return true, true
				}
			}
			comRelease(rng)
		}
	}
	return false, true
}

type uiaSelectionInfo struct {
	HasText        bool
	Supported      bool
	NonTextControl bool
	TextLikeTarget bool
	DirectTextHit  bool
	ControlType    int32
}

func isNonTextControlType(ctrlType int32, procName string) bool {
	switch ctrlType {
	case 50000, // Button
		50002, // CheckBox
		50009, // Menu
		50010, // MenuBar
		50011, // MenuItem
		50012, // ProgressBar
		50013, // RadioButton
		50014, // ScrollBar
		50015, // Slider
		50016, // Spinner
		50019, // TabItem
		50027, // Thumb
		50037, // TitleBar
		50038: // Separator
		return true
	case 50007, // ListItem
		50008, // List
		50024: // TreeItem
		return procName == "explorer.exe"
	}
	return false
}

func elementTextPatternSelection(elem uintptr) (hasText bool, supported bool) {
	const uiaTextPatternId = 10014
	var pattern uintptr
	if vtblCall(elem, 16, uiaTextPatternId, uintptr(unsafe.Pointer(&pattern))) == 0 && pattern != 0 {
		has, ok := patternHasSelection(pattern)
		comRelease(pattern)
		return has, ok
	}
	return false, false
}

func checkElementHierarchySelection(startElem uintptr, walker uintptr, maxAncestors int) (hasText bool, supported bool) {
	if has, ok := elementTextPatternSelection(startElem); ok {
		supported = true
		if has {
			return true, true
		}
	}

	// TextChildPattern (10029) links inline text nodes in browsers to their enclosing TextPattern container.
	const uiaTextChildPatternId = 10029
	var childPat uintptr
	if vtblCall(startElem, 16, uiaTextChildPatternId, uintptr(unsafe.Pointer(&childPat))) == 0 && childPat != 0 {
		var container uintptr
		if vtblCall(childPat, 3, uintptr(unsafe.Pointer(&container))) == 0 && container != 0 { // get_TextContainer
			if has, ok := elementTextPatternSelection(container); ok {
				supported = true
				if has {
					comRelease(container)
					comRelease(childPat)
					return true, true
				}
			}
			comRelease(container)
		}
		comRelease(childPat)
	}

	if walker == 0 || maxAncestors <= 0 {
		return false, supported
	}
	cur := startElem
	var ownCur bool
	for depth := 0; depth < maxAncestors; depth++ {
		var parent uintptr
		if vtblCall(walker, 3, cur, uintptr(unsafe.Pointer(&parent))) != 0 || parent == 0 {
			break
		}
		if ownCur {
			comRelease(cur)
		}
		cur = parent
		ownCur = true
		if has, ok := elementTextPatternSelection(cur); ok {
			supported = true
			if has {
				comRelease(cur)
				return true, true
			}
		}
	}
	if ownCur {
		comRelease(cur)
	}
	return false, supported
}

func inspectElementAtPoint(uia, walker uintptr, pt point, procName string, maxAncestors int) uiaSelectionInfo {
	var out uiaSelectionInfo
	var elem uintptr
	ptPacked := uintptr(uint32(pt.X)) | (uintptr(uint32(pt.Y)) << 32)
	if vtblCall(uia, 7, ptPacked, uintptr(unsafe.Pointer(&elem))) != 0 || elem == 0 {
		return out
	}
	defer comRelease(elem)

	var ctrlType int32
	if vtblCall(elem, 21, uintptr(unsafe.Pointer(&ctrlType))) == 0 { // get_CurrentControlType
		out.ControlType = ctrlType
		out.NonTextControl = isNonTextControlType(ctrlType, procName)
		out.DirectTextHit = ctrlType == 50004 || ctrlType == 50020
		out.TextLikeTarget = out.DirectTextHit || ctrlType == 50030
	}
	has, sup := checkElementHierarchySelection(elem, walker, maxAncestors)
	out.Supported = sup
	out.HasText = has
	return out
}

func inspectUIADragSelection(downPt, upPt point, procName string) uiaSelectionInfo {
	var out uiaSelectionInfo

	// Pin goroutine to one OS thread for the entire COM/UIA call lifetime.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hr, _, _ := pCoInitializeEx.Call(0, 0x0) // COINIT_MULTITHREADED
	if hr == 0 || hr == 1 {
		defer pCoUninitialize.Call()
	}

	var uia uintptr
	hr, _, _ = pCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidCUIAutomation)),
		0,
		1|4, // CLSCTX_INPROC_SERVER | CLSCTX_LOCAL_SERVER
		uintptr(unsafe.Pointer(&iidIUIAutomation)),
		uintptr(unsafe.Pointer(&uia)),
	)
	if hr != 0 || uia == 0 {
		return out
	}
	defer comRelease(uia)

	var walker uintptr
	_ = vtblCall(uia, 14, uintptr(unsafe.Pointer(&walker))) // get_ControlViewWalker
	if walker != 0 {
		defer comRelease(walker)
	}

	// Traverse up to 20 ancestors so deeply nested DOMs (e.g. Gmail tables in Firefox) reach Document TextPattern.
	endInfo := inspectElementAtPoint(uia, walker, upPt, procName, 20)
	if endInfo.HasText {
		return endInfo
	}

	out = endInfo
	// When dragging from text onto a trailing button/link (e.g. "Accedi" in Gmail),
	// only treat NonTextControl as blocking if the drag actually started on a UI control.
	if downPt.X != upPt.X || downPt.Y != upPt.Y {
		startInfo := inspectElementAtPoint(uia, walker, downPt, procName, 20)
		if startInfo.Supported {
			out.Supported = true
		}
		if startInfo.HasText {
			out.HasText = true
			out.NonTextControl = false
			return out
		}
		out.NonTextControl = startInfo.NonTextControl
		if startInfo.DirectTextHit {
			out.DirectTextHit = true
			out.TextLikeTarget = true
		}
		// If drag started and ended in margins around a paragraph, probe the midpoint once.
		if !out.NonTextControl && !out.DirectTextHit {
			midPt := point{X: (downPt.X + upPt.X) / 2, Y: (downPt.Y + upPt.Y) / 2}
			midInfo := inspectElementAtPoint(uia, walker, midPt, procName, 20)
			if midInfo.Supported {
				out.Supported = true
			}
			if midInfo.HasText {
				out.HasText = true
				return out
			}
			if midInfo.DirectTextHit {
				out.DirectTextHit = true
				out.TextLikeTarget = true
			}
		}
	}

	// Fallback to GetFocusedElement (index 8) when cursor is on a wrapper or slightly outside the input.
	var foc uintptr
	if vtblCall(uia, 8, uintptr(unsafe.Pointer(&foc))) == 0 && foc != 0 {
		defer comRelease(foc)
		has, sup := checkElementHierarchySelection(foc, walker, 8)
		if sup {
			out.Supported = true
		}
		if has {
			out.HasText = true
			return out
		}
	}

	return out
}

func inspectUIASelection(pt point, procName string) uiaSelectionInfo {
	return inspectUIADragSelection(pt, pt, procName)
}

// checkUIASelection returns (hasText, supported) for UI Automation TextPattern selection.
func checkUIASelection(pt point) (hasText bool, supported bool) {
	info := inspectUIASelection(pt, "")
	return info.HasText, info.Supported
}

func foregroundProcessName() string {
	fg, _, _ := pGetForegroundWindow.Call()
	if fg == 0 {
		return ""
	}
	var pid uint32
	pGetWindowThreadProcessId.Call(fg, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return ""
	}
	const processQueryLimitedInfo = 0x1000
	h, _, _ := pOpenProcess.Call(processQueryLimitedInfo, 0, uintptr(pid))
	if h == 0 {
		return ""
	}
	defer pCloseHandle.Call(h)
	buf := make([]uint16, 260)
	sz := uint32(len(buf))
	r, _, _ := pQueryFullProcessImageName.Call(h, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&sz)))
	if r == 0 || sz == 0 {
		return ""
	}
	full := strings.ToLower(syscall.UTF16ToString(buf[:sz]))
	if idx := strings.LastIndexByte(full, '\\'); idx >= 0 {
		return full[idx+1:]
	}
	return full
}
