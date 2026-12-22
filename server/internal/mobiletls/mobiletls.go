// Package mobiletls fournit le certificat du port HTTPS local de l'app iOS
// (D46). Le certificat est auto-signé et refait à chaque démarrage : l'app ne
// vérifie que l'empreinte de la clé publique, qui dépend de la clé seule.
package mobiletls

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"errors"
	"math/big"
	"time"
)

var b64 = base64.RawURLEncoding

// Identity est la clé du port HTTPS local.
type Identity struct {
	key *ecdsa.PrivateKey
	pin string
}

// GenerateKey renvoie une clé privée P-256 neuve (32 octets en base64 URL).
func GenerateKey() (string, error) {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", err
	}
	raw, err := k.Bytes()
	if err != nil {
		return "", err
	}
	return b64.EncodeToString(raw), nil
}

// Parse lit une clé produite par GenerateKey. Les erreurs ne citent jamais la valeur.
func Parse(private string) (*Identity, error) {
	raw, err := b64.DecodeString(private)
	if err != nil || len(raw) != 32 {
		return nil, errors.New("clé illisible (32 octets en base64 URL attendus)")
	}
	k, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), raw)
	if err != nil {
		return nil, errors.New("clé invalide")
	}
	spki, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err != nil {
		return nil, errors.New("clé invalide")
	}
	return &Identity{key: k, pin: Pin(spki)}, nil
}

// Pin est l'empreinte d'une clé publique au format DER SubjectPublicKeyInfo :
// SHA-256 en base64, comme « curl --pinnedpubkey sha256//… ».
func Pin(spki []byte) string {
	sum := sha256.Sum256(spki)
	return base64.StdEncoding.EncodeToString(sum[:])
}

// Pin est l'empreinte publique à inscrire dans l'app.
func (i *Identity) Pin() string { return i.pin }

// Config fabrique le certificat auto-signé et la configuration TLS 1.3.
func (i *Identity) Config(now time.Time) (*tls.Config, error) {
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		return nil, err
	}
	tpl := &x509.Certificate{
		SerialNumber: serial, Subject: pkix.Name{CommonName: "projview"}, DNSNames: []string{"projview"},
		NotBefore: now.Add(-24 * time.Hour), NotAfter: now.AddDate(10, 0, 0),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &i.key.PublicKey, i.key)
	if err != nil {
		return nil, err
	}
	return &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: i.key}},
	}, nil
}
