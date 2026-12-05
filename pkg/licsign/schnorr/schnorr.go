package schnorr

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
)

const (
	// PrivateKeySize is the byte length of a raw secp160r1 private scalar (21 bytes).
	PrivateKeySize = 21
	// PublicKeySize is the byte length of a compressed secp160r1 public key (21 bytes).
	PublicKeySize = 21
	// ChallengeSize is the byte length of the Schnorr challenge e (80-bit security).
	ChallengeSize = 10
	// ScalarSize is the byte length of the Schnorr response scalar s mod n (21 bytes).
	ScalarSize = 21
	// SignatureSize is the total byte length of a v3 signature (31 bytes).
	SignatureSize = ChallengeSize + ScalarSize
)

var (
	curveP  = mustHex("ffffffffffffffffffffffffffffffff7fffffff")
	curveA  = mustHex("ffffffffffffffffffffffffffffffff7ffffffc")
	curveB  = mustHex("1c97befc54bd7a8b65acf89f81d4d4adc565fa45")
	curveGx = mustHex("4a96b5688ef573284664698968c38bb913cbfc82")
	curveGy = mustHex("23a628553168947d59dcc912042351377ac5fb32")
	curveN  = mustHex("0100000000000000000001f4c8f927aed3ca752257")
	// (p + 1) / 4 for square root mod p (since p ≡ 3 mod 4).
	sqrtExp = new(big.Int).Rsh(new(big.Int).Add(curveP, big.NewInt(1)), 2)
)

func mustHex(s string) *big.Int {
	v, ok := new(big.Int).SetString(s, 16)
	if !ok {
		panic("v3: invalid hex constant: " + s)
	}
	return v
}

type point struct {
	x *big.Int
	y *big.Int
}

func isOnCurve(x, y *big.Int) bool {
	if x == nil || y == nil || x.Sign() < 0 || y.Sign() < 0 || x.Cmp(curveP) >= 0 || y.Cmp(curveP) >= 0 {
		return false
	}
	// y^2 mod p
	y2 := new(big.Int).Mul(y, y)
	y2.Mod(y2, curveP)

	// x^3 + a*x + b mod p
	x3 := new(big.Int).Mul(x, x)
	x3.Mod(x3, curveP)
	x3.Mul(x3, x)
	x3.Mod(x3, curveP)

	ax := new(big.Int).Mul(curveA, x)
	ax.Mod(ax, curveP)

	rhs := new(big.Int).Add(x3, ax)
	rhs.Add(rhs, curveB)
	rhs.Mod(rhs, curveP)

	return y2.Cmp(rhs) == 0
}

func pointDouble(p *point) *point {
	if p == nil || p.y.Sign() == 0 {
		return nil
	}
	// lambda = (3*x^2 + a) / (2*y) mod p
	x2 := new(big.Int).Mul(p.x, p.x)
	x2.Mod(x2, curveP)
	num := new(big.Int).Mul(big.NewInt(3), x2)
	num.Add(num, curveA)
	num.Mod(num, curveP)

	den := new(big.Int).Mul(big.NewInt(2), p.y)
	den.Mod(den, curveP)
	inv := new(big.Int).ModInverse(den, curveP)
	if inv == nil {
		return nil
	}
	lambda := new(big.Int).Mul(num, inv)
	lambda.Mod(lambda, curveP)

	// x3 = lambda^2 - 2*x mod p
	x3 := new(big.Int).Mul(lambda, lambda)
	x3.Sub(x3, new(big.Int).Mul(big.NewInt(2), p.x))
	x3.Mod(x3, curveP)

	// y3 = lambda*(x - x3) - y mod p
	y3 := new(big.Int).Sub(p.x, x3)
	y3.Mul(lambda, y3)
	y3.Sub(y3, p.y)
	y3.Mod(y3, curveP)

	return &point{x: x3, y: y3}
}

func pointAdd(p, q *point) *point {
	if p == nil {
		return q
	}
	if q == nil {
		return p
	}
	if p.x.Cmp(q.x) == 0 {
		if p.y.Cmp(q.y) == 0 {
			return pointDouble(p)
		}
		return nil
	}

	// lambda = (q.y - p.y) / (q.x - p.x) mod p
	num := new(big.Int).Sub(q.y, p.y)
	num.Mod(num, curveP)
	den := new(big.Int).Sub(q.x, p.x)
	den.Mod(den, curveP)
	inv := new(big.Int).ModInverse(den, curveP)
	if inv == nil {
		return nil
	}
	lambda := new(big.Int).Mul(num, inv)
	lambda.Mod(lambda, curveP)

	// x3 = lambda^2 - p.x - q.x mod p
	x3 := new(big.Int).Mul(lambda, lambda)
	x3.Sub(x3, p.x)
	x3.Sub(x3, q.x)
	x3.Mod(x3, curveP)

	// y3 = lambda*(p.x - x3) - p.y mod p
	y3 := new(big.Int).Sub(p.x, x3)
	y3.Mul(lambda, y3)
	y3.Sub(y3, p.y)
	y3.Mod(y3, curveP)

	return &point{x: x3, y: y3}
}

