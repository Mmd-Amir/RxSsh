//go:build windows

package vault

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// SetKey is a no-op on Windows: secrets are sealed with DPAPI, which is bound
// to the Windows user account. (Other platforms use a host-supplied key.)
func SetKey(k []byte) error { return nil }

func blobOf(b []byte) *windows.DataBlob {
	if len(b) == 0 {
		return &windows.DataBlob{}
	}
	return &windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
}

func takeBlob(out *windows.DataBlob) []byte {
	if out.Data == nil || out.Size == 0 {
		return nil
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	src := unsafe.Slice(out.Data, out.Size)
	dst := make([]byte, len(src))
	copy(dst, src)
	for i := range src {
		src[i] = 0
	}
	return dst
}

func protect(plain, ent []byte) ([]byte, error) {
	var out windows.DataBlob
	name, _ := windows.UTF16PtrFromString("RX SSH")
	err := windows.CryptProtectData(blobOf(plain), name, blobOf(ent), 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	if err != nil {
		return nil, err
	}
	return takeBlob(&out), nil
}

func unprotect(sealed, ent []byte) ([]byte, error) {
	var out windows.DataBlob
	err := windows.CryptUnprotectData(blobOf(sealed), nil, blobOf(ent), 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	if err != nil {
		return nil, err
	}
	return takeBlob(&out), nil
}
