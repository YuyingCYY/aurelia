package ai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/shopspring/decimal"

	"github.com/YuyingCYY/aurelia/backend/internal/db/sqlc"
	"github.com/YuyingCYY/aurelia/backend/internal/middleware"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/httpx"
)

const (
	// MaxReceiptImageBytes caps uploaded receipt images at 5 MiB to protect 1GB RAM hosts.
	MaxReceiptImageBytes     = 5 * 1024 * 1024
	maxReceiptMultipartBytes = MaxReceiptImageBytes + 128*1024 // small overhead for multipart headers
)

var (
	ErrReceiptEmpty        = errors.New("receipt image file is empty")
	ErrReceiptTooLarge     = errors.New("receipt image exceeds 5MB limit")
	ErrReceiptInvalidMIME  = errors.New("unsupported receipt image format")
	ErrReceiptParseFailure = errors.New("failed to parse receipt response")
)

var allowedReceiptMIMEs = map[string]bool{
	"image/jpeg": true,
	"image/png":  true,
	"image/webp": true,
}

// ReceiptParseResult is the structured extraction returned to the Quick-Add form for user confirmation.
type ReceiptParseResult struct {
	IsReceipt           bool     `json:"is_receipt"`
	Confidence          string   `json:"confidence"` // HIGH | MEDIUM | LOW
	Merchant            string   `json:"merchant"`
	Amount              string   `json:"amount"`
	Currency            string   `json:"currency"`
	TxDate              string   `json:"tx_date"`
	SuggestedCategory   string   `json:"suggested_category"`
	SuggestedCategoryID *string  `json:"suggested_category_id,omitempty"`
	Note                string   `json:"note"`
	Items               []string `json:"items"`
	Warning             string   `json:"warning,omitempty"`
}

// ReceiptParserProvider abstracts multimodal receipt extraction so tests can inject deterministic mocks.
type ReceiptParserProvider interface {
	ParseReceipt(ctx context.Context, apiKey, model, mimeType string, imageBytes []byte, categoryNames []string) (*ReceiptParseResult, error)
}

// ValidateReceiptImage verifies size bounds and detects actual magic-byte MIME type (ignoring client headers).
func ValidateReceiptImage(data []byte) (string, error) {
	if len(data) == 0 {
		return "", ErrReceiptEmpty
	}
	if len(data) > MaxReceiptImageBytes {
		return "", ErrReceiptTooLarge
	}
	detected := http.DetectContentType(data)
	if !allowedReceiptMIMEs[detected] {
		return "", fmt.Errorf("%w: %s", ErrReceiptInvalidMIME, detected)
	}
	return detected, nil
}

// NormalizeReceiptResult sanitizes LLM OCR output to prevent invalid/negative amounts, malformed dates,
// or hallucinated numbers on blurry / non-receipt photos.
func NormalizeReceiptResult(raw *ReceiptParseResult) *ReceiptParseResult {
	if raw == nil {
		return &ReceiptParseResult{
			IsReceipt:  false,
			Confidence: "LOW",
			Currency:   "TWD",
			Items:      []string{},
			Warning:    "無法辨識圖片內容，請重新拍攝或手動輸入。",
		}
	}

	out := &ReceiptParseResult{
		IsReceipt:         raw.IsReceipt,
		Confidence:        strings.ToUpper(strings.TrimSpace(raw.Confidence)),
		Merchant:          strings.TrimSpace(raw.Merchant),
		Currency:          strings.ToUpper(strings.TrimSpace(raw.Currency)),
		TxDate:            strings.TrimSpace(raw.TxDate),
		SuggestedCategory: strings.TrimSpace(raw.SuggestedCategory),
		Note:              strings.TrimSpace(raw.Note),
		Items:             make([]string, 0, len(raw.Items)),
		Warning:           strings.TrimSpace(raw.Warning),
	}
	for _, it := range raw.Items {
		if trimmed := strings.TrimSpace(it); trimmed != "" {
			out.Items = append(out.Items, trimmed)
		}
	}

	if len(out.Currency) != 3 {
		out.Currency = "TWD"
	}

	if out.TxDate != "" {
		if _, err := time.Parse("2006-01-02", out.TxDate); err != nil {
			out.TxDate = ""
		}
	}

	if !out.IsReceipt {
		out.Amount = ""
		out.Confidence = "LOW"
		if out.Warning == "" {
			out.Warning = "圖片似乎不是收據或發票，或畫面過於模糊，請重新拍攝或手動輸入。"
		}
		return out
	}

	cleanedAmt := sanitizeReceiptAmount(raw.Amount)
	if cleanedAmt != "" {
		if dec, err := decimal.NewFromString(cleanedAmt); err == nil && dec.IsPositive() {
			out.Amount = dec.String()
		} else {
			out.Amount = ""
		}
	}

	if out.Note == "" && out.Merchant != "" {
		if len(out.Items) > 0 {
			summary := out.Items
			if len(summary) > 3 {
				summary = summary[:3]
			}
			out.Note = fmt.Sprintf("%s（%s）", out.Merchant, strings.Join(summary, "、"))
		} else {
			out.Note = out.Merchant
		}
	}

	if out.Amount == "" {
		out.Confidence = "LOW"
		if out.Warning == "" {
			out.Warning = "已辨識為收據，但總金額過於模糊無法判讀，請手動確認金額。"
		}
	} else if out.Confidence != "HIGH" && out.Confidence != "MEDIUM" && out.Confidence != "LOW" {
		out.Confidence = "MEDIUM"
	}

	return out
}

