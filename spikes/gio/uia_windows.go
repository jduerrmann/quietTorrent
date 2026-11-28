//go:build windows

package main

// A minimal UI Automation provider in pure Go: the window becomes a fragment
// root with one child, the "open torrent" button. Enough to test whether
// screen readers can see Gio widgets this way (Q-010); not product code.

import (
	"image"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32  = windows.NewLazySystemDLL("user32.dll")
	uiacore = windows.NewLazySystemDLL("uiautomationcore.dll")
	oleaut  = windows.NewLazySystemDLL("oleaut32.dll")

	setWindowLongPtr  = user32.NewProc("SetWindowLongPtrW")
	callWindowProc    = user32.NewProc("CallWindowProcW")
	clientToScreen    = user32.NewProc("ClientToScreen")
	getDpiForWindow   = user32.NewProc("GetDpiForWindow")
	returnRawProvider = uiacore.NewProc("UiaReturnRawElementProvider")
	hostFromHwnd      = uiacore.NewProc("UiaHostProviderFromHwnd")
	sysAllocString    = oleaut.NewProc("SysAllocString")
	safeArrayCreate   = oleaut.NewProc("SafeArrayCreateVector")
	safeArrayPut      = oleaut.NewProc("SafeArrayPutElement")
)

const (
	wmGetObject     = 0x003D
	uiaRootObjectID = -25
	gwlpWndProc     = ^uintptr(3) // -4

	sOK          = 0
	eNoInterface = 0x80004002

	vtEmpty = 0
	vtI4    = 3
	vtBSTR  = 8
	vtBool  = 11

	providerServerSide = 0x2

	propControlType   = 30003
	propName          = 30005
	propFocusable     = 30009
	propAutomationID  = 30011
	propIsControl     = 30016
	propIsContent     = 30017
	controlTypeButton = 50000

	navParent     = 0
	navFirstChild = 3
	navLastChild  = 4
)

func guid(s string) windows.GUID {
	g, err := windows.GUIDFromString(s)
	if err != nil {
		panic(err)
	}
	return g
}

var (
	iidUnknown      = guid("{00000000-0000-0000-C000-000000000046}")
	iidSimple       = guid("{D6DD68D1-86FD-4332-8666-9ABEDEA2D24C}")
	iidFragment     = guid("{F7063DA8-8359-439C-9297-BBC5299A7D87}")
	iidFragmentRoot = guid("{620CE2A5-AB8F-40A9-86CB-DE3C75599B58}")
)

// iface is a COM interface pointer target: a vtable pointer plus its node.
type iface struct {
	vtbl *[16]uintptr
	node *node
}

type node struct {
	root     bool
	simple   iface
	fragment iface
	fragRoot iface
}

type variant struct {
	vt      uint16
	_, _, _ uint16
	val     uintptr
	_       uintptr
}

var (
	hwnd     uintptr
	origProc uintptr
	rootNode = &node{root: true}
	button   = &node{}

	rectMu  sync.Mutex
	btnRect image.Rectangle

	simpleVtbl, fragmentVtbl, fragRootVtbl [16]uintptr
	vtblOnce                               sync.Once
)

func setButtonRect(r image.Rectangle) {
	rectMu.Lock()
	btnRect = r
	rectMu.Unlock()
}

func dpiForWindow(h uintptr) uintptr {
	r, _, _ := getDpiForWindow.Call(h)
	return r
}

func hookUIA(h uintptr) {
	if origProc != 0 {
		return // already hooked; a second hook would make origProc our own proc
	}
	vtblOnce.Do(buildVtables)
	hwnd = h
	for _, n := range []*node{rootNode, button} {
		n.simple = iface{&simpleVtbl, n}
		n.fragment = iface{&fragmentVtbl, n}
		n.fragRoot = iface{&fragRootVtbl, n}
	}
	origProc, _, _ = setWindowLongPtr.Call(h, gwlpWndProc, syscall.NewCallback(wndProc))
}

func wndProc(h, msg, wp, lp uintptr) uintptr {
	if msg == wmGetObject && int32(uint32(lp)) == uiaRootObjectID {
		r, _, _ := returnRawProvider.Call(h, wp, lp, uintptr(unsafe.Pointer(&rootNode.simple)))
		return r
	}
	r, _, _ := callWindowProc.Call(origProc, h, msg, wp, lp)
	return r
}

