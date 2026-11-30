//go:build windows

package main

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"syscall"
	"unsafe"
)

var user = syscall.NewLazyDLL("user32.dll")
var gdi = syscall.NewLazyDLL("gdi32.dll")

type rect struct{ left, top, right, bottom int32 }
type bitmapHeader struct {
	size                   uint32
	width, height          int32
	planes, bits           uint16
	compression, imageSize uint32
	x, y                   int32
	used, important        uint32
}

type busqueda struct {
	pid  int
	hwnd uintptr
}

var buscarVentana = syscall.NewCallback(func(w, arg uintptr) uintptr {
	datos := (*busqueda)(unsafe.Pointer(arg))

	var owner uint32
	user.NewProc("GetWindowThreadProcessId").Call(w, uintptr(unsafe.Pointer(&owner)))
	visible, _, _ := user.NewProc("IsWindowVisible").Call(w)
	var class [128]uint16
	user.NewProc("GetClassNameW").Call(w, uintptr(unsafe.Pointer(&class[0])), 128)
	if int(owner) == datos.pid && visible != 0 && syscall.UTF16ToString(class[:]) == "Chrome_WidgetWin_1" {
		datos.hwnd = w
		return 0
	}
	return 1
})

func capturaVentana(pid int) ([]byte, error) {
	datos := &busqueda{pid: pid}
	user.NewProc("EnumWindows").Call(buscarVentana, uintptr(unsafe.Pointer(datos)))
	hwnd := datos.hwnd
	if hwnd == 0 {
		return nil, fmt.Errorf("ventana de Chrome ausente")
	}
	var r rect
	user.NewProc("GetWindowRect").Call(hwnd, uintptr(unsafe.Pointer(&r)))
	w, h := int(r.right-r.left), int(r.bottom-r.top)
	if w <= 0 || h <= 0 || w*h > 20000000 {
		return nil, fmt.Errorf("dimensiones invalidas")
	}
	dc, _, _ := user.NewProc("GetWindowDC").Call(hwnd)
	defer user.NewProc("ReleaseDC").Call(hwnd, dc)
	mem, _, _ := gdi.NewProc("CreateCompatibleDC").Call(dc)
	defer gdi.NewProc("DeleteDC").Call(mem)
	bm, _, _ := gdi.NewProc("CreateCompatibleBitmap").Call(dc, uintptr(w), uintptr(h))
	defer gdi.NewProc("DeleteObject").Call(bm)
	old, _, _ := gdi.NewProc("SelectObject").Call(mem, bm)
	ok, _, _ := user.NewProc("PrintWindow").Call(hwnd, mem, 2)
	gdi.NewProc("SelectObject").Call(mem, old)
	if ok == 0 {
		return nil, fmt.Errorf("PrintWindow fallo")
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	info := bitmapHeader{width: int32(w), height: -int32(h), planes: 1, bits: 32}
	info.size = uint32(unsafe.Sizeof(info))
	n, _, _ := gdi.NewProc("GetDIBits").Call(mem, bm, 0, uintptr(h), uintptr(unsafe.Pointer(&img.Pix[0])), uintptr(unsafe.Pointer(&info)), 0)
	if int(n) != h {
		return nil, fmt.Errorf("bitmap incompleto")
	}
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+2] = img.Pix[i+2], img.Pix[i]
		img.Pix[i+3] = 255
	}
	var out bytes.Buffer
	err := png.Encode(&out, img)
	return out.Bytes(), err
}
