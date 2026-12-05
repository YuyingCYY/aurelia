package crypto

import (
	"bytes"
	"testing"
)

func TestAESGCM_EncryptDecryptRoundTrip(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	c, err := NewAESGCM(key)
	if err != nil {
		t.Fatalf("NewAESGCM failed: %v", err)
	}

	plaintext := []byte("AIzaSyDummyGeminiApiKeyForTesting9xQk")
	aad := []byte("user-uuid-1234")

	ct1, nonce1, err := c.Encrypt(plaintext, aad)
	if err != nil {
		t.Fatalf("Encrypt 1 failed: %v", err)
	}
	ct2, nonce2, err := c.Encrypt(plaintext, aad)
	if err != nil {
		t.Fatalf("Encrypt 2 failed: %v", err)
	}

	if bytes.Equal(nonce1, nonce2) {
		t.Fatal("expected distinct nonces for identical plaintexts")
	}
	if bytes.Equal(ct1, ct2) {
		t.Fatal("expected distinct ciphertexts for identical plaintexts")
	}

	got, err := c.Decrypt(ct1, nonce1, aad)
	if err != nil {
		t.Fatalf("Decrypt failed: %v", err)
	}
	if !bytes.Equal(got, plaintext) {
		t.Fatalf("plaintext mismatch: got %q, want %q", got, plaintext)
	}
}

func TestAESGCM_EdgeCases(t *testing.T) {
	if _, err := NewAESGCM([]byte("too-short")); err == nil {
		t.Fatal("expected error for invalid key length")
	}

	key := []byte("0123456789abcdef0123456789abcdef")
	c, _ := NewAESGCM(key)
	ct, nonce, err := c.Encrypt([]byte("secret-value"), []byte("user-a"))
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}

	// Tampered ciphertext (1-byte flip must fail GCM auth tag verification)
	tampered := append([]byte(nil), ct...)
	tampered[0] ^= 0xFF
	if _, err := c.Decrypt(tampered, nonce, []byte("user-a")); err == nil {
		t.Fatal("expected error when decrypting tampered ciphertext")
	}

	// Wrong AAD (cross-tenant misuse)
	if _, err := c.Decrypt(ct, nonce, []byte("user-b")); err == nil {
		t.Fatal("expected error when decrypting with mismatched AAD")
	}

	// Invalid nonce length
	if _, err := c.Decrypt(ct, []byte("short"), []byte("user-a")); err == nil {
		t.Fatal("expected error for invalid nonce length")
	}
}

func TestMaskSecret(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", ""},
		{"short", "12345678", "********"},
		{"gemini key", "AIzaSyAbCdEfGhIjKlMnOpQrStUv9xQk", "AIzaSy**********9xQk"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := MaskSecret(tc.in); got != tc.want {
				t.Fatalf("MaskSecret(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
