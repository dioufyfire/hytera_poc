package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"flag"
	"math/big"
	"net"
	"os"
	"strings"
	"time"
)

// devCert crée un certificat auto-signé. En production, c'est Caddy qui fournit le certificat.
func devCert(args []string) error {
	f := flag.NewFlagSet("dev-cert", flag.ExitOnError)
	host := f.String("host", "", "adresses IP ou noms du serveur, séparés par des virgules (obligatoire)")
	cert := f.String("cert", "dev-cert.pem", "certificat à créer")
	key := f.String("key", "dev-key.pem", "clé privée à créer")
	f.Parse(args)
	if *host == "" {
		return errors.New("-host est obligatoire")
	}

	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return err
	}
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "ptt-server (test)"},
		NotBefore:             time.Now().Add(-24 * time.Hour),
		NotAfter:              time.Now().AddDate(1, 0, 0),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true, // permet de l'ajouter comme autorité de confiance
	}
	for h := range strings.SplitSeq(*host, ",") {
		if ip := net.ParseIP(h); ip != nil {
			template.IPAddresses = append(template.IPAddresses, ip)
		} else {
			template.DNSNames = append(template.DNSNames, h)
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, private.Public(), private)
	if err != nil {
		return err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		return err
	}
	if err := writeNew(*key, "PRIVATE KEY", keyDER); err != nil {
		return err
	}
	return writeNew(*cert, "CERTIFICATE", der)
}

// writeNew refuse d'écraser un fichier existant.
func writeNew(path, kind string, der []byte) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if err := pem.Encode(file, &pem.Block{Type: kind, Bytes: der}); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}
