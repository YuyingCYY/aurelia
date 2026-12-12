package ai

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/YuyingCYY/aurelia/backend/internal/db/sqlc"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/crypto"
)

const (
	ModelGemini35FlashLite  = "gemini-3.5-flash-lite"
	ModelGemini38Flash      = "gemini-3.8-flash"
	ModelGemini31ProPreview = "gemini-3.1-pro-preview"
	ModelGemini25Pro        = "gemini-2.5-pro"
	ModelGemini25Flash      = "gemini-2.5-flash"
	DefaultGeminiModel      = ModelGemini35FlashLite
	currentKeyVersion       = int16(1)
)

var (
	ErrInvalidModel        = errors.New("unsupported gemini model")
	ErrInvalidAPIKey       = errors.New("invalid gemini api key format")
	ErrAPIKeyNotConfigured = errors.New("gemini api key is not configured")
	ErrGeminiAuthFailed    = errors.New("gemini api key was rejected by Google AI")
	ErrGeminiModelNotFound = errors.New("gemini model not found or unavailable")
	ErrGeminiBadRequest    = errors.New("gemini api rejected request payload")
	ErrGeminiRateLimited   = errors.New("gemini api quota exceeded or rate limited")
	ErrGeminiOverloaded    = errors.New("gemini api is temporarily overloaded")
	ErrGeminiUnavailable   = errors.New("gemini api is currently unreachable")
)

var AllowedModels = []string{
	ModelGemini35FlashLite,
	ModelGemini38Flash,
	ModelGemini31ProPreview,
	ModelGemini25Pro,
	ModelGemini25Flash,
}

func IsAllowedModel(model string) bool {
	for _, m := range AllowedModels {
		if m == model {
			return true
		}
	}
	return false
}

func apiKeyAAD(userID uuid.UUID) []byte {
	return []byte(userID.String() + ":gemini_api_key")
}

// ConnectivityTester verifies that a Gemini API key can authenticate against Google AI.
type ConnectivityTester interface {
	TestKey(ctx context.Context, apiKey, model string) error
}

// GeminiHTTPTester performs a lightweight metadata GET against the Gemini API using x-goog-api-key.
// Never logs or returns the raw API key in errors.
type GeminiHTTPTester struct {
	Client  *http.Client
	BaseURL string
}

func NewGeminiHTTPTester() *GeminiHTTPTester {
	return &GeminiHTTPTester{
		Client:  &http.Client{Timeout: 8 * time.Second},
		BaseURL: "https://generativelanguage.googleapis.com",
	}
}

func (t *GeminiHTTPTester) TestKey(ctx context.Context, apiKey, model string) error {
	if strings.TrimSpace(apiKey) == "" {
		return ErrAPIKeyNotConfigured
	}
	if !IsAllowedModel(model) {
		model = ModelGemini25Flash
	}
	endpoint := fmt.Sprintf("%s/v1beta/models/%s", strings.TrimRight(t.BaseURL, "/"), model)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return ErrGeminiUnavailable
	}
	req.Header.Set("x-goog-api-key", apiKey)

	resp, err := t.Client.Do(req)
	if err != nil {
		return ErrGeminiUnavailable
	}
	defer func() { _ = resp.Body.Close() }()

	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return nil
	case resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return ErrGeminiAuthFailed
	case resp.StatusCode == http.StatusNotFound:
		return ErrGeminiModelNotFound
	case resp.StatusCode == http.StatusTooManyRequests:
		return ErrGeminiRateLimited
	default:
		return ErrGeminiUnavailable
	}
}

type AISettingsDTO struct {
	HasAPIKey       bool     `json:"has_api_key"`
	MaskedAPIKey    string   `json:"masked_api_key"`
	PreferredModel  string   `json:"preferred_model"`
	AvailableModels []string `json:"available_models"`
}

type TestConnectionResult struct {
	Connected bool   `json:"connected"`
	Model     string `json:"model"`
	Message   string `json:"message"`
}

type SettingsService struct {
	q      *sqlc.Queries
	cipher *crypto.Cipher
	tester ConnectivityTester
}

func NewSettingsService(pool *pgxpool.Pool, cipher *crypto.Cipher, tester ConnectivityTester) *SettingsService {
	if tester == nil {
		tester = NewGeminiHTTPTester()
	}
	return &SettingsService{
		q:      sqlc.New(pool),
		cipher: cipher,
		tester: tester,
	}
}

func (s *SettingsService) GetSettings(ctx context.Context, userID uuid.UUID) (*AISettingsDTO, error) {
	row, err := s.q.GetUserAISettings(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("load ai settings: %w", err)
	}
	return s.toDTO(userID, row)
}