func scalarMult(p *point, k *big.Int) *point {
	if p == nil || k == nil || k.Sign() == 0 {
		return nil
	}
	var res *point
	cur := &point{x: new(big.Int).Set(p.x), y: new(big.Int).Set(p.y)}
	for i := 0; i < k.BitLen(); i++ {
		if k.Bit(i) == 1 {
			res = pointAdd(res, cur)
		}
		cur = pointDouble(cur)
	}
	return res
}

func scalarBaseMult(k *big.Int) *point {
	return scalarMult(&point{x: curveGx, y: curveGy}, k)
}

func compressPoint(p *point) []byte {
	out := make([]byte, PublicKeySize)
	if p.y.Bit(0) == 1 {
		out[0] = 0x03
	} else {
		out[0] = 0x02
	}
	p.x.FillBytes(out[1:])
	return out
}

func decompressPoint(data []byte) (*point, error) {
	if len(data) != PublicKeySize {
		return nil, errors.New("v3: invalid compressed public key length")
	}
	if data[0] != 0x02 && data[0] != 0x03 {
		return nil, errors.New("v3: invalid compressed public key prefix")
	}
	x := new(big.Int).SetBytes(data[1:])
	if x.Cmp(curveP) >= 0 {
		return nil, errors.New("v3: public key x out of range")
	}

	// rhs = x^3 + a*x + b mod p
	x3 := new(big.Int).Mul(x, x)
	x3.Mod(x3, curveP)
	x3.Mul(x3, x)
	x3.Mod(x3, curveP)
	ax := new(big.Int).Mul(curveA, x)
	ax.Mod(ax, curveP)
	rhs := new(big.Int).Add(x3, ax)
	rhs.Add(rhs, curveB)
	rhs.Mod(rhs, curveP)

	y := new(big.Int).Exp(rhs, sqrtExp, curveP)
	if y.Bit(0) != uint(data[0]&1) {
		y.Sub(curveP, y)
	}
	if !isOnCurve(x, y) {
		return nil, errors.New("v3: public key is not on secp160r1 curve")
	}
	return &point{x: x, y: y}, nil
}

// GenerateKeyPair generates a raw secp160r1 keypair (21-byte private scalar, 21-byte compressed public key).
func GenerateKeyPair() (priv []byte, pub []byte, err error) {
	nMinus1 := new(big.Int).Sub(curveN, big.NewInt(1))
	d, err := rand.Int(rand.Reader, nMinus1)
	if err != nil {
		return nil, nil, err
	}
	d.Add(d, big.NewInt(1))

	pubPt := scalarBaseMult(d)
	priv = make([]byte, PrivateKeySize)
	d.FillBytes(priv)
	pub = compressPoint(pubPt)
	return priv, pub, nil
}

// GenerateKeyPairPEM generates a secp160r1 keypair encoded as PEM blocks.
func GenerateKeyPairPEM() (privPEM []byte, pubPEM []byte, err error) {
	priv, pub, err := GenerateKeyPair()
	if err != nil {
		return nil, nil, err
	}
	privPEM = pem.EncodeToMemory(&pem.Block{Type: "LICSIGN V3 PRIVATE KEY", Bytes: priv})
	pubPEM = pem.EncodeToMemory(&pem.Block{Type: "LICSIGN V3 PUBLIC KEY", Bytes: pub})
	return privPEM, pubPEM, nil
}

// ParsePrivateKey parses a secp160r1 private key from raw 21-byte or PEM-encoded bytes.
func ParsePrivateKey(keyBytes []byte) (*big.Int, error) {
	raw := keyBytes
	if len(raw) != PrivateKeySize {
		block, _ := pem.Decode(keyBytes)
		if block == nil {
			return nil, errors.New("v3: invalid private key")
		}
		if block.Type != "LICSIGN V3 PRIVATE KEY" {
			return nil, fmt.Errorf("v3: unexpected private key PEM type: %s", block.Type)
		}
		raw = block.Bytes
	}
	if len(raw) != PrivateKeySize {
		return nil, errors.New("v3: invalid private key length")
	}
	d := new(big.Int).SetBytes(raw)
	if d.Sign() <= 0 || d.Cmp(curveN) >= 0 {
		return nil, errors.New("v3: private key scalar out of range")
	}
	return d, nil
}

// ParsePublicKey parses a secp160r1 public key from raw 21-byte compressed or PEM-encoded bytes.
func ParsePublicKey(keyBytes []byte) (*point, []byte, error) {
	raw := keyBytes
	if len(raw) != PublicKeySize {
		block, _ := pem.Decode(keyBytes)
		if block == nil {
			return nil, nil, errors.New("v3: invalid public key")
		}
		if block.Type != "LICSIGN V3 PUBLIC KEY" {
			return nil, nil, fmt.Errorf("v3: unexpected public key PEM type: %s", block.Type)
		}
		raw = block.Bytes
	}
	pt, err := decompressPoint(raw)
	if err != nil {
		return nil, nil, err
	}
	comp := make([]byte, PublicKeySize)
	copy(comp, raw)
	return pt, comp, nil
}

