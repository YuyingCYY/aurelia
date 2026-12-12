package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"sort"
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

var geminiModelIDPattern = regexp.MustCompile(`^gemini-[a-z0-9][a-z0-9._-]{1,56}$`)

// AllowedModels provides curated fallback model IDs when live discovery is unavailable.
var AllowedModels = []string{
	ModelGemini35FlashLite,
	ModelGemini38Flash,
	ModelGemini31ProPreview,
	ModelGemini25Pro,
	ModelGemini25Flash,
}

// IsValidModelID validates a Gemini model identifier by safe format rather than a hardcoded
// allowlist, so newly released Gemini generations (3.x, 4.x, ...) work without code deploys.
func IsValidModelID(model string) bool {
	return geminiModelIDPattern.MatchString(strings.TrimSpace(model))
}

// IsAllowedModel checks whether a model identifier is a valid Gemini model ID.
func IsAllowedModel(model string) bool {
	return IsValidModelID(model)
}

func apiKeyAAD(userID uuid.UUID) []byte {
	return []byte(userID.String() + ":gemini_api_key")
}

// ModelOption represents a selectable Gemini model returned to the settings UI.
type ModelOption struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
	Description string `json:"description,omitempty"`
}

// AvailableModelsResult returns discovered Gemini models and whether they were fetched live.
type AvailableModelsResult struct {
	Models []ModelOption `json:"models"`
	Source string        `json:"source"` // "live" | "fallback"
}

// ModelLister queries Google Gemini for models accessible to a specific API key.
type ModelLister interface {
	ListModels(ctx context.Context, apiKey string) ([]ModelOption, error)
}

// GeminiHTTPModelLister calls GET /v1beta/models using x-goog-api-key.
type GeminiHTTPModelLister struct {
	Client  *http.Client
	BaseURL string
}

func NewGeminiHTTPModelLister() *GeminiHTTPModelLister {
	return &GeminiHTTPModelLister{
		Client:  &http.Client{Timeout: 8 * time.Second},
		BaseURL: "https://generativelanguage.googleapis.com",
	}
}

