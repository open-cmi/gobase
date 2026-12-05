package rsa

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
)

const (
	// DefaultKeyBits is the default RSA key size when bits <= 0.
	DefaultKeyBits = 2048
)

// GenerateKeyPairPEM generates an RSA keypair encoded as PKCS#8 PRIVATE KEY and PKIX PUBLIC KEY PEMs.
func GenerateKeyPairPEM(bits int) (privPEM []byte, pubPEM []byte, err error) {
	if bits <= 0 {
		bits = DefaultKeyBits
	}
	priv, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		return nil, nil, err
	}
	privDER, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return nil, nil, err
	}
	pubDER, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		return nil, nil, err
	}
	privPEM = pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privDER})
	pubPEM = pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER})
	return privPEM, pubPEM, nil
}

// ParsePrivateKeyPEM parses an RSA private key from PKCS#1 or PKCS#8 PEM bytes.
func ParsePrivateKeyPEM(pemBytes []byte) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, errors.New("v1: invalid private key PEM")
	}
	switch block.Type {
	case "RSA PRIVATE KEY":
		return x509.ParsePKCS1PrivateKey(block.Bytes)
	case "PRIVATE KEY":
		parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err != nil {
			return nil, err
		}
		priv, ok := parsed.(*rsa.PrivateKey)
		if !ok {
			return nil, errors.New("v1: private key is not RSA")
		}
		return priv, nil
	default:
		return nil, fmt.Errorf("v1: unexpected private key PEM type: %s", block.Type)
	}
}

// ParsePublicKeyPEM parses an RSA public key from PKIX or PKCS#1 PEM bytes.
func ParsePublicKeyPEM(pemBytes []byte) (*rsa.PublicKey, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, errors.New("v1: invalid public key PEM")
	}
	switch block.Type {
	case "PUBLIC KEY":
		parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
		if err != nil {
			return nil, err
		}
		pub, ok := parsed.(*rsa.PublicKey)
		if !ok {
			return nil, errors.New("v1: public key is not RSA")
		}
		return pub, nil
	case "RSA PUBLIC KEY":
		return x509.ParsePKCS1PublicKey(block.Bytes)
	default:
		return nil, fmt.Errorf("v1: unexpected public key PEM type: %s", block.Type)
	}
}

// Sign signs payload as-is using RSA PKCS1v15 + SHA-256 and returns the raw signature bytes.
func Sign(payload []byte, privateKey []byte) ([]byte, error) {
	priv, err := ParsePrivateKeyPEM(privateKey)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(payload)
	return rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, digest[:])
}

// Verify verifies a raw RSA PKCS1v15 + SHA-256 signature over payload as-is.
func Verify(payload []byte, signature []byte, publicKey []byte) error {
	pub, err := ParsePublicKeyPEM(publicKey)
	if err != nil {
		return err
	}
	digest := sha256.Sum256(payload)
	return rsa.VerifyPKCS1v15(pub, crypto.SHA256, digest[:], signature)
}

// Signer signs payloads using RSA (v1).
type Signer struct {
	priv *rsa.PrivateKey
}

// NewSigner creates a v1 RSA Signer from a PEM-encoded private key.
func NewSigner(privateKey []byte) (*Signer, error) {
	priv, err := ParsePrivateKeyPEM(privateKey)
	if err != nil {
		return nil, err
	}
	return &Signer{priv: priv}, nil
}

// Sign signs payload as-is and returns the raw signature bytes.
func (s *Signer) Sign(payload []byte) ([]byte, error) {
	if s == nil || s.priv == nil {
		return nil, errors.New("v1: nil signer")
	}
	digest := sha256.Sum256(payload)
	return rsa.SignPKCS1v15(rand.Reader, s.priv, crypto.SHA256, digest[:])
}

// Verifier verifies v1 RSA signatures.
type Verifier struct {
	pub *rsa.PublicKey
}

// NewVerifier creates a v1 RSA Verifier from a PEM-encoded public key.
func NewVerifier(publicKey []byte) (*Verifier, error) {
	pub, err := ParsePublicKeyPEM(publicKey)
	if err != nil {
		return nil, err
	}
	return &Verifier{pub: pub}, nil
}

// Verify verifies signature over payload as-is.
func (v *Verifier) Verify(payload, signature []byte) error {
	if v == nil || v.pub == nil {
		return errors.New("v1: nil verifier")
	}
	digest := sha256.Sum256(payload)
	if err := rsa.VerifyPKCS1v15(v.pub, crypto.SHA256, digest[:], signature); err != nil {
		return errors.New("v1: signature verification failed")
	}
	return nil
}