func buildVtables() {
	unknown := []uintptr{
		syscall.NewCallback(queryInterface),
		syscall.NewCallback(func(*iface) uintptr { return 1 }),
		syscall.NewCallback(func(*iface) uintptr { return 1 }),
	}
	copy(simpleVtbl[:], append(unknown,
		syscall.NewCallback(providerOptions),
		syscall.NewCallback(patternProvider),
		syscall.NewCallback(propertyValue),
		syscall.NewCallback(hostProvider),
	))
	copy(fragmentVtbl[:], append(unknown,
		syscall.NewCallback(navigate),
		syscall.NewCallback(runtimeID),
		syscall.NewCallback(boundingRect),
		syscall.NewCallback(func(_ *iface, out *uintptr) uintptr { *out = 0; return sOK }),
		syscall.NewCallback(func(*iface) uintptr { return sOK }),
		syscall.NewCallback(fragmentRoot),
	))
	copy(fragRootVtbl[:], append(unknown,
		// ElementProviderFromPoint(x, y double, out): the doubles arrive in
		// XMM registers, so only the out pointer in the fourth slot is read.
		syscall.NewCallback(func(_ *iface, _, _ uintptr, out *uintptr) uintptr {
			*out = uintptr(unsafe.Pointer(&button.fragment))
			return sOK
		}),
		syscall.NewCallback(func(_ *iface, out *uintptr) uintptr { *out = 0; return sOK }),
	))
}

func queryInterface(this *iface, riid *windows.GUID, out *uintptr) uintptr {
	n := this.node
	switch *riid {
	case iidUnknown, iidSimple:
		*out = uintptr(unsafe.Pointer(&n.simple))
	case iidFragment:
		*out = uintptr(unsafe.Pointer(&n.fragment))
	case iidFragmentRoot:
		if !n.root {
			*out = 0
			return eNoInterface
		}
		*out = uintptr(unsafe.Pointer(&n.fragRoot))
	default:
		*out = 0
		return eNoInterface
	}
	return sOK
}

func providerOptions(_ *iface, out *int32) uintptr {
	*out = providerServerSide
	return sOK
}

func patternProvider(_ *iface, _ uintptr, out *uintptr) uintptr {
	*out = 0
	return sOK
}

func bstr(s string) uintptr {
	p, _ := windows.UTF16PtrFromString(s)
	r, _, _ := sysAllocString.Call(uintptr(unsafe.Pointer(p)))
	return r
}

func propertyValue(this *iface, id uintptr, out *variant) uintptr {
	*out = variant{vt: vtEmpty}
	if this.node.root {
		return sOK // the host provider supplies the window's properties
	}
	switch int32(uint32(id)) {
	case propName:
		*out = variant{vt: vtBSTR, val: bstr(buttonLabel)}
	case propAutomationID:
		*out = variant{vt: vtBSTR, val: bstr("openTorrent")}
	case propControlType:
		*out = variant{vt: vtI4, val: controlTypeButton}
	case propFocusable, propIsControl, propIsContent:
		*out = variant{vt: vtBool, val: 0xFFFF}
	}
	return sOK
}

func hostProvider(this *iface, out *uintptr) uintptr {
	*out = 0
	if this.node.root {
		r, _, _ := hostFromHwnd.Call(hwnd, uintptr(unsafe.Pointer(out)))
		return r
	}
	return sOK
}

func navigate(this *iface, dir uintptr, out *uintptr) uintptr {
	*out = 0
	d := int32(uint32(dir))
	switch {
	case this.node.root && (d == navFirstChild || d == navLastChild):
		*out = uintptr(unsafe.Pointer(&button.fragment))
	case !this.node.root && d == navParent:
		*out = uintptr(unsafe.Pointer(&rootNode.fragment))
	}
	return sOK
}

func runtimeID(this *iface, out *uintptr) uintptr {
	*out = 0
	if this.node.root {
		return sOK
	}
	sa, _, _ := safeArrayCreate.Call(vtI4, 0, 2)
	for i, v := range []int32{3, 1} { // UiaAppendRuntimeId, then our id
		idx := int32(i)
		safeArrayPut.Call(sa, uintptr(unsafe.Pointer(&idx)), uintptr(unsafe.Pointer(&v)))
	}
	*out = sa
	return sOK
}

func boundingRect(this *iface, out *[4]float64) uintptr {
	*out = [4]float64{}
	if this.node.root {
		return sOK
	}
	rectMu.Lock()
	r := btnRect
	rectMu.Unlock()
	pt := [2]int32{int32(r.Min.X), int32(r.Min.Y)}
	clientToScreen.Call(hwnd, uintptr(unsafe.Pointer(&pt)))
	*out = [4]float64{float64(pt[0]), float64(pt[1]), float64(r.Dx()), float64(r.Dy())}
	return sOK
}

func fragmentRoot(_ *iface, out *uintptr) uintptr {
	*out = uintptr(unsafe.Pointer(&rootNode.fragRoot))
	return sOK
}
