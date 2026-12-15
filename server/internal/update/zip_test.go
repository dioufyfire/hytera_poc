package update

import (
	"archive/zip"
	"bytes"
	"io"
	"testing"
)

func manifestBytes(t *testing.T, apk []byte) []byte {
	z, err := zip.NewReader(bytes.NewReader(apk), int64(len(apk)))
	if err != nil {
		t.Fatal(err)
	}
	f, err := z.Open("AndroidManifest.xml")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	raw, _ := io.ReadAll(f)
	return raw
}
