package ai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"testing"
)

func minimalPNGBytes() []byte {
	// Valid 8-byte PNG signature + IHDR header bytes recognized by http.DetectContentType
	return []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52}
}

func minimalJPEGBytes() []byte {
	return []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 0x4A, 0x46, 0x49, 0x46}
}

func minimalWebPBytes() []byte {
	return []byte{'R', 'I', 'F', 'F', 0x24, 0x00, 0x00, 0x00, 'W', 'E', 'B', 'P', 'V', 'P', '8', ' '}
}

func TestValidateReceiptImage(t *testing.T) {
	oversized := make([]byte, MaxReceiptImageBytes+1)
	copy(oversized, minimalPNGBytes())

	exactMax := make([]byte, MaxReceiptImageBytes)
	copy(exactMax, minimalJPEGBytes())

	tests := []struct {
		name     string
		data     []byte
		wantMIME string
		wantErr  error
	}{
		{"empty file", nil, "", ErrReceiptEmpty},
		{"valid PNG", minimalPNGBytes(), "image/png", nil},
		{"valid JPEG", minimalJPEGBytes(), "image/jpeg", nil},
		{"valid WebP", minimalWebPBytes(), "image/webp", nil},
		{"exact 5MB boundary", exactMax, "image/jpeg", nil},
		{"exceeds 5MB", oversized, "", ErrReceiptTooLarge},
		{"plain text disguised as image", []byte("not an image at all"), "", ErrReceiptInvalidMIME},
		{"PDF rejected", []byte("%PDF-1.7\n1 0 obj"), "", ErrReceiptInvalidMIME},
		{"GIF rejected", []byte("GIF89a\x01\x00\x01\x00"), "", ErrReceiptInvalidMIME},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mime, err := ValidateReceiptImage(tc.data)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("expected error %v, got %v (mime=%q)", tc.wantErr, err, mime)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if mime != tc.wantMIME {
				t.Fatalf("expected mime %q, got %q", tc.wantMIME, mime)
			}
		})
	}
}

func TestNormalizeReceiptResult(t *testing.T) {
	t.Run("non-receipt clears amount and returns friendly warning", func(t *testing.T) {
		res := NormalizeReceiptResult(&ReceiptParseResult{
			IsReceipt:  false,
			Confidence: "HIGH",
			Amount:     "9999",
			Currency:   "TWD",
		})
		if res.IsReceipt || res.Amount != "" || res.Confidence != "LOW" || res.Warning == "" {
			t.Fatalf("expected safe degraded non-receipt result, got %+v", res)
		}
	})

	t.Run("blurry receipt with invalid or negative amount does not pass bad number", func(t *testing.T) {
		res := NormalizeReceiptResult(&ReceiptParseResult{
			IsReceipt:  true,
			Confidence: "HIGH",
			Merchant:   "7-ELEVEN",
			Amount:     "-150",
			TxDate:     "2026-02-30", // invalid date
			Currency:   "invalid",
		})
		if res.Amount != "" {
			t.Fatalf("expected empty amount on negative OCR value, got %q", res.Amount)
		}
		if res.TxDate != "" {
			t.Fatalf("expected empty date on invalid date, got %q", res.TxDate)
		}
		if res.Currency != "TWD" {
			t.Fatalf("expected fallback currency TWD, got %q", res.Currency)
		}
		if res.Confidence != "LOW" || res.Warning == "" {
			t.Fatalf("expected LOW confidence and warning, got %+v", res)
		}
	})

	t.Run("valid receipt sanitizes currency symbols and builds note fallback", func(t *testing.T) {
		res := NormalizeReceiptResult(&ReceiptParseResult{
			IsReceipt:         true,
			Confidence:        "high",
			Merchant:          "星巴克",
			Amount:            "NT$ 1,280.50",
			Currency:          "twd",
			TxDate:            "2026-12-07",
			SuggestedCategory: "餐飲美食",
			Items:             []string{"大杯那堤", "牛肉可頌"},
		})
		if res.Amount != "1280.5" {
			t.Fatalf("expected 1280.5, got %q", res.Amount)
		}
		if res.Currency != "TWD" || res.TxDate != "2026-12-07" || res.Confidence != "HIGH" {
			t.Fatalf("unexpected normalized fields: %+v", res)
		}
		if res.Note != "星巴克（大杯那堤、牛肉可頌）" {
			t.Fatalf("unexpected note fallback: %q", res.Note)
		}
	})
}

func TestGeminiReceiptParser_HTTPContract(t *testing.T) {
	img := minimalPNGBytes()
	wantB64 := base64.StdEncoding.EncodeToString(img)

	var capturedKey string
	var capturedBody []byte

	parser := &GeminiReceiptParser{
		BaseURL: "https://mock.gemini.local",
		Client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				capturedKey = req.Header.Get("x-goog-api-key")
				capturedBody, _ = io.ReadAll(req.Body)

				respPayload := map[string]any{
					"candidates": []map[string]any{
						{
							"content": map[string]any{
								"parts": []map[string]any{
									{
										"text": "```json\n{\"is_receipt\":true,\"confidence\":\"HIGH\",\"merchant\":\"全家便利商店\",\"amount\":\"145\",\"currency\":\"TWD\",\"tx_date\":\"2026-12-07\",\"suggested_category\":\"餐飲美食\",\"note\":\"全家早餐\",\"items\":[\"御飯糰\",\"無糖綠茶\"],\"warning\":\"\"}\n```",
									},
								},
							},
						},
					},
				}
				raw, _ := json.Marshal(respPayload)
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body:       io.NopCloser(bytes.NewReader(raw)),
				}, nil
			}),
		},
	}

	res, err := parser.ParseReceipt(context.Background(), "AIzaSyTestSecretKey1234", ModelGemini25Flash, "image/png", img, []string{"餐飲美食", "交通通勤"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if capturedKey != "AIzaSyTestSecretKey1234" {
		t.Fatalf("expected x-goog-api-key header, got %q", capturedKey)
	}
	if !bytes.Contains(capturedBody, []byte(wantB64)) {
		t.Fatalf("expected request body to embed base64 inlineData")
	}
	if !res.IsReceipt || res.Amount != "145" || res.Merchant != "全家便利商店" || res.SuggestedCategory != "餐飲美食" {
		t.Fatalf("unexpected parsed receipt: %+v", res)
	}
}

func TestGeminiReceiptParser_ErrorMapping(t *testing.T) {
	cases := []struct {
		status  int
		wantErr error
	}{
		{http.StatusUnauthorized, ErrGeminiAuthFailed},
		{http.StatusTooManyRequests, ErrGeminiRateLimited},
		{http.StatusBadGateway, ErrGeminiUnavailable},
	}
	for _, tc := range cases {
		parser := &GeminiReceiptParser{
			BaseURL: "https://mock.gemini.local",
			Client: &http.Client{
				Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
					return &http.Response{
						StatusCode: tc.status,
						Header:     make(http.Header),
						Body:       io.NopCloser(bytes.NewBufferString(`{"error":"mock"}`)),
					}, nil
				}),
			},
		}
		_, err := parser.ParseReceipt(context.Background(), "AIzaSyTestSecretKey1234", ModelGemini25Flash, "image/png", minimalPNGBytes(), nil)
		if !errors.Is(err, tc.wantErr) {
			t.Fatalf("status %d: expected %v, got %v", tc.status, tc.wantErr, err)
		}
	}
}
