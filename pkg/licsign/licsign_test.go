package licsign_test

import (
	"encoding/base32"
	"encoding/base64"
	"testing"

	"github.com/open-cmi/gobase/pkg/licsign"
	"github.com/open-cmi/gobase/pkg/licsign/ed25519"
	"github.com/open-cmi/gobase/pkg/licsign/rsa"
	"github.com/open-cmi/gobase/pkg/licsign/schnorr"
)

func TestInterfacesAndSignatureSizes(t *testing.T) {
	priv1, pub1, err := rsa.GenerateKeyPairPEM(2048)
	if err != nil {
		t.Fatal(err)
	}
	priv2, pub2, err := ed25519.GenerateKeyPairPEM()
	if err != nil {
		t.Fatal(err)
	}
	priv3, pub3, err := schnorr.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}

	s1, _ := rsa.NewSigner(priv1)
	s2, _ := ed25519.NewSigner(priv2)
	s3, _ := schnorr.NewSigner(priv3)

	ver1, _ := rsa.NewVerifier(pub1)
	ver2, _ := ed25519.NewVerifier(pub2)
	ver3, _ := schnorr.NewVerifier(pub3)

	pairs := []struct {
		name     string
		signer   licsign.Signer
		verifier licsign.Verifier
	}{
		{"V1 (RSA-2048)", s1, ver1},
		{"V2 (Ed25519)", s2, ver2},
		{"V3 (secp160r1 Schnorr)", s3, ver3},
	}

	payload := []byte{0x21, 0x05, 0x00, 0x03, 0x08, 0x90}
	b32NoPad := base32.StdEncoding.WithPadding(base32.NoPadding)

	for _, p := range pairs {
		sig, err := p.signer.Sign(payload)
		if err != nil {
			t.Fatalf("%s Sign failed: %v", p.name, err)
		}
		if err := p.verifier.Verify(payload, sig); err != nil {
			t.Fatalf("%s Verify failed: %v", p.name, err)
		}
		combined := append(append([]byte(nil), payload...), sig...)
		t.Logf("%-24s sigBytes=%3d, b64url(payload+sig)=%3d, base32(payload+sig)=%3d",
			p.name,
			len(sig),
			len(base64.RawURLEncoding.EncodeToString(combined)),
			len(b32NoPad.EncodeToString(combined)),
		)
	}
}
