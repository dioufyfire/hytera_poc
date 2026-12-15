package update

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"unicode/utf16"
)

// Manifest est ce que l'on lit dans un APK : son application et sa version.
type Manifest struct {
	Package     string
	VersionCode int
	VersionName string
}

var errManifest = errors.New("fichier qui n'est pas une application Android")

// ReadManifest lit le AndroidManifest.xml compilé (format AXML) d'un APK.
func ReadManifest(apk []byte) (Manifest, error) {
	z, err := zip.NewReader(bytes.NewReader(apk), int64(len(apk)))
	if err != nil {
		return Manifest{}, errManifest
	}
	for _, f := range z.File {
		if f.Name != "AndroidManifest.xml" || f.UncompressedSize64 > 4<<20 {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return Manifest{}, errManifest
		}
		raw, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			return Manifest{}, errManifest
		}
		return parseAXML(raw)
	}
	return Manifest{}, errManifest
}

const (
	chunkStringPool   = 0x0001
	chunkXML          = 0x0003
	chunkStartElement = 0x0102

	typeString = 0x03
	typeIntDec = 0x10
	typeIntHex = 0x11
)

func parseAXML(b []byte) (Manifest, error) {
	u16 := func(at int) int { return int(binary.LittleEndian.Uint16(b[at:])) }
	u32 := func(at int) int { return int(binary.LittleEndian.Uint32(b[at:])) }
	if len(b) < 8 || u16(0) != chunkXML {
		return Manifest{}, errManifest
	}
	var strs []string
	for at := u16(2); at+8 <= len(b); {
		kind, size := u16(at), u32(at+4)
		if size < 8 || at+size > len(b) {
			return Manifest{}, errManifest
		}
		switch kind {
		case chunkStringPool:
			strs = stringPool(b[at : at+size])
		case chunkStartElement: // le premier élément est <manifest>
			if strs == nil || at+36 > len(b) {
				return Manifest{}, errManifest
			}
			str := func(i int) string {
				if i >= 0 && i < len(strs) {
					return strs[i]
				}
				return ""
			}
			if str(u32(at+20)) != "manifest" {
				return Manifest{}, errManifest
			}
			var m Manifest
			first, step, count := at+16+u16(at+24), u16(at+26), u16(at+28)
			for i := range count {
				a := first + i*step
				if a+20 > at+size {
					return Manifest{}, errManifest
				}
				name, raw, kind, data := str(u32(a+4)), int32(u32(a+8)), b[a+15], u32(a+16)
				value := ""
				if raw >= 0 {
					value = str(int(raw))
				} else if kind == typeString {
					value = str(data)
				}
				switch name {
				case "package":
					m.Package = value
				case "versionName":
					m.VersionName = value
				case "versionCode":
					if kind == typeIntDec || kind == typeIntHex {
						m.VersionCode = data
					}
				}
			}
			if m.Package == "" || m.VersionCode <= 0 {
				return Manifest{}, errManifest
			}
			return m, nil
		}
		at += size
	}
	return Manifest{}, errManifest
}

// stringPool décode la table des chaînes, en UTF-8 ou en UTF-16.
func stringPool(b []byte) []string {
	if len(b) < 28 {
		return nil
	}
	count := int(binary.LittleEndian.Uint32(b[8:]))
	utf8 := binary.LittleEndian.Uint32(b[16:])&0x100 != 0
	start := int(binary.LittleEndian.Uint32(b[20:]))
	if count > 100_000 || 28+4*count > len(b) {
		return nil
	}
	out := make([]string, count)
	for i := range count {
		at := start + int(binary.LittleEndian.Uint32(b[28+4*i:]))
		if at >= len(b) {
			continue
		}
		if utf8 {
			_, skip := readUTF8Len(b, at) // d'abord le nombre de caractères, inutile ici
			at += skip
			n, skip := readUTF8Len(b, at) // puis le nombre d'octets
			if at+skip+n <= len(b) {
				out[i] = string(b[at+skip : at+skip+n])
			}
			continue
		}
		if at+2 > len(b) {
			continue
		}
		n := int(binary.LittleEndian.Uint16(b[at:]))
		at += 2
		if n&0x8000 != 0 && at+2 <= len(b) {
			n = (n&0x7fff)<<16 | int(binary.LittleEndian.Uint16(b[at:]))
			at += 2
		}
		if at+2*n > len(b) {
			continue
		}
		units := make([]uint16, n)
		for j := range units {
			units[j] = binary.LittleEndian.Uint16(b[at+2*j:])
		}
		out[i] = string(utf16.Decode(units))
	}
	return out
}

func readUTF8Len(b []byte, at int) (n, skip int) {
	if at >= len(b) {
		return 0, 1
	}
	if b[at]&0x80 == 0 {
		return int(b[at]), 1
	}
	if at+1 >= len(b) {
		return 0, 1
	}
	return int(b[at]&0x7f)<<8 | int(b[at+1]), 2
}