func sanitizeReceiptAmount(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	replacer := strings.NewReplacer(",", "", "NT$", "", "TWD", "", "USD", "", "$", "", "¥", "", "€", "", " ", "")
	return strings.TrimSpace(replacer.Replace(strings.ToUpper(s)))
}

// GeminiReceiptParser invokes Gemini Multimodal generateContent with inlineData strictly in memory.
type GeminiReceiptParser struct {
	Client  *http.Client
	BaseURL string
}

func NewGeminiReceiptParser() *GeminiReceiptParser {
	return &GeminiReceiptParser{
		Client:  &http.Client{Timeout: 35 * time.Second},
		BaseURL: "https://generativelanguage.googleapis.com",
	}
}

func (p *GeminiReceiptParser) ParseReceipt(ctx context.Context, apiKey, model, mimeType string, imageBytes []byte, categoryNames []string) (*ReceiptParseResult, error) {
	if strings.TrimSpace(apiKey) == "" {
		return nil, ErrAPIKeyNotConfigured
	}
	if !IsAllowedModel(model) {
		model = DefaultGeminiModel
	}

	catList := "餐飲美食、交通通勤、日用採買、居家生活、醫療保健、娛樂休閒、其他支出"
	if len(categoryNames) > 0 {
		catList = strings.Join(categoryNames, "、")
	}

	prompt := fmt.Sprintf(`你是一個精準的台灣與國際收據／電子發票 OCR 記帳助理。請分析這張圖片並回傳嚴格的 JSON 物件（不要加入任何多餘說明文字）：
{
  "is_receipt": boolean,          // 若不是收據、發票、帳單或圖片完全模糊無法辨識，設為 false
  "confidence": "HIGH" | "MEDIUM" | "LOW",
  "merchant": string,             // 店家或品牌名稱，無法辨識則回傳 ""
  "amount": string,               // 實付總金額純數字字串（例："285" 或 "12.50"），無法判讀則回傳 ""，嚴禁猜測
  "currency": string,             // 3碼幣別代碼，台灣發票預設 "TWD"
  "tx_date": string,              // 消費日期 YYYY-MM-DD（民國年請加 1911 轉西元年，例如 115/12/07 -> 2026-12-07），無法辨識則回傳 ""
  "suggested_category": string,   // 從以下類別中挑選最符合的一個：%s
  "note": string,                 // 簡短繁體中文備註（店家＋主要品項）
  "items": string[],              // 最多列出 5 項主要消費品項名稱
  "warning": string               // 若圖片模糊、金額不確定或非收據，提供簡短繁體中文提醒，否則為 ""
}`, catList)

	payload := map[string]any{
		"contents": []map[string]any{
			{
				"role": "user",
				"parts": []map[string]any{
					{"text": prompt},
					{
						"inlineData": map[string]any{
							"mimeType": mimeType,
							"data":     base64.StdEncoding.EncodeToString(imageBytes),
						},
					},
				},
			},
		},
		"generationConfig": map[string]any{
			"responseMimeType": "application/json",
			"temperature":      0.1,
		},
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal receipt payload: %w", err)
	}

	endpoint := fmt.Sprintf("%s/v1beta/models/%s:generateContent", strings.TrimRight(p.BaseURL, "/"), model)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, ErrGeminiUnavailable
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", apiKey)

	resp, err := p.Client.Do(req)
	if err != nil {
		return nil, ErrGeminiUnavailable
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		geminiStatus, geminiMsg := parseGeminiAPIError(errBody, apiKey)
		return nil, classifyGeminiHTTPError(resp.StatusCode, geminiStatus, geminiMsg)
	}

	var apiResp struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2*1024*1024)).Decode(&apiResp); err != nil {
		return nil, ErrReceiptParseFailure
	}
	if len(apiResp.Candidates) == 0 || len(apiResp.Candidates[0].Content.Parts) == 0 {
		return NormalizeReceiptResult(nil), nil
	}

	rawText := strings.TrimSpace(apiResp.Candidates[0].Content.Parts[0].Text)
	rawText = stripJSONFences(rawText)

	var parsed ReceiptParseResult
	if err := json.Unmarshal([]byte(rawText), &parsed); err != nil {
		return NormalizeReceiptResult(nil), nil
	}
	return NormalizeReceiptResult(&parsed), nil
}

