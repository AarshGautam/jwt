package consensus

import (
	"crypto/ed25519"
	"encoding/hex"
	"fmt"

	"fairrate/blockchain/internal/crypto"
)

func ed25519Sign(privKeyBytes []byte, msg []byte) ([]byte, error) {
	priv, err := hex.DecodeString(string(privKeyBytes))
	if err != nil {
		// Treat as raw ed25519 private key bytes
		priv = privKeyBytes
	}
	if len(priv) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("invalid private key size: %d", len(priv))
	}
	return ed25519.Sign(ed25519.PrivateKey(priv), msg), nil
}

func verifySignature(msg *Message) bool {
	pubKeyBytes, ok := validatorPubKey(msg.Sender)
	if !ok {
		return false
	}
	pub, err := crypto.PublicKeyFromHex(hex.EncodeToString(pubKeyBytes))
	if err != nil {
		return false
	}
	return pub.Verify(msgBytes(msg), msg.Signature)
}

func msgBytes(msg *Message) []byte {
	return []byte(fmt.Sprintf("%s|%d|%d|%s|%s",
		msg.Type, msg.View, msg.Round, msg.BlockHash, msg.Sender))
}

func validatorPubKey(sender string) ([]byte, bool) {
	v, ok := defaultValidators[sender]
	return v, ok
}

// defaultValidators is wired by the validator node at startup.
var defaultValidators = map[string][]byte{}

// SetValidators registers the validator public-key set for signature verification.
func SetValidators(vals map[string][]byte) {
	defaultValidators = vals
}
