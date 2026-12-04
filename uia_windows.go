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

// checkUIASelection returns (hasText, supported):
// supported=true means the element implements UIA TextPattern and we definitively know if text is selected.
// supported=false means the app/element doesn't expose UIA TextPattern.
func checkUIASelection(pt point) (hasText bool, supported bool) {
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
		return false, false
	}
	defer comRelease(uia)

	const uiaTextPatternId = 10014
	var anySupported bool

	// Try ElementFromPoint first (index 7).
	var elem uintptr
	ptPacked := uintptr(uint32(pt.X)) | (uintptr(uint32(pt.Y)) << 32)
	if vtblCall(uia, 7, ptPacked, uintptr(unsafe.Pointer(&elem))) == 0 && elem != 0 {
		defer comRelease(elem)
		var pattern uintptr
		if vtblCall(elem, 16, uiaTextPatternId, uintptr(unsafe.Pointer(&pattern))) == 0 && pattern != 0 {
			has, ok := patternHasSelection(pattern)
			comRelease(pattern)
			if ok {
				anySupported = true
				if has {
					return true, true
				}
			}
		}
	}

	// Fallback to GetFocusedElement (index 8) in case point hit a wrapper or child without selection.
	var foc uintptr
	if vtblCall(uia, 8, uintptr(unsafe.Pointer(&foc))) == 0 && foc != 0 {
		defer comRelease(foc)
		var pattern uintptr
		if vtblCall(foc, 16, uiaTextPatternId, uintptr(unsafe.Pointer(&pattern))) == 0 && pattern != 0 {
			has, ok := patternHasSelection(pattern)
			comRelease(pattern)
			if ok {
				anySupported = true
				if has {
					return true, true
				}
			}
		}
	}

	return false, anySupported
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
