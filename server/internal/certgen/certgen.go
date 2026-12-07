package certgen

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"time"

	pkcs12 "software.sslmate.com/src/go-pkcs12"
)

// InitCA generates a private Root CA (ca.crt + ca.key) for optional mTLS client authentication.
func InitCA(outDir, commonName string, validYears int) (certPath, keyPath string, err error) {
	if err := os.MkdirAll(outDir, 0o700); err != nil {
		return "", "", err
	}
	if commonName == "" {
		commonName = "FamilyAgent Private Root CA"
	}
	if validYears <= 0 {
		validYears = 10
	}

	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", "", err
	}
	serial, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	now := time.Now().UTC()

	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   commonName,
			Organization: []string{"FamilyAgent"},
		},
		NotBefore:             now.Add(-1 * time.Hour),
		NotAfter:              now.AddDate(validYears, 0, 0),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLenZero:        true,
	}

	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		return "", "", err
	}

	certPath = filepath.Join(outDir, "ca.crt")
	keyPath = filepath.Join(outDir, "ca.key")

	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyDER, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		return "", "", err
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})

	if err := os.WriteFile(certPath, certPEM, 0o644); err != nil {
		return "", "", err
	}
	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		return "", "", err
	}
	return certPath, keyPath, nil
}

// IssueClientCert signs an Android-compatible client certificate (.p12 + .crt + .key) using an existing Root CA.
// Uses RSA-2048 for maximum compatibility with Android KeyStore & Caddy mTLS.
func IssueClientCert(caCertPath, caKeyPath, outDir, clientName, p12Password string, validYears int) (p12Path string, err error) {
	if err := os.MkdirAll(outDir, 0o700); err != nil {
		return "", err
	}
	if clientName == "" {
		clientName = "family-member"
	}
	if validYears <= 0 {
		validYears = 5
	}

	caCert, caKey, err := loadCA(caCertPath, caKeyPath)
	if err != nil {
		return "", err
	}

	clientPriv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return "", err
	}
	serial, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	now := time.Now().UTC()

	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   clientName,
			Organization: []string{"FamilyAgent Client"},
		},
		NotBefore:   now.Add(-1 * time.Hour),
		NotAfter:    now.AddDate(validYears, 0, 0),
		KeyUsage:    x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}

	der, err := x509.CreateCertificate(rand.Reader, tmpl, caCert, &clientPriv.PublicKey, caKey)
	if err != nil {
		return "", err
	}
	leafCert, err := x509.ParseCertificate(der)
	if err != nil {
		return "", err
	}

	// Write PEM files (handy for curl/desktop testing)
	crtPath := filepath.Join(outDir, clientName+".crt")
	keyPath := filepath.Join(outDir, clientName+".key")
	if err := os.WriteFile(crtPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644); err != nil {
		return "", err
	}
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(clientPriv)}), 0o600); err != nil {
		return "", err
	}

	// Write Android-friendly PKCS#12 (.p12)
	pfxData, err := pkcs12.Modern.Encode(clientPriv, leafCert, []*x509.Certificate{caCert}, p12Password)
	if err != nil {
		return "", fmt.Errorf("encode pkcs12: %w", err)
	}
	p12Path = filepath.Join(outDir, clientName+".p12")
	if err := os.WriteFile(p12Path, pfxData, 0o600); err != nil {
		return "", err
	}
	return p12Path, nil
}

func loadCA(certPath, keyPath string) (*x509.Certificate, any, error) {
	cBytes, err := os.ReadFile(certPath)
	if err != nil {
		return nil, nil, err
	}
	block, _ := pem.Decode(cBytes)
	if block == nil {
		return nil, nil, fmt.Errorf("invalid CA cert PEM")
	}
	caCert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, nil, err
	}

	kBytes, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, nil, err
	}
	kBlock, _ := pem.Decode(kBytes)
	if kBlock == nil {
		return nil, nil, fmt.Errorf("invalid CA key PEM")
	}
	if k, err := x509.ParseECPrivateKey(kBlock.Bytes); err == nil {
		return caCert, k, nil
	}
	if k, err := x509.ParsePKCS8PrivateKey(kBlock.Bytes); err == nil {
		return caCert, k, nil
	}
	if k, err := x509.ParsePKCS1PrivateKey(kBlock.Bytes); err == nil {
		return caCert, k, nil
	}
	return nil, nil, fmt.Errorf("unsupported CA private key format")
}
