package history

import (
	"bufio"
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Les enregistrements sont chiffrés en AES-256-GCM avant d'être écrits. Un fichier contient :
//
//	« PPV1 » | numéro de clé (8 octets) | nonce (12 octets) | son chiffré et son étiquette
//
// L'en-tête et le numéro de l'enregistrement sont authentifiés : un fichier modifié, ou mis à la place
// d'un autre, est refusé. Les fichiers d'avant le chiffrement commencent par « OggS » et restent lisibles.

const (
	sealedMagic = "PPV1"
	keyIDSize   = 8
	nonceSize   = 12
	headerSize  = len(sealedMagic) + keyIDSize + nonceSize
)

// ErrUnreadable : la clé de cet enregistrement manque, ou le fichier est abîmé.
var ErrUnreadable = errors.New("enregistrement indéchiffrable")

type keyID [keyIDSize]byte

// keyring contient les clés du fichier de clés, une par ligne en base64. La dernière chiffre ;
// les autres servent seulement à relire, par exemple après une restauration.
type keyring struct {
	keys    map[keyID]cipher.AEAD
	current keyID
	created bool // le fichier n'existait pas
}

// openKeyring lit le fichier de clés, ou le crée avec une clé au hasard s'il n'existe pas.
func openKeyring(path string) (*keyring, error) {
	raw, err := os.ReadFile(path)
	created := errors.Is(err, os.ErrNotExist)
	if created {
		raw, err = createKey(path)
	}
	if err != nil {
		return nil, fmt.Errorf("clé des enregistrements : %w", err)
	}
	k := &keyring{keys: map[keyID]cipher.AEAD{}, created: created}
	lines := bufio.NewScanner(bytes.NewReader(raw))
	for n := 1; lines.Scan(); n++ {
		line := strings.TrimSpace(lines.Text())
		if line == "" || line[0] == '#' {
			continue
		}
		key, err := base64.StdEncoding.DecodeString(line)
		if err != nil || len(key) != 32 {
			// Ne pas montrer la ligne : elle peut contenir une clé mal recopiée.
			return nil, fmt.Errorf("clé des enregistrements : ligne %d de %s illisible", n, path)
		}
		block, err := aes.NewCipher(key)
		if err != nil {
			return nil, err
		}
		aead, err := cipher.NewGCM(block)
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(append([]byte("pocpro enregistrements "), key...))
		k.current = keyID(sum[:keyIDSize])
		k.keys[k.current] = aead
	}
	if len(k.keys) == 0 {
		return nil, fmt.Errorf("clé des enregistrements : %s est vide", path)
	}
	return k, nil
}

func createKey(path string) ([]byte, error) {
	key := make([]byte, 32)
	rand.Read(key) // n'échoue jamais
	raw := []byte("# Clé des enregistrements vocaux PoC Pro. Sans elle, ils sont perdus.\n" +
		base64.StdEncoding.EncodeToString(key) + "\n")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	return raw, replaceFile(path, raw)
}

func (k *keyring) seal(id int64, sound []byte) []byte {
	out := make([]byte, headerSize, headerSize+len(sound)+16)
	copy(out, sealedMagic)
	copy(out[len(sealedMagic):], k.current[:])
	nonce := out[headerSize-nonceSize:]
	rand.Read(nonce)
	return k.keys[k.current].Seal(out, nonce, sound, extra(out, id))
}

// open rend le son d'un fichier, chiffré ou d'avant le chiffrement.
func (k *keyring) open(id int64, data []byte) ([]byte, error) {
	if isClear(data) {
		return data, nil
	}
	if len(data) < headerSize || !isSealed(data) {
		return nil, fmt.Errorf("%w : fichier abîmé", ErrUnreadable)
	}
	aead := k.keys[keyID(data[len(sealedMagic):])]
	if aead == nil {
		return nil, fmt.Errorf("%w : sa clé n'est pas dans le fichier de clés", ErrUnreadable)
	}
	sound, err := aead.Open(nil, data[headerSize-nonceSize:headerSize], data[headerSize:], extra(data, id))
	if err != nil {
		return nil, fmt.Errorf("%w : fichier abîmé ou modifié", ErrUnreadable)
	}
	return sound, nil
}

func isClear(data []byte) bool  { return bytes.HasPrefix(data, []byte("OggS")) }
func isSealed(data []byte) bool { return bytes.HasPrefix(data, []byte(sealedMagic)) }

// extra donne ce qui est authentifié sans être chiffré.
func extra(header []byte, id int64) []byte {
	return binary.BigEndian.AppendUint64(bytes.Clone(header[:headerSize]), uint64(id))
}

// replaceFile écrit à côté puis renomme : le fichier est toujours complet, l'ancien ou le nouveau.
func replaceFile(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*") // droits 0600
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		return err
	}
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}