func stripJSONFences(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		if idx := strings.Index(s, "\n"); idx != -1 {
			s = s[idx+1:]
		}
		s = strings.TrimSuffix(strings.TrimSpace(s), "```")
	}
	return strings.TrimSpace(s)
}

// ReceiptService coordinates BYOK key decryption, user expense category matching, and in-memory OCR.
type ReceiptService struct {
	q        *sqlc.Queries
	settings *SettingsService
	parser   ReceiptParserProvider
}

func NewReceiptService(pool *pgxpool.Pool, settings *SettingsService, parser ReceiptParserProvider) *ReceiptService {
	if parser == nil {
		parser = NewGeminiReceiptParser()
	}
	return &ReceiptService{
		q:        sqlc.New(pool),
		settings: settings,
		parser:   parser,
	}
}

func (s *ReceiptService) ParseReceiptImage(ctx context.Context, userID uuid.UUID, imageBytes []byte) (*ReceiptParseResult, error) {
	mimeType, err := ValidateReceiptImage(imageBytes)
	if err != nil {
		return nil, err
	}

	apiKey, model, err := s.settings.ResolveCredentials(ctx, userID)
	if err != nil {
		return nil, err
	}

	cats, err := s.q.ListCategoriesByUser(ctx, sqlc.ListCategoriesByUserParams{
		UserID:  uuid.NullUUID{UUID: userID, Valid: true},
		Column2: "EXPENSE",
	})
	if err != nil {
		cats = nil // non-fatal: proceed with default category suggestions
	}

	catNames := make([]string, 0, len(cats))
	for _, cat := range cats {
		catNames = append(catNames, cat.Name)
	}

	res, err := s.parser.ParseReceipt(ctx, apiKey, model, mimeType, imageBytes, catNames)
	if err != nil {
		return nil, err
	}

	normalized := NormalizeReceiptResult(res)
	if normalized.SuggestedCategory != "" && len(cats) > 0 {
		if matchedID := matchCategoryID(cats, normalized.SuggestedCategory); matchedID != "" {
			normalized.SuggestedCategoryID = &matchedID
		}
	}
	return normalized, nil
}

func matchCategoryID(cats []sqlc.Category, suggested string) string {
	needle := strings.ToLower(strings.TrimSpace(suggested))
	if needle == "" {
		return ""
	}
	for _, c := range cats {
		if strings.ToLower(strings.TrimSpace(c.Name)) == needle {
			return c.ID.String()
		}
	}
	for _, c := range cats {
		name := strings.ToLower(strings.TrimSpace(c.Name))
		if strings.Contains(name, needle) || strings.Contains(needle, name) {
			return c.ID.String()
		}
	}
	return ""
}

type ReceiptHandler struct {
	svc *ReceiptService
	rdb *redis.Client
}

func NewReceiptHandler(svc *ReceiptService, rdb *redis.Client) *ReceiptHandler {
	return &ReceiptHandler{svc: svc, rdb: rdb}
}

func (h *ReceiptHandler) RegisterRoutes(v1 *gin.RouterGroup, authMW gin.HandlerFunc) {
	v1.POST("/ai/receipt-parse", authMW, h.parseReceipt)
}