func signWithScalar(d *big.Int, pubComp []byte, payload []byte) ([]byte, error) {
	var privBuf [PrivateKeySize]byte
	d.FillBytes(privBuf[:])

	// Deterministic nonce: k = (SHA256(priv || payload) mod (n-1)) + 1
	nh := sha256.New()
	nh.Write(privBuf[:])
	nh.Write(payload)
	k := new(big.Int).SetBytes(nh.Sum(nil))
	nMinus1 := new(big.Int).Sub(curveN, big.NewInt(1))
	k.Mod(k, nMinus1)
	k.Add(k, big.NewInt(1))

	R := scalarBaseMult(k)
	if R == nil {
		return nil, errors.New("v3: nonce produced point at infinity")
	}
	rComp := compressPoint(R)

	// Challenge e = SHA256(R || P || payload)[0:10]
	ch := sha256.New()
	ch.Write(rComp)
	ch.Write(pubComp)
	ch.Write(payload)
	eBytes := ch.Sum(nil)[:ChallengeSize]

	eInt := new(big.Int).SetBytes(eBytes)
	// s = (k - e*d) mod n
	ed := new(big.Int).Mul(eInt, d)
	s := new(big.Int).Sub(k, ed)
	s.Mod(s, curveN)
	if s.Sign() == 0 {
		return nil, errors.New("v3: degenerate signature scalar")
	}

	sig := make([]byte, SignatureSize)
	copy(sig[:ChallengeSize], eBytes)
	s.FillBytes(sig[ChallengeSize:])
	return sig, nil
}

func verifyWithPoint(pubPt *point, pubComp []byte, payload, sig []byte) error {
	if len(sig) != SignatureSize {
		return errors.New("v3: invalid signature length")
	}
	eBytes := sig[:ChallengeSize]
	sBytes := sig[ChallengeSize:]

	eInt := new(big.Int).SetBytes(eBytes)
	sInt := new(big.Int).SetBytes(sBytes)
	if eInt.Sign() == 0 || sInt.Sign() <= 0 || sInt.Cmp(curveN) >= 0 {
		return errors.New("v3: invalid signature scalar")
	}

	// R' = s*G + e*P
	sG := scalarBaseMult(sInt)
	eP := scalarMult(pubPt, eInt)
	rPrime := pointAdd(sG, eP)
	if rPrime == nil {
		return errors.New("v3: signature verification failed")
	}
	rComp := compressPoint(rPrime)

	ch := sha256.New()
	ch.Write(rComp)
	ch.Write(pubComp)
	ch.Write(payload)
	expectedE := ch.Sum(nil)[:ChallengeSize]

	if subtle.ConstantTimeCompare(eBytes, expectedE) != 1 {
		return errors.New("v3: signature verification failed")
	}
	return nil
}

// Sign signs payload as-is using secp160r1 Schnorr and returns the 31-byte signature.
func Sign(payload []byte, privateKey []byte) ([]byte, error) {
	d, err := ParsePrivateKey(privateKey)
	if err != nil {
		return nil, err
	}
	pubComp := compressPoint(scalarBaseMult(d))
	return signWithScalar(d, pubComp, payload)
}

// Verify verifies a 31-byte secp160r1 Schnorr signature over payload as-is.
func Verify(payload []byte, signature []byte, publicKey []byte) error {
	pubPt, pubComp, err := ParsePublicKey(publicKey)
	if err != nil {
		return err
	}
	return verifyWithPoint(pubPt, pubComp, payload, signature)
}

// Signer signs payloads using secp160r1 Schnorr (v3).
type Signer struct {
	d       *big.Int
	pubComp []byte
}

// NewSigner creates a v3 Schnorr Signer from a raw 21-byte or PEM-encoded private key.
func NewSigner(privateKey []byte) (*Signer, error) {
	d, err := ParsePrivateKey(privateKey)
	if err != nil {
		return nil, err
	}
	pubComp := compressPoint(scalarBaseMult(d))
	return &Signer{d: d, pubComp: pubComp}, nil
}

// Sign signs payload as-is and returns the 31-byte signature.
func (s *Signer) Sign(payload []byte) ([]byte, error) {
	if s == nil || s.d == nil {
		return nil, errors.New("v3: nil signer")
	}
	return signWithScalar(s.d, s.pubComp, payload)
}

// Verifier verifies v3 secp160r1 Schnorr signatures.
type Verifier struct {
	pubPt   *point
	pubComp []byte
}

// NewVerifier creates a v3 Schnorr Verifier from a raw 21-byte compressed or PEM-encoded public key.
func NewVerifier(publicKey []byte) (*Verifier, error) {
	pubPt, pubComp, err := ParsePublicKey(publicKey)
	if err != nil {
		return nil, err
	}
	return &Verifier{pubPt: pubPt, pubComp: pubComp}, nil
}

// Verify verifies signature over payload as-is.
func (v *Verifier) Verify(payload, signature []byte) error {
	if v == nil || v.pubPt == nil {
		return errors.New("v3: nil verifier")
	}
	return verifyWithPoint(v.pubPt, v.pubComp, payload, signature)
}
