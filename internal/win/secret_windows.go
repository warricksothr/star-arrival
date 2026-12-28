package win

import (
	"errors"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

// SaveSecret writes a secret to a file, encrypted by Windows so that only this
// Windows account can read it.
func SaveSecret(name, secret string) error {
	if secret == "" {
		return errors.New("the secret is empty")
	}
	plain := []byte(secret)
	in := windows.DataBlob{Size: uint32(len(plain)), Data: &plain[0]}
	var out windows.DataBlob
	if err := windows.CryptProtectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return err
	}
	defer free(&out)
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		return err
	}
	return os.WriteFile(name, unsafe.Slice(out.Data, out.Size), 0o600)
}

// LoadSecret reads what SaveSecret wrote.
func LoadSecret(name string) (string, error) {
	b, err := os.ReadFile(name)
	if err != nil {
		return "", err
	}
	if len(b) == 0 {
		return "", errors.New("the file is empty")
	}
	in := windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return "", err
	}
	defer free(&out)
	return string(unsafe.Slice(out.Data, out.Size)), nil
}

func free(b *windows.DataBlob) {
	windows.LocalFree(windows.Handle(unsafe.Pointer(b.Data)))
}

// Only reports whether this is the only running program to claim name.
func Only(name string) bool {
	// The handle stays open until the program ends, which is the point.
	_, err := windows.CreateMutex(nil, false, utf16(name))
	return !errors.Is(err, windows.ERROR_ALREADY_EXISTS)
}