func isExcludedNonChatModel(id string) bool {
	lower := strings.ToLower(id)
	for _, kw := range []string{"embedding", "imagen", "veo", "tts", "aqa", "robotics", "bisection", "audio-only", "native-audio"} {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

func (l *GeminiHTTPModelLister) ListModels(ctx context.Context, apiKey string) ([]ModelOption, error) {
	if strings.TrimSpace(apiKey) == "" {
		return nil, ErrAPIKeyNotConfigured
	}
	endpoint := fmt.Sprintf("%s/v1beta/models?pageSize=100", strings.TrimRight(l.BaseURL, "/"))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, ErrGeminiUnavailable
	}
	req.Header.Set("x-goog-api-key", apiKey)

	resp, err := l.Client.Do(req)
	if err != nil {
		return nil, ErrGeminiUnavailable
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		geminiStatus, geminiMsg := parseGeminiAPIError(errBody, apiKey)
		return nil, classifyGeminiHTTPError(resp.StatusCode, geminiStatus, geminiMsg)
	}

	var payload struct {
		Models []struct {
			Name                       string   `json:"name"`
			DisplayName                string   `json:"displayName"`
			Description                string   `json:"description"`
			SupportedGenerationMethods []string `json:"supportedGenerationMethods"`
		} `json:"models"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 512*1024)).Decode(&payload); err != nil {
		return nil, fmt.Errorf("decode gemini models list: %w", err)
	}

	out := make([]ModelOption, 0, len(payload.Models))
	seen := make(map[string]bool)
	for _, m := range payload.Models {
		id := strings.TrimPrefix(strings.TrimSpace(m.Name), "models/")
		if !IsValidModelID(id) || seen[id] || isExcludedNonChatModel(id) {
			continue
		}
		supportsGenerate := false
		for _, method := range m.SupportedGenerationMethods {
			if method == "generateContent" {
				supportsGenerate = true
				break
			}
		}
		if !supportsGenerate {
			continue
		}
		seen[id] = true
		display := strings.TrimSpace(m.DisplayName)
		if display == "" {
			display = id
		}
		out = append(out, ModelOption{
			ID:          id,
			DisplayName: display,
			Description: strings.TrimSpace(m.Description),
		})
	}

	// Sort newest generation first (reverse lexicographical puts gemini-4.x > gemini-3.x > gemini-2.5)
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID > out[j].ID
	})
	return out, nil
}

func defaultModelOptions() []ModelOption {
	return []ModelOption{
		{ID: ModelGemini35FlashLite, DisplayName: "Gemini 3.5 Flash-Lite", Description: "極速低延遲、日常財務對話與收據辨識"},
		{ID: ModelGemini38Flash, DisplayName: "Gemini 3.8 Flash", Description: "高階推理、深度財務健檢與投資組合診斷"},
		{ID: ModelGemini31ProPreview, DisplayName: "Gemini 3.1 Pro Preview", Description: "複雜多步驟推理與進階分析"},
		{ID: ModelGemini25Pro, DisplayName: "Gemini 2.5 Pro（舊版）", Description: "部分新金鑰可能已停用"},
		{ID: ModelGemini25Flash, DisplayName: "Gemini 2.5 Flash（舊版）", Description: "部分新金鑰可能已停用"},
	}
}

// ConnectivityTester verifies that a Gemini API key and model can actually generate responses.
type ConnectivityTester interface {
	TestKey(ctx context.Context, apiKey, model string) error
}

// GeminiHTTPTester performs a minimal 1-token generateContent check against the Gemini API
// using x-goog-api-key so retired/restricted models fail fast instead of returning false positives.
// Never logs or returns the raw API key in errors.
type GeminiHTTPTester struct {
	Client  *http.Client
	BaseURL string
}

func NewGeminiHTTPTester() *GeminiHTTPTester {
	return &GeminiHTTPTester{
		Client:  &http.Client{Timeout: 12 * time.Second},
		BaseURL: "https://generativelanguage.googleapis.com",
	}
}

func (t *GeminiHTTPTester) TestKey(ctx context.Context, apiKey, model string) error {
	if strings.TrimSpace(apiKey) == "" {
		return ErrAPIKeyNotConfigured
	}
	if !IsValidModelID(model) {
		model = DefaultGeminiModel
	}
	endpoint := fmt.Sprintf("%s/v1beta/models/%s:generateContent", strings.TrimRight(t.BaseURL, "/"), model)
	bodyBytes := []byte(`{"contents":[{"role":"user","parts":[{"text":"hi"}]}],"generationConfig":{"maxOutputTokens":1}}`)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return ErrGeminiUnavailable
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", apiKey)

	resp, err := t.Client.Do(req)
	if err != nil {
		return ErrGeminiUnavailable
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	geminiStatus, geminiMsg := parseGeminiAPIError(errBody, apiKey)
	slog.Warn("gemini connectivity test rejected",
		slog.Int("status", resp.StatusCode),
		slog.String("model", model),
		slog.String("gemini_status", geminiStatus),
		slog.String("gemini_message", geminiMsg),
	)
	if resp.StatusCode == http.StatusBadRequest && geminiStatus == "" && geminiMsg == "" {
		return ErrGeminiAuthFailed
	}
	return classifyGeminiHTTPError(resp.StatusCode, geminiStatus, geminiMsg)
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
	lister ModelLister
}

func NewSettingsService(pool *pgxpool.Pool, cipher *crypto.Cipher, tester ConnectivityTester) *SettingsService {
	if tester == nil {
		tester = NewGeminiHTTPTester()
	}
	return &SettingsService{
		q:      sqlc.New(pool),
		cipher: cipher,
		tester: tester,
		lister: NewGeminiHTTPModelLister(),
	}
}

// ListAvailableModels fetches the live list of generateContent-capable Gemini models for the user's
// stored BYOK API key, falling back gracefully to curated defaults when no key is configured or
// the upstream API is temporarily unreachable.
func (s *SettingsService) ListAvailableModels(ctx context.Context, userID uuid.UUID) (*AvailableModelsResult, error) {
	apiKey, _, err := s.ResolveCredentials(ctx, userID)
	if err != nil || s.lister == nil {
		return &AvailableModelsResult{
			Models: defaultModelOptions(),
			Source: "fallback",
		}, nil
	}
	models, err := s.lister.ListModels(ctx, apiKey)
	if err != nil || len(models) == 0 {
		slog.Warn("gemini live model discovery failed, using fallback list", slog.Any("error", err))
		return &AvailableModelsResult{
			Models: defaultModelOptions(),
			Source: "fallback",
		}, nil
	}
	return &AvailableModelsResult{
		Models: models,
		Source: "live",
	}, nil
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
	if !IsValidModelID(model) {
		return nil, fmt.Errorf("%w: model ID must start with gemini- (e.g. gemini-3.5-flash-lite)", ErrInvalidModel)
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

	if !IsValidModelID(model) {
		return nil, fmt.Errorf("%w: model ID must start with gemini- (e.g. gemini-3.5-flash-lite)", ErrInvalidModel)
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
