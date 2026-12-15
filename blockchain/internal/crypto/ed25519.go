package crypto

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"errors"
)

// PrivateKey is an Ed25519 signing key.
type PrivateKey struct {
	key ed25519.PrivateKey
}

// PublicKey is an Ed25519 verification key.
type PublicKey struct {
	key ed25519.PublicKey
}

// GenerateKey creates a new Ed25519 key pair.
func GenerateKey() (*PrivateKey, *PublicKey, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	return &PrivateKey{key: priv}, &PublicKey{key: pub}, nil
}

// PrivateKeyFromHex decodes a hex-encoded Ed25519 private key.
func PrivateKeyFromHex(s string) (*PrivateKey, error) {
	b, err := hex.DecodeString(s)
	if err != nil {
		return nil, err
	}
	if len(b) != ed25519.PrivateKeySize {
		return nil, errors.New("invalid ed25519 private key length")
	}
	return &PrivateKey{key: ed25519.PrivateKey(b)}, nil
}

// PublicKeyFromHex decodes a hex-encoded Ed25519 public key.
func PublicKeyFromHex(s string) (*PublicKey, error) {
	b, err := hex.DecodeString(s)
	if err != nil {
		return nil, err
	}
	if len(b) != ed25519.PublicKeySize {
		return nil, errors.New("invalid ed25519 public key length")
	}
	return &PublicKey{key: ed25519.PublicKey(b)}, nil
}

// Sign signs a message digest with the private key.
func (pk *PrivateKey) Sign(msg []byte) ([]byte, error) {
	return ed25519.Sign(pk.key, msg), nil
}

// Verify checks a signature against a message digest using the public key.
func (pk *PublicKey) Verify(msg, sig []byte) bool {
	return ed25519.Verify(pk.key, msg, sig)
}

// Hex returns the hex encoding of the public key.
func (pk *PublicKey) Hex() string {
	return hex.EncodeToString(pk.key)
}

// Bytes returns the raw ed25519 public key bytes.
func (pk *PublicKey) Bytes() []byte {
	return pk.key
}

// Bytes returns the raw ed25519 private key bytes.
func (pk *PrivateKey) Bytes() []byte {
	return pk.key
}

// PublicKeyFromRaw wraps a raw ed25519 public key.
func PublicKeyFromRaw(b []byte) (*PublicKey, error) {
	if len(b) != ed25519.PublicKeySize {
		return nil, errors.New("invalid ed25519 public key length")
	}
	return &PublicKey{key: ed25519.PublicKey(b)}, nil
}

// PrivateKeyFromRaw wraps a raw ed25519 private key.
func PrivateKeyFromRaw(b []byte) (*PrivateKey, error) {
	if len(b) != ed25519.PrivateKeySize {
		return nil, errors.New("invalid ed25519 private key length")
	}
	return &PrivateKey{key: ed25519.PrivateKey(b)}, nil
}
