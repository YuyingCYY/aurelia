package config

import (
	"testing"
)

func TestParseAES256Key(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{"valid 32-byte raw", "0123456789abcdef0123456789abcdef", false},
		{"valid 64-char hex", "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff", false},
		{"too short", "short", true},
		{"invalid hex 64 chars", "zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz", true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseAES256Key(tc.input)
			if (err != nil) != tc.wantErr {
				t.Fatalf("parseAES256Key() err = %v, wantErr %v", err, tc.wantErr)
			}
			if !tc.wantErr && len(got) != 32 {
				t.Fatalf("key length = %d, want 32", len(got))
			}
		})
	}
}

func TestLoad_ProductionRejectsWeakJWT(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("JWT_SECRET", "short-secret")
	t.Setenv("MASTER_ENCRYPTION_KEY", "0123456789abcdef0123456789abcdef")

	if _, err := Load(); err == nil {
		t.Fatal("expected Load() to reject weak JWT_SECRET in production")
	}
}
