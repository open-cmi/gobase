package licsign

// Signer signs payload bytes as-is and returns the raw signature bytes.
type Signer interface {
	Sign(payload []byte) ([]byte, error)
}

// Verifier verifies a raw signature over payload bytes as-is.
type Verifier interface {
	Verify(payload, signature []byte) error
}
