// Package payload pins the upstream release and extracts only the runtime we use.
package payload

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const Archive = "easytier-windows-x86_64-v2.7.2.zip"
const URL = "https://github.com/EasyTier/EasyTier/releases/download/v2.7.2/" + Archive
const Digest = "db80fa6721df18cd2a11df9a9ee5061fc39d6ce2ffca005f213eb2b5d9c8bc95"

var hashes = map[string]string{
	"easytier-core.exe": "e0b4c1fdb1041e179235451ad6433d691e4b2978e87e8c762db48cb7baa747a9",
	"easytier-cli.exe":  "2fe5d84768fa6e9942715310306f6759fc108a8f7715a446ac9e75eb6d3ac611",
	"Packet.dll":        "c7c03a87eac7243ccbe331554624b18803010b740e311fc8cfddb573096eacac",
	"wintun.dll":        "e5da8447dc2c320edc0fc52fa01885c103de8c118481f683643cacc3220dafce",
}

func Verify(dir string) error {
	for n, d := range hashes {
		f, e := os.Open(filepath.Join(dir, n))
		if e != nil {
			return e
		}
		h := sha256.New()
		_, e = io.Copy(h, f)
		f.Close()
		if e != nil || fmt.Sprintf("%x", h.Sum(nil)) != d {
			return fmt.Errorf("checksum: %s", n)
		}
	}
	return nil
}
func Extract(data []byte, dir string) error {
	if fmt.Sprintf("%x", sha256.Sum256(data)) != Digest {
		return fmt.Errorf("archive checksum")
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	if err = os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	for n, d := range hashes {
		r, e := zr.Open("easytier-windows-x86_64/" + n)
		if e != nil {
			return e
		}
		b, e := io.ReadAll(io.LimitReader(r, 32<<20))
		r.Close()
		if e != nil || fmt.Sprintf("%x", sha256.Sum256(b)) != d {
			return fmt.Errorf("invalid %s", n)
		}
		if e = os.WriteFile(filepath.Join(dir, n), b, 0644); e != nil {
			return e
		}
	}
	return Verify(dir)
}