func (s *SettingsService) UpdateSettings(ctx context.Context, userID uuid.UUID, apiKey *string, preferredModel string) (*AISettingsDTO, error) {
	current, err := s.q.GetUserAISettings(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("load current ai settings: %w", err)
	}

	model := strings.TrimSpace(preferredModel)
	if model == "" {
		model = current.GeminiPreferredModel
	}
	if !IsAllowedModel(model) {
		return nil, fmt.Errorf("%w: must be one of %s", ErrInvalidModel, strings.Join(AllowedModels, ", "))
	}

	if apiKey != nil && strings.TrimSpace(*apiKey) != "" {
		rawKey := strings.TrimSpace(*apiKey)
		if len(rawKey) < 12 || len(rawKey) > 256 || strings.ContainsAny(rawKey, " \t\r\n") {
			return nil, fmt.Errorf("%w: key must be 12-256 non-whitespace characters", ErrInvalidAPIKey)
		}
		ct, nonce, err := s.cipher.Encrypt([]byte(rawKey), apiKeyAAD(userID))
		if err != nil {
			return nil, fmt.Errorf("encrypt gemini api key: %w", err)
		}
		updated, err := s.q.UpdateUserAIKeyAndModel(ctx, sqlc.UpdateUserAIKeyAndModelParams{
			ID:                   userID,
			GeminiApiKeyEnc:      ct,
			GeminiApiKeyNonce:    nonce,
			GeminiApiKeyVersion:  currentKeyVersion,
			GeminiPreferredModel: model,
		})
		if err != nil {
			return nil, fmt.Errorf("save encrypted gemini api key: %w", err)
		}
		return s.toDTO(userID, sqlc.GetUserAISettingsRow(updated))
	}

	updated, err := s.q.UpdateUserAIModelOnly(ctx, sqlc.UpdateUserAIModelOnlyParams{
		ID:                   userID,
		GeminiPreferredModel: model,
	})
	if err != nil {
		return nil, fmt.Errorf("update preferred gemini model: %w", err)
	}
	return s.toDTO(userID, sqlc.GetUserAISettingsRow(updated))
}

func (s *SettingsService) DeleteAPIKey(ctx context.Context, userID uuid.UUID) error {
	if err := s.q.ClearUserAIKey(ctx, userID); err != nil {
		return fmt.Errorf("clear gemini api key: %w", err)
	}
	return nil
}

// ResolveCredentials decrypts the user's stored Gemini BYOK API key and preferred model.
func (s *SettingsService) ResolveCredentials(ctx context.Context, userID uuid.UUID) (apiKey string, model string, err error) {
	row, err := s.q.GetUserAISettings(ctx, userID)
	if err != nil {
		return "", "", fmt.Errorf("load ai credentials: %w", err)
	}
	model = row.GeminiPreferredModel
	if !IsAllowedModel(model) {
		model = ModelGemini25Pro
	}
	if len(row.GeminiApiKeyEnc) == 0 || len(row.GeminiApiKeyNonce) == 0 {
		return "", model, ErrAPIKeyNotConfigured
	}
	plain, err := s.cipher.Decrypt(row.GeminiApiKeyEnc, row.GeminiApiKeyNonce, apiKeyAAD(userID))
	if err != nil {
		return "", model, fmt.Errorf("decrypt gemini api key: %w", err)
	}
	return string(plain), model, nil
}

// TestConnection tests either the supplied overrideAPIKey or the user's stored BYOK key.
func (s *SettingsService) TestConnection(ctx context.Context, userID uuid.UUID, overrideAPIKey, overrideModel string) (*TestConnectionResult, error) {
	var (
		key   string
		model string
		err   error
	)

	if strings.TrimSpace(overrideAPIKey) != "" {
		key = strings.TrimSpace(overrideAPIKey)
		model = strings.TrimSpace(overrideModel)
		if model == "" {
			if row, rowErr := s.q.GetUserAISettings(ctx, userID); rowErr == nil && IsAllowedModel(row.GeminiPreferredModel) {
				model = row.GeminiPreferredModel
			} else {
				model = ModelGemini25Pro
			}
		}
	} else {
		key, model, err = s.ResolveCredentials(ctx, userID)
		if err != nil {
			return nil, err
		}
		if m := strings.TrimSpace(overrideModel); m != "" {
			model = m
		}
	}

	if !IsAllowedModel(model) {
		return nil, fmt.Errorf("%w: must be one of %s", ErrInvalidModel, strings.Join(AllowedModels, ", "))
	}

	if err := s.tester.TestKey(ctx, key, model); err != nil {
		return nil, err
	}

	return &TestConnectionResult{
		Connected: true,
		Model:     model,
		Message:   fmt.Sprintf("成功連線至 Google Gemini (%s)", model),
	}, nil
}

func (s *SettingsService) toDTO(userID uuid.UUID, row sqlc.GetUserAISettingsRow) (*AISettingsDTO, error) {
	model := row.GeminiPreferredModel
	if !IsAllowedModel(model) {
		model = ModelGemini25Pro
	}

	hasKey := len(row.GeminiApiKeyEnc) > 0 && len(row.GeminiApiKeyNonce) > 0
	masked := ""
	if hasKey {
		plain, err := s.cipher.Decrypt(row.GeminiApiKeyEnc, row.GeminiApiKeyNonce, apiKeyAAD(userID))
		if err != nil {
			return nil, fmt.Errorf("decrypt stored gemini key: %w", err)
		}
		masked = crypto.MaskSecret(string(plain))
	}

	modelsCopy := make([]string, len(AllowedModels))
	copy(modelsCopy, AllowedModels)

	return &AISettingsDTO{
		HasAPIKey:       hasKey,
		MaskedAPIKey:    masked,
		PreferredModel:  model,
		AvailableModels: modelsCopy,
	}, nil
}
