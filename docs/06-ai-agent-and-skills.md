# 06. AI Agent 與 Skills 系統架構設計 (Gemini BYOK)

本文件定義 **Aurelia** 的 AI 智慧助理架構，包含使用者自帶金鑰（BYOK）、Gemini Function Calling（Skills 工具集）、即時財經新聞檢索（Google Search Grounding）、一鍵分析按鈕與安全隱私護欄。

---

## 1. 設計理念：按需互動 + 模組化 Skills

- **不主動干擾**：系統不會在背景無故消耗使用者的 API 額度或推送冗長報告；AI 僅在使用者**主動提問**或**點擊「一鍵分析」按鈕**時觸發。
- **資料真實性 (No Hallucination)**：AI 不憑空猜測使用者的花費或股價，而是透過後端註冊的 **Skills（Tool Calling）** 即時查詢資料庫中的精準統計與最新市場資訊，再由 Gemini 進行綜合推理與建議。
- **BYOK (Bring Your Own Key)**：使用者於「設定 → AI 助理」填入自己的 **Google Gemini API Key**，後端透過 `GET /api/v1/settings/ai/models` 即時同步該金鑰可用的 Gemini 模型清單（並支援手動輸入 `gemini-*` 模型代碼，不鎖死版本，未來 Gemini 4.x/新世代皆可免改碼切換）。金鑰經由 `AES-256-GCM` 加密後存於資料庫，僅在發起請求時於後端記憶體短暫解密使用。

---

## 2. AI 執行架構與時序圖 (Orchestration Flow)

```mermaid
sequenceDiagram
    actor User as 使用者
    participant FE as Frontend (SSE Client)
    participant AI as Backend AI Orchestrator
    participant DB as PostgreSQL (帳務/持倉)
    participant Gemini as Google Gemini API (+ Search Grounding)

    User->>FE: 發送提問 或 點擊「一鍵分析按鈕」
    FE->>AI: POST /api/v1/ai/conversations/:id/chat (SSE)
    AI->>DB: 讀取並解密使用者 Gemini API Key
    AI->>Gemini: 送出 System Prompt + 對話歷史 + 已註冊 Skills Schema

    loop Tool Calling 循環 (最多 5 輪)
        Gemini-->>AI: 請求呼叫 Skill (例: get_expense_analytics / get_stock_portfolio)
        AI-->>FE: SSE event: tool_start ("正在讀取您的消費紀錄...")
        AI->>DB: 執行受限於 current_user_id 的唯讀查詢
        DB-->>AI: 回傳彙整後之 JSON 數據
        AI-->>FE: SSE event: tool_end
        AI->>Gemini: 回傳 Tool Execution Result
    end

    Note over AI,Gemini: 若涉及個股最新新聞/財報，啟用 Google Search Grounding 檢索即時公開資訊

    Gemini-->>AI: 串流生成最終分析與建議 (Markdown)
    AI-->>FE: SSE event: token (逐字推送至前端)
    AI->>DB: 儲存對話紀錄與 Token 消耗量
    AI-->>FE: SSE event: done
```

---

## 3. 核心 Skills（Tool Registry）定義

後端將業務查詢封裝為標準化的 **Read-Only Skills**，並以 JSON Schema 註冊給 Gemini Function Calling。所有 Skill 強制綁定當前驗證的 `user_id`，AI 無法越權存取他人資料，也無法在未經授權下修改帳目。

### Skill 1：`expense_analyzer`（花費習慣分析）
- **觸發關鍵字/情境**：使用者問「這個月花太多嗎？」、「分析我近三個月的花費習慣」、「我的餐飲費跟上個月比如何？」。
- **工具參數 Schema**：
  ```json
  {
    "name": "get_expense_analytics",
    "description": "查詢使用者指定日期區間的消費總額、各類別佔比、前 10 大標籤、前 5 筆最大支出，以及與前一期 (MoM) 的增減幅度。",
    "parameters": {
      "type": "object",
      "properties": {
        "start_date": { "type": "string", "description": "YYYY-MM-DD" },
        "end_date": { "type": "string", "description": "YYYY-MM-DD" },
        "category_name": { "type": "string", "description": "選填，篩選特定類別" },
        "tag_name": { "type": "string", "description": "選填，篩選特定標籤" }
      },
      "required": ["start_date", "end_date"]
    }
  }
  ```
- **回傳摘要**：回傳彙整後的統計 JSON（不回傳上千筆原始流水帳，節省 Token 並保護隱私）。

---

### Skill 2：`cashflow_and_debt_advisor`（收支、貸款與儲蓄率診斷）
- **觸發關鍵字/情境**：使用者問「我的車貸房貸負擔會不會太重？」、「我每月能存多少錢？」、「幫我看今年現金流健不健康」。
- **工具參數 Schema**：
  ```json
  {
    "name": "get_cashflow_overview",
    "description": "查詢指定月份區間的實領總收入（含加班與獎金調整）、固定開銷清單、貸款剩餘期數與餘額、變動花費與儲蓄率。",
    "parameters": {
      "type": "object",
      "properties": {
        "months": { "type": "integer", "description": "查詢最近幾個月 (1-12)", "default": 3 }
      }
    }
  }
  ```
