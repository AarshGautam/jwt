package crypto

import (
	"crypto/sha256"
)

// HashBytes returns the SHA-256 digest of data.
func HashBytes(data []byte) []byte {
	sum := sha256.Sum256(data)
	return sum[:]
}

// HashString returns the lowercase hex SHA-256 digest of data.
func HashString(data []byte) string {
	sum := sha256.Sum256(data)
	return hexEncode(sum[:])
}

func hexEncode(b []byte) string {
	const enc = "0123456789abcdef"
	out := make([]byte, len(b)*2)
	for i, v := range b {
		out[i*2] = enc[v>>4]
		out[i*2+1] = enc[v&0x0f]
	}
	return string(out)
}
