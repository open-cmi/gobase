package ed25519

import "testing"

func TestV2SignAndVerify(t *testing.T) {
	privPEM, pubPEM, err := GenerateKeyPairPEM()
	if err != nil {
		t.Fatalf("GenerateKeyPairPEM failed: %v", err)
	}

	payload := []byte{0x21, 0x05, 0x00, 0x03, 0x08, 0x90}
	sig, err := Sign(payload, privPEM)
	if err != nil {
		t.Fatalf("Sign failed: %v", err)
	}
	if err := Verify(payload, sig, pubPEM); err != nil {
		t.Fatalf("Verify failed: %v", err)
	}
	if err := Verify([]byte("tampered"), sig, pubPEM); err == nil {
		t.Fatalf("expected tampered payload to fail")
	}

	signer, err := NewSigner(privPEM)
	if err != nil {
		t.Fatalf("NewSigner failed: %v", err)
	}
	verifier, err := NewVerifier(pubPEM)
	if err != nil {
		t.Fatalf("NewVerifier failed: %v", err)
	}
	sig2, err := signer.Sign(payload)
	if err != nil {
		t.Fatalf("Signer.Sign failed: %v", err)
	}
	if err := verifier.Verify(payload, sig2); err != nil {
		t.Fatalf("Verifier.Verify failed: %v", err)
	}
}
