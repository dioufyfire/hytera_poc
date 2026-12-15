package update

import (
	"os"
	"testing"
)

// L'APK compilé par Gradle, s'il existe : la lecture doit marcher sur un vrai fichier.
func TestManifestDUnVraiAPK(t *testing.T) {
	apk, err := os.ReadFile("../../../android/app/build/outputs/apk/debug/app-debug.apk")
	if err != nil {
		t.Skip("APK pas encore compilé")
	}
	m, err := ReadManifest(apk)
	if err != nil {
		t.Fatal(err)
	}
	if m.Package != "com.tenezis.pocpro" || m.VersionCode < 1 || m.VersionName == "" {
		t.Errorf("%+v", m)
	}
	t.Logf("%+v", m)
}

func TestManifestIllisible(t *testing.T) {
	for _, b := range [][]byte{nil, []byte("PK\x03\x04 pas un zip"), make([]byte, 100)} {
		if _, err := ReadManifest(b); err == nil {
			t.Errorf("%q accepté", b)
		}
	}
}

// Un manifeste abîmé est refusé sans faire tomber le serveur.
func TestManifestTronque(t *testing.T) {
	apk, err := os.ReadFile("../../../android/app/build/outputs/apk/debug/app-debug.apk")
	if err != nil {
		t.Skip("APK pas encore compilé")
	}
	raw := manifestBytes(t, apk)
	for n := range len(raw) {
		parseAXML(raw[:n])
		bad := append([]byte(nil), raw...)
		bad[n] ^= 0xff
		parseAXML(bad)
	}
}
