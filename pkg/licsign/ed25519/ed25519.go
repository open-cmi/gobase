package ed25519

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
)

// GenerateKeyPairPEM generates an Ed25519 keypair encoded as PKCS#8 PRIVATE KEY and PKIX PUBLIC KEY PEMs.
func GenerateKeyPairPEM() (privPEM []byte, pubPEM []byte, err error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	privDER, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return nil, nil, err
	}
	pubDER, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return nil, nil, err
	}
	privPEM = pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privDER})
	pubPEM = pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER})
	return privPEM, pubPEM, nil
}

// ParsePrivateKeyPEM parses an Ed25519 private key from PKCS#8 PEM bytes or raw 64-byte key.
func ParsePrivateKeyPEM(keyBytes []byte) (ed25519.PrivateKey, error) {
	if len(keyBytes) == ed25519.PrivateKeySize {
		out := make(ed25519.PrivateKey, ed25519.PrivateKeySize)
		copy(out, keyBytes)
		return out, nil
	}
	block, _ := pem.Decode(keyBytes)
	if block == nil {
		return nil, errors.New("v2: invalid private key PEM")
	}
	if block.Type != "PRIVATE KEY" {
		return nil, fmt.Errorf("v2: unexpected private key PEM type: %s", block.Type)
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	priv, ok := parsed.(ed25519.PrivateKey)
	if !ok {
		return nil, errors.New("v2: private key is not Ed25519")
	}
	return priv, nil
}

// ParsePublicKeyPEM parses an Ed25519 public key from PKIX PEM bytes or raw 32-byte key.
func ParsePublicKeyPEM(keyBytes []byte) (ed25519.PublicKey, error) {
	if len(keyBytes) == ed25519.PublicKeySize {
		out := make(ed25519.PublicKey, ed25519.PublicKeySize)
		copy(out, keyBytes)
		return out, nil
	}
	block, _ := pem.Decode(keyBytes)
	if block == nil {
		return nil, errors.New("v2: invalid public key PEM")
	}
	if block.Type != "PUBLIC KEY" {
		return nil, fmt.Errorf("v2: unexpected public key PEM type: %s", block.Type)
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	pub, ok := parsed.(ed25519.PublicKey)
	if !ok {
		return nil, errors.New("v2: public key is not Ed25519")
	}
	return pub, nil
}

// Sign signs payload as-is using Ed25519 and returns the 64-byte signature.
func Sign(payload []byte, privateKey []byte) ([]byte, error) {
	priv, err := ParsePrivateKeyPEM(privateKey)
	if err != nil {
		return nil, err
	}
	return ed25519.Sign(priv, payload), nil
}

// Verify verifies a 64-byte Ed25519 signature over payload as-is.
func Verify(payload []byte, signature []byte, publicKey []byte) error {
	pub, err := ParsePublicKeyPEM(publicKey)
	if err != nil {
		return err
	}
	if len(signature) != ed25519.SignatureSize {
		return errors.New("v2: invalid signature length")
	}
	if !ed25519.Verify(pub, payload, signature) {
		return errors.New("v2: signature verification failed")
	}
	return nil
}

// Signer signs payloads using Ed25519 (v2).
type Signer struct {
	priv ed25519.PrivateKey
}

// NewSigner creates a v2 Ed25519 Signer from a PEM-encoded or raw 64-byte private key.
func NewSigner(privateKey []byte) (*Signer, error) {
	priv, err := ParsePrivateKeyPEM(privateKey)
	if err != nil {
		return nil, err
	}
	return &Signer{priv: priv}, nil
}

// Sign signs payload as-is and returns the 64-byte signature.
func (s *Signer) Sign(payload []byte) ([]byte, error) {
	if s == nil || len(s.priv) != ed25519.PrivateKeySize {
		return nil, errors.New("v2: nil signer")
	}
	return ed25519.Sign(s.priv, payload), nil
}

// Verifier verifies v2 Ed25519 signatures.
type Verifier struct {
	pub ed25519.PublicKey
}

// NewVerifier creates a v2 Ed25519 Verifier from a PEM-encoded or raw 32-byte public key.
func NewVerifier(publicKey []byte) (*Verifier, error) {
	pub, err := ParsePublicKeyPEM(publicKey)
	if err != nil {
		return nil, err
	}
	return &Verifier{pub: pub}, nil
}

// Verify verifies signature over payload as-is.
func (v *Verifier) Verify(payload, signature []byte) error {
	if v == nil || len(v.pub) != ed25519.PublicKeySize {
		return errors.New("v2: nil verifier")
	}
	if len(signature) != ed25519.SignatureSize {
		return errors.New("v2: invalid signature length")
	}
	if !ed25519.Verify(v.pub, payload, signature) {
		return errors.New("v2: signature verification failed")
	}
	return nil
}
