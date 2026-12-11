package shortcode

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
)

const alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

var radix = big.NewInt(int64(len(alphabet)))

func Generate(length int) (string, error) {
	if length <= 0 {
		return "", errors.New("shortcode: length must be positive")
	}

	code := make([]byte, length)
	for i := range code {
		index, err := rand.Int(rand.Reader, radix)
		if err != nil {
			return "", fmt.Errorf("shortcode: read random bytes: %w", err)
		}
		code[i] = alphabet[index.Int64()]
	}
	return string(code), nil
}
