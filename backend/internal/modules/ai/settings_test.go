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
		body       string
		wantErr    error
	}{
		{"valid key returns nil", http.StatusOK, `{"candidates":[]}`, nil},
		{"400 invalid key", http.StatusBadRequest, `{"error":{"code":400,"message":"API key not valid","status":"INVALID_ARGUMENT"}}`, ErrGeminiAuthFailed},
		{"401 unauthorized", http.StatusUnauthorized, `{}`, ErrGeminiAuthFailed},
		{"403 forbidden", http.StatusForbidden, `{}`, ErrGeminiAuthFailed},
		{"404 retired model", http.StatusNotFound, `{"error":{"code":404,"message":"model not found","status":"NOT_FOUND"}}`, ErrGeminiModelNotFound},
		{"429 quota exceeded", http.StatusTooManyRequests, `{}`, ErrGeminiRateLimited},
		{"503 overloaded", http.StatusServiceUnavailable, `{}`, ErrGeminiOverloaded},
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
							Body:       io.NopCloser(strings.NewReader(tc.body)),
							Header:     make(http.Header),
						}, nil
					}),
				},
				BaseURL: "https://generativelanguage.googleapis.com",
			}

			err := tester.TestKey(context.Background(), secretKey, ModelGemini35FlashLite)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("TestKey() err = %v, want %v", err, tc.wantErr)
			}
			if gotHeader != secretKey {
				t.Fatalf("expected x-goog-api-key header to be sent")
			}
			if gotPath != "/v1beta/models/gemini-3.5-flash-lite:generateContent" {
				t.Fatalf("unexpected path: %s", gotPath)
			}
			if err != nil && strings.Contains(err.Error(), secretKey) {
				t.Fatalf("error message leaked raw API key: %s", err.Error())
			}
		})
	}
}

func TestIsValidModelID(t *testing.T) {
	valid := []string{"gemini-3.5-flash-lite", "gemini-3.8-flash", "gemini-4.0-pro", "gemini-4.5-flash-preview", "gemini-2.5-pro"}
	for _, m := range valid {
		if !IsValidModelID(m) {
			t.Fatalf("expected %q to be valid", m)
		}
	}
	invalid := []string{"", "gpt-4o", "claude-3-5-sonnet", "gemini-../etc/passwd", "gemini 3.5", "GEMINI-3.5"}
	for _, m := range invalid {
		if IsValidModelID(m) {
			t.Fatalf("expected %q to be invalid", m)
		}
	}
}

func TestGeminiHTTPModelLister_FiltersAndSortsModels(t *testing.T) {
	lister := &GeminiHTTPModelLister{
		BaseURL: "https://generativelanguage.googleapis.com",
		Client: &http.Client{
			Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
				body := `{
					"models": [
						{"name":"models/gemini-2.5-flash","displayName":"Gemini 2.5 Flash","supportedGenerationMethods":["generateContent"]},
						{"name":"models/gemini-4.0-flash","displayName":"Gemini 4.0 Flash","supportedGenerationMethods":["generateContent","countTokens"]},
						{"name":"models/gemini-3.5-flash-lite","displayName":"Gemini 3.5 Flash-Lite","supportedGenerationMethods":["generateContent"]},
						{"name":"models/text-embedding-004","displayName":"Embedding","supportedGenerationMethods":["embedContent"]},
						{"name":"models/gemini-embedding-001","displayName":"Gemini Embedding","supportedGenerationMethods":["generateContent"]},
						{"name":"models/gemini-2.5-tts","displayName":"Gemini TTS","supportedGenerationMethods":["generateContent"]}
					]
				}`
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(strings.NewReader(body)),
					Header:     make(http.Header),
				}, nil
			}),
		},
	}

	models, err := lister.ListModels(context.Background(), "AIzaSyTestKey123456")
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}
	if len(models) != 3 {
		t.Fatalf("expected 3 filtered chat models, got %d: %+v", len(models), models)
	}
	if models[0].ID != "gemini-4.0-flash" || models[1].ID != "gemini-3.5-flash-lite" || models[2].ID != "gemini-2.5-flash" {
		t.Fatalf("expected newest-first sort, got %+v", models)
	}
}
