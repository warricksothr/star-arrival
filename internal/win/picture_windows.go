package win

import (
	"fmt"
	"image"
	"unsafe"

	"golang.org/x/sys/windows"
)

// picture copies part of the screen as the player sees it, with every window
// on it.
func picture(at image.Rectangle) (*image.RGBA, error) {
	screen, _, err := getDC.Call(0)
	if screen == 0 {
		return nil, fmt.Errorf("GetDC: %w", err)
	}
	defer releaseDC.Call(0, screen)
	dc, _, err := createCompatibleDC.Call(screen)
	if dc == 0 {
		return nil, fmt.Errorf("CreateCompatibleDC: %w", err)
	}
	defer deleteDC.Call(dc)
	h := bitmapInfoHeader{width: int32(at.Dx()), height: -int32(at.Dy()), planes: 1, bitCount: 32}
	h.size = uint32(unsafe.Sizeof(h))
	var bits unsafe.Pointer
	bitmap, _, err := createDIBSection.Call(dc, ptr(&h), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bitmap == 0 {
		return nil, fmt.Errorf("CreateDIBSection: %w", err)
	}
	defer deleteObject.Call(bitmap)
	old, _, _ := selectObject.Call(dc, bitmap)
	defer selectObject.Call(dc, old)
	const srcCopy, layeredToo = 0x00CC0020, 0x40000000
	copyScreen := func(how uintptr) (bool, error) {
		ok, _, err := bitBlt.Call(dc, 0, 0, uintptr(at.Dx()), uintptr(at.Dy()), screen, uintptr(at.Min.X), uintptr(at.Min.Y), how)
		return ok != 0, err
	}
	ok, err := copyScreen(srcCopy | layeredToo)
	if !ok {
		// Since Windows 8 a plain copy has layered windows in it as well.
		if ok, _ = copyScreen(srcCopy); !ok {
			return nil, fmt.Errorf("BitBlt: %w", err)
		}
	}
	gdiFlush.Call()
	img := image.NewRGBA(image.Rectangle{Max: at.Size()})
	src := unsafe.Slice((*byte)(bits), len(img.Pix))
	for i := 0; i < len(src); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = src[i+2], src[i+1], src[i], 255
	}
	return img, nil
}

// Open shows a folder in Explorer.
func Open(folder string) error {
	return windows.ShellExecute(0, utf16("open"), utf16(folder), nil, nil, windows.SW_SHOWNORMAL)
}
