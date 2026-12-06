package ai

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/YuyingCYY/aurelia/backend/internal/middleware"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/httpx"
)

type stockBriefReq struct {
	Symbol string `json:"symbol" binding:"required"`
}

type expenseAuditReq struct {
	YearMonth string `json:"year_month"`
}

type portfolioHealthReq struct {
	Market string `json:"market"`
}

func (h *ChatHandler) quickStockBrief(c *gin.Context) {
	var req stockBriefReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "symbol is required")
		return
	}
	sym := strings.ToUpper(strings.TrimSpace(req.Symbol))
	title := fmt.Sprintf("個股情報：%s", sym)
	prompt := fmt.Sprintf(
		"請先呼叫 get_holding_detail 查詢我對 %s 的持股成本與損益，再結合最新公開財報與新聞動態整理一份結構化個股情報簡報（包含：1. 目前持倉概況 2. 近期營運與新聞重點 3. 主要風險與觀察指標），並附上參考來源與投資免責聲明。",
		sym,
	)
	h.runQuickActionSSE(c, title, prompt, true)
}

func (h *ChatHandler) quickExpenseAudit(c *gin.Context) {
	var req expenseAuditReq
	_ = c.ShouldBindJSON(&req)
	ym := strings.TrimSpace(req.YearMonth)
	if ym == "" {
		ym = time.Now().UTC().Format("2006-01")
	}
	title := fmt.Sprintf("花費診斷：%s", ym)
	prompt := fmt.Sprintf(
		"請呼叫 get_expense_analytics 與 get_cashflow_overview 分析我在 %s 的花費結構、MoM 變化、Top 標籤、固定開銷與預算執行情況，指出 2-3 個最值得優化的消費習慣並提供具體可執行的省錢建議。",
		ym,
	)
	h.runQuickActionSSE(c, title, prompt, false)
}

func (h *ChatHandler) quickPortfolioHealth(c *gin.Context) {
	var req portfolioHealthReq
	_ = c.ShouldBindJSON(&req)
	market := strings.ToUpper(strings.TrimSpace(req.Market))
	if market != "TW" && market != "US" {
		market = "ALL"
	}
	title := fmt.Sprintf("投資組合健檢 (%s)", market)
	prompt := fmt.Sprintf(
		"請呼叫 get_stock_portfolio（market=%s）全面健檢我的投資組合，使用 Markdown 表格整理前幾大持股權重與報酬率，分析單一標的集中度風險、台美股配置比例與股息表現，最後附上投資免責聲明。",
		market,
	)
	h.runQuickActionSSE(c, title, prompt, false)
}

func (h *ChatHandler) runQuickActionSSE(c *gin.Context, title, prompt string, enableGoogleSearch bool) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	if !h.allowAIRateLimit(c, userID) {
		httpx.Fail(c, http.StatusTooManyRequests, httpx.CodeRateLimited, "AI 請求過於頻繁，請稍候一分鐘再試。")
		return
	}

	conv, err := h.orch.CreateConversation(c.Request.Context(), userID, title)
	if err != nil {
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to create quick action conversation")
		return
	}

	c.Header("Content-Type", "text/event-stream; charset=utf-8")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Header("X-Conversation-ID", conv.ID.String())
	c.Status(http.StatusOK)

	flusher, _ := c.Writer.(http.Flusher)
	emitter := &sseWriter{w: c.Writer, flusher: flusher}
	emitter.send("meta", map[string]any{"conversation_id": conv.ID.String(), "title": conv.Title})

	_, err = h.orch.RunChat(c.Request.Context(), userID, conv.ID, prompt, enableGoogleSearch, emitter)
	if err != nil {
		if c.Request.Context().Err() != nil {
			return
		}
		h.emitStreamError(emitter, err)
	}
}
