package schnorr

import (
	"bytes"
	"encoding/base32"
	"encoding/gob"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

func TestSecp160r1CurveSanity(t *testing.T) {
	if !isOnCurve(curveGx, curveGy) {
		t.Fatalf("generator G is not on secp160r1")
	}
	if inf := scalarBaseMult(curveN); inf != nil {
		t.Fatalf("expected n*G == infinity, got (%x, %x)", inf.x, inf.y)
	}

	g := &point{x: curveGx, y: curveGy}
	comp := compressPoint(g)
	if len(comp) != PublicKeySize {
		t.Fatalf("unexpected compressed size: %d", len(comp))
	}
	decomp, err := decompressPoint(comp)
	if err != nil {
		t.Fatalf("decompressPoint(G) failed: %v", err)
	}
	if decomp.x.Cmp(curveGx) != 0 || decomp.y.Cmp(curveGy) != 0 {
		t.Fatalf("decompressed G mismatch")
	}
}

func TestV3SignAndVerify(t *testing.T) {
	priv, pub, err := GenerateKeyPair()
	if err != nil {
		t.Fatalf("GenerateKeyPair failed: %v", err)
	}

	payload := []byte{0x21, 0x05, 0x00, 0x03, 0x08, 0x90}
	sig, err := Sign(payload, priv)
	if err != nil {
		t.Fatalf("Sign failed: %v", err)
	}
	output := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(sig)
	t.Logf("licsign: %s\n", fmt.Sprintf("%s.%s", payload, output))

	if len(sig) != SignatureSize {
		t.Fatalf("expected %d-byte signature, got %d", SignatureSize, len(sig))
	}
	if err := Verify(payload, sig, pub); err != nil {
		t.Fatalf("Verify failed: %v", err)
	}
	if err := Verify([]byte("tampered"), sig, pub); err == nil {
		t.Fatalf("expected tampered payload to fail")
	}

	badSig := append([]byte(nil), sig...)
	badSig[len(badSig)/2] ^= 0x01
	if err := Verify(payload, badSig, pub); err == nil {
		t.Fatalf("expected tampered signature to fail")
	}
}

func TestV3PEMKeys(t *testing.T) {
	privPEM, pubPEM, err := GenerateKeyPairPEM()
	if err != nil {
		t.Fatalf("GenerateKeyPairPEM failed: %v", err)
	}
	signer, err := NewSigner(privPEM)
	if err != nil {
		t.Fatalf("NewSigner(PEM) failed: %v", err)
	}
	verifier, err := NewVerifier(pubPEM)
	if err != nil {
		t.Fatalf("NewVerifier(PEM) failed: %v", err)
	}

	payload := []byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06}
	sig, err := signer.Sign(payload)
	if err != nil {
		t.Fatalf("Sign failed: %v", err)
	}
	if err := verifier.Verify(payload, sig); err != nil {
		t.Fatalf("Verify failed: %v", err)
	}
}

func TestV3JsonPayload(t *testing.T) {
	privPEM, pubPEM, err := GenerateKeyPairPEM()
	if err != nil {
		t.Fatalf("GenerateKeyPairPEM failed: %v", err)
	}
	signer, err := NewSigner(privPEM)
	if err != nil {
		t.Fatalf("NewSigner(PEM) failed: %v", err)
	}
	verifier, err := NewVerifier(pubPEM)
	if err != nil {
		t.Fatalf("NewVerifier(PEM) failed: %v", err)
	}

	schema := struct {
		Ver int    `json:"ver"`
		Prd string `json:"prd"`
		Mdl string `json:"mdl"`
		Exp int64  `json:"exp"`
	}{
		Ver: 1,
		Prd: "",
		Mdl: "",
		Exp: time.Now().Unix(),
	}

	jpl, err := json.Marshal(schema)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
	prefix := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString([]byte(jpl))

	sig, err := signer.Sign([]byte(jpl))
	if err != nil {
		t.Fatalf("Sign failed: %v", err)
	}
	suffix := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(sig)
	t.Logf("licsign: %s\n", fmt.Sprintf("%s.%s", prefix, suffix))
	t.Logf("prefix len: %d, suffix len: %d\n", len(prefix), len(suffix))
	if err := verifier.Verify(jpl, sig); err != nil {
		t.Fatalf("Verify failed: %v", err)
	}
}

func TestV3GlobPayload(t *testing.T) {
	privPEM, pubPEM, err := GenerateKeyPairPEM()
	if err != nil {
		t.Fatalf("GenerateKeyPairPEM failed: %v", err)
	}
	signer, err := NewSigner(privPEM)
	if err != nil {
		t.Fatalf("NewSigner(PEM) failed: %v", err)
	}
	verifier, err := NewVerifier(pubPEM)
	if err != nil {
		t.Fatalf("NewVerifier(PEM) failed: %v", err)
	}

	schema := struct {
		Ver int    `json:"ver"`
		Prd string `json:"prd"`
		Mdl string `json:"mdl"`
		Exp int64  `json:"exp"`
	}{
		Ver: 1,
		Prd: "",
		Mdl: "",
		Exp: time.Now().Unix(),
	}

	var buf bytes.Buffer
	enc := gob.NewEncoder(&buf)
	//dec := gob.NewDecoder(&buf)
	if err := enc.Encode(schema); err != nil {
		panic(err)
	}
	t.Logf("Gob 字节长度: %d\n", buf.Len())

	payload := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString([]byte(buf.Bytes()))
	sig, err := signer.Sign([]byte(buf.Bytes()))
	if err != nil {
		t.Fatalf("Sign failed: %v", err)
	}
	output := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(sig)
	t.Logf("licsign: %s\n", fmt.Sprintf("%s.%s", payload, output))
	if err := verifier.Verify([]byte(payload), []byte(buf.Bytes())); err != nil {
		t.Fatalf("Verify failed: %v", err)
	}
}

// func TestV3MsgpackPayload(t *testing.T) {
// 	privPEM, pubPEM, err := GenerateKeyPairPEM()
// 	if err != nil {
// 		t.Fatalf("GenerateKeyPairPEM failed: %v", err)
// 	}
// 	signer, err := NewSigner(privPEM)
// 	if err != nil {
// 		t.Fatalf("NewSigner(PEM) failed: %v", err)
// 	}
// 	verifier, err := NewVerifier(pubPEM)
// 	if err != nil {
// 		t.Fatalf("NewVerifier(PEM) failed: %v", err)
// 	}

// 	schema := struct {
// 		Prd string `msgpack:"p"`
// 		Mdl int    `msgpack:"m"`
// 		Exp int64  `msgpack:"exp"`
// 	}{
// 		Prd: "",
// 		Mdl: 0,
// 		Exp: time.Now().Unix(),
// 	}

// 	encodedData, err := msgpack.Marshal(schema)
// 	if err != nil {
// 		log.Fatalf("序列化失败: %v", err)
// 	}

// 	prefix := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString([]byte(encodedData))
// 	sig, err := signer.Sign([]byte(encodedData))
// 	if err != nil {
// 		t.Fatalf("Sign failed: %v", err)
// 	}
// 	suffix := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(sig)
// 	t.Logf("licsign: %s\n", fmt.Sprintf("%s.%s", prefix, suffix))
// 	t.Logf("prefix len: %d, suffix len: %d\n", len(prefix), len(suffix))
// 	if err := verifier.Verify([]byte(encodedData), sig); err != nil {
// 		t.Fatalf("Verify failed: %v", err)
// 	}
// }
