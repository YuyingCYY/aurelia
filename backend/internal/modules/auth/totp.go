package auth

import (
	"crypto/rand"
	"fmt"
	"strings"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

const (
	totpIssuer        = "Aurelia"
	recoveryCodeCount = 8
	recoveryAlphabet  = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // excludes ambiguous 0/O/1/I
)

// GenerateTOTP creates a new RFC 6238 TOTP secret and otpauth URI.
func GenerateTOTP(email string) (secret, otpauthURL string, err error) {
	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      totpIssuer,
		AccountName: email,
		Period:      30,
		Digits:      otp.DigitsSix,
		Algorithm:   otp.AlgorithmSHA1,
	})
	if err != nil {
		return "", "", fmt.Errorf("generate totp key: %w", err)
	}
	return key.Secret(), key.URL(), nil
}

// ValidateTOTP checks a 6-digit TOTP code with ±1 time step skew.
func ValidateTOTP(code, secret string, now time.Time) bool {
	cleaned := strings.TrimSpace(code)
	if len(cleaned) != 6 {
		return false
	}
	valid, err := totp.ValidateCustom(cleaned, secret, now, totp.ValidateOpts{
		Period:    30,
		Skew:      1,
		Digits:    otp.DigitsSix,
		Algorithm: otp.AlgorithmSHA1,
	})
	return err == nil && valid
}

// GenerateRecoveryCodes produces 8 one-time recovery codes (XXXX-XXXX) and their SHA-256 hashes.
func GenerateRecoveryCodes() (plain []string, hashes []string, err error) {
	plain = make([]string, recoveryCodeCount)
	hashes = make([]string, recoveryCodeCount)

	buf := make([]byte, 8)
	for i := 0; i < recoveryCodeCount; i++ {
		if _, err = rand.Read(buf); err != nil {
			return nil, nil, fmt.Errorf("generate recovery code: %w", err)
		}
		var sb strings.Builder
		for j, b := range buf {
			if j == 4 {
				sb.WriteByte('-')
			}
			sb.WriteByte(recoveryAlphabet[int(b)%len(recoveryAlphabet)])
		}
		code := sb.String()
		plain[i] = code
		hashes[i] = HashToken(normalizeRecoveryCode(code))
	}
	return plain, hashes, nil
}

// ConsumeRecoveryCode checks if code matches any stored hash.
// If matched, it returns (remainingHashes, true) with the consumed hash removed.
func ConsumeRecoveryCode(code string, storedHashes []string) ([]string, bool) {
	targetHash := HashToken(normalizeRecoveryCode(code))
	for i, h := range storedHashes {
		if h == targetHash {
			remaining := make([]string, 0, len(storedHashes)-1)
			remaining = append(remaining, storedHashes[:i]...)
			remaining = append(remaining, storedHashes[i+1:]...)
			return remaining, true
		}
	}
	return storedHashes, false
}

func normalizeRecoveryCode(code string) string {
	return strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(code), "-", ""))
}
