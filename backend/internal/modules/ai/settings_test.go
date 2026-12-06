package ai

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestGeminiHTTPTester_StatusHandlingAndNoKeyLeak(t *testing.T) {
	const secretKey = "AIzaSySuperSecretTestKey9999"

	cases := []struct {
		name       string
		statusCode int
		wantErr    error
	}{
		{"valid key returns nil", http.StatusOK, nil},
		{"400 invalid key", http.StatusBadRequest, ErrGeminiAuthFailed},
		{"401 unauthorized", http.StatusUnauthorized, ErrGeminiAuthFailed},
		{"403 forbidden", http.StatusForbidden, ErrGeminiAuthFailed},
		{"429 quota exceeded", http.StatusTooManyRequests, ErrGeminiRateLimited},
		{"503 upstream error", http.StatusServiceUnavailable, ErrGeminiUnavailable},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotHeader string
			var gotPath string
			tester := &GeminiHTTPTester{
				Client: &http.Client{
					Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
						gotHeader = r.Header.Get("x-goog-api-key")
						gotPath = r.URL.Path
						return &http.Response{
							StatusCode: tc.statusCode,
							Body:       io.NopCloser(strings.NewReader(`{}`)),
							Header:     make(http.Header),
						}, nil
					}),
				},
				BaseURL: "https://generativelanguage.googleapis.com",
			}

			err := tester.TestKey(context.Background(), secretKey, ModelGemini25Flash)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("TestKey() err = %v, want %v", err, tc.wantErr)
			}
			if gotHeader != secretKey {
				t.Fatalf("expected x-goog-api-key header to be sent")
			}
			if gotPath != "/v1beta/models/gemini-2.5-flash" {
				t.Fatalf("unexpected path: %s", gotPath)
			}
			if err != nil && strings.Contains(err.Error(), secretKey) {
				t.Fatalf("error message leaked raw API key: %s", err.Error())
			}
		})
	}
}