- **AI 分析重點**：自動計算 **債務收入比 (DTI)**、**固定開銷佔比**、**儲蓄率**（對照 50/30/20 法則），提出具體現金流優化建議。

---

### Skill 3：`portfolio_reviewer`（股票投資組合健檢）
- **觸發關鍵字/情境**：使用者問「我的股票配置有什麼風險？」、「哪些股票虧最多？」、「幫我檢視持股與買賣建議」。
- **工具參數 Schema**：
  ```json
  {
    "name": "get_stock_portfolio",
    "description": "讀取使用者目前的台股與美股持股清單、均價、現價、未實現損益、報酬率、各檔佔比、產業分布與近期買賣歷史。",
    "parameters": {
      "type": "object",
      "properties": {
        "market": { "type": "string", "enum": ["ALL", "TW", "US"], "default": "ALL" },
        "include_recent_trades": { "type": "boolean", "default": true }
      }
    }
  }
  ```

---

### Skill 4：`stock_intel_brief`（個股新聞、財報與近況情報）
- **觸發關鍵字/情境**：使用者問「我買的台積電最近有什麼新聞？」、「NVDA 最新一季財報表現如何？」，或點擊個股頁面的 **「✨ AI 個股情報簡報」按鈕**。
- **實作機制（雙源融合）**：
  1. **內部數據**：呼叫 `get_holding_detail(symbol)` 取得使用者的持倉股數、平均成本、未實現損益與近 30 日股價漲跌幅。
  2. **外部即時情報**：在呼叫 Gemini API 時啟用 **Google Search Grounding (`google_search` tool)**（或搭配 Finnhub Company News / Financial Metrics API），讓 Gemini 即時檢索該公司的：
     - 近 14–30 天重大新聞與市場焦點
     - 最新一季財報摘要（營收、EPS、毛利率、財測 Guidance）
     - 法說會 / 產業鏈動態與潛在風險
  3. **輸出結構化簡報**：結合「外部基本面/消息面」與「使用者自身持倉成本」，產出附有**來源連結（Citations）**的完整情報簡報。

---

## 4. 一鍵分析按鈕設計 (Quick Action Presets)

除了自由對話外，系統在 UI 關鍵位置提供預置好的 **Quick Action Buttons**，點擊後由後端自動組裝最佳化 Prompt 與對應 Skill，透過 SSE 即時輸出結果：

| 所在頁面 | 按鈕名稱 | 後端觸發端點 | 執行動作 |
| :--- | :--- | :--- | :--- |
| **個股詳情頁** | `✨ AI 個股新聞與財報簡報` | `POST /ai/quick-actions/stock-brief` | 帶入該 `symbol` → 讀取持股成本 + Google Search 檢索最新新聞與財報 → 生成結構化簡報 |
| **花費分析頁** | `✨ AI 診斷本月花費習慣` | `POST /ai/quick-actions/expense-audit` | 帶入當前選擇的 `year_month` → 呼叫 `get_expense_analytics` 與 `get_cashflow_overview` → 找出超支類別與節流建議 |
| **投資組合頁** | `✨ AI 持股健檢與風險評估` | `POST /ai/quick-actions/portfolio-health` | 呼叫 `get_stock_portfolio` → 分析台/美股比例、單一持股集中度、產業風險與再平衡建議 |

---

## 5. System Prompt 規範與安全護欄 (Guardrails)

### 5.1 System Prompt 核心原則
- **語言與語氣**：預設使用繁體中文（台灣金融慣用語，如「未實現損益、均價、殖利率、儲蓄率」），語氣客觀、專業且精簡，善用 Markdown 表格與條列式呈現。
- **嚴禁捏造數字**：若 Skill 回傳無資料（例如該月尚未記帳），必須誠實告知，不可自行編造數字。
- **投資免責聲明**：凡涉及股票買賣評估、市場趨勢或投資組合建議，回覆末尾必須附註簡短提醒：「*以上分析係基於您的帳務數據與公開市場資訊整理，僅供參考，不構成任何投資買賣建議，投資前請審慎評估自身風險承受能力。*」

### 5.2 隱私最小化與成本控管
1. **去識別化 (PII Stripping)**：傳送給 Gemini API 的 Tool Output **嚴禁包含**使用者的姓名、Email、銀行帳號或信用卡號，僅傳送金額、類別、標籤與股票代號。
2. **上下文滑動視窗 (Context Window Trimming)**：單一對話僅保留最近 `10` 輪訊息傳給 LLM，避免歷史過長導致 Token 費用暴增。
3. **Token 使用量透明化**：於 AI 介面下方顯示每次對話消耗的 `Prompt Tokens / Output Tokens`，方便使用者掌握自己的 Gemini API 額度使用狀況。
4. **擴充性預留**：未來若想支援「**拍收據照片自動記帳**」，可直接複用同一組加密儲存的 Gemini API Key，利用 Gemini Multimodal 視覺能力解析收據品項、金額與日期並回填至新增花費表單。