func (h *ReceiptHandler) allowAIRateLimit(c *gin.Context, userID uuid.UUID) bool {
	if h.rdb == nil {
		return true
	}
	key := fmt.Sprintf("rl:ai:%s", userID.String())
	count, err := h.rdb.Incr(c.Request.Context(), key).Result()
	if err != nil {
		return true
	}
	if count == 1 {
		_ = h.rdb.Expire(c.Request.Context(), key, aiRateLimitWindow).Err()
	}
	return count <= aiRateLimitPerMin
}

// parseReceipt streams multipart upload strictly in memory (MultipartReader, zero disk temp files).
func (h *ReceiptHandler) parseReceipt(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	if !h.allowAIRateLimit(c, userID) {
		httpx.Fail(c, http.StatusTooManyRequests, httpx.CodeRateLimited, "AI 請求過於頻繁，請稍候一分鐘再試。")
		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxReceiptMultipartBytes)
	mr, err := c.Request.MultipartReader()
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "請使用 multipart/form-data 上傳收據圖片（欄位名稱 file）。")
		return
	}

	var imageBytes []byte
	foundFile := false
	for {
		part, partErr := mr.NextPart()
		if errors.Is(partErr, io.EOF) {
			break
		}
		if partErr != nil {
			var maxBytesErr *http.MaxBytesError
			if errors.As(partErr, &maxBytesErr) {
				httpx.Fail(c, http.StatusBadRequest, "RECEIPT_FILE_TOO_LARGE", "檔案大小超過 5MB 上限，請壓縮後再上傳。")
				return
			}
			httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "讀取上傳圖片失敗。")
			return
		}
		if part.FormName() != "file" {
			_ = part.Close()
			continue
		}
		foundFile = true
		data, readErr := io.ReadAll(io.LimitReader(part, MaxReceiptImageBytes+1))
		_ = part.Close()
		if readErr != nil {
			var maxBytesErr *http.MaxBytesError
			if errors.As(readErr, &maxBytesErr) {
				httpx.Fail(c, http.StatusBadRequest, "RECEIPT_FILE_TOO_LARGE", "檔案大小超過 5MB 上限，請壓縮後再上傳。")
				return
			}
			httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "讀取圖片資料失敗。")
			return
		}
		imageBytes = data
		break
	}

	if !foundFile {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "缺少收據圖片欄位 file。")
		return
	}

	res, err := h.svc.ParseReceiptImage(c.Request.Context(), userID, imageBytes)
	if err != nil {
		switch {
		case errors.Is(err, ErrReceiptEmpty):
			httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "上傳的收據檔案為空。")
		case errors.Is(err, ErrReceiptTooLarge):
			httpx.Fail(c, http.StatusBadRequest, "RECEIPT_FILE_TOO_LARGE", "檔案大小超過 5MB 上限，請壓縮後再上傳。")
		case errors.Is(err, ErrReceiptInvalidMIME):
			httpx.Fail(c, http.StatusBadRequest, "RECEIPT_INVALID_MIME", "僅支援 JPEG、PNG 或 WebP 格式的收據照片。")
		case errors.Is(err, ErrAPIKeyNotConfigured):
			httpx.Fail(c, http.StatusBadRequest, "AI_KEY_NOT_CONFIGURED", "請先前往「設定 → AI 助理」綁定您的 Gemini API Key。")
		case errors.Is(err, ErrGeminiAuthFailed):
			httpx.Fail(c, http.StatusBadRequest, "AI_KEY_INVALID", "Gemini API Key 驗證失敗，請至設定頁檢查金鑰。")
		case errors.Is(err, ErrGeminiModelNotFound):
			httpx.Fail(c, http.StatusBadRequest, "AI_MODEL_NOT_FOUND", "所選的 Gemini 模型目前無法使用或已停用，請前往「設定 → AI 助理」切換其他模型。")
		case errors.Is(err, ErrGeminiRateLimited):
			httpx.Fail(c, http.StatusTooManyRequests, httpx.CodeRateLimited, "Gemini API 配額已達上限，請稍後再試。")
		default:
			httpx.Fail(c, http.StatusBadGateway, httpx.CodeServiceUnavail, "收據辨識服務暫時無法使用，請稍後再試。")
		}
		return
	}

	httpx.OK(c, res)
}
