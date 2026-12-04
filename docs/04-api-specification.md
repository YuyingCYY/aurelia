# 04. API 規格設計 (RESTful API & SSE Specification)

本文件定義 **Aurelia** 後端對外提供之 HTTP API 規範。所有端點皆以 `/api/v1` 為前綴，採用 JSON 格式傳輸（AI 對話串流採用 `text/event-stream`）。

---

## 1. 通用設計規範 (Conventions)

### 1.1 驗證標頭
- 除 `/auth/login`、`/auth/register`、`/auth/refresh` 外，所有 API 皆需驗證。
- Access Token 透過 `Authorization: Bearer <access_token>` 傳遞（或由 Next.js BFF 轉發 HttpOnly Cookie）。
- Refresh Token 僅透過 `HttpOnly; Secure; SameSite=Strict` Cookie 傳遞。

### 1.2 統一回應格式 (Response Envelope)

**成功回應 (`2xx`)：**
```json
{
  "success": true,
  "data": { ... },
  "meta": {
    "page": 1,
    "page_size": 20,
    "total": 145
  }
}
```

**錯誤回應 (`4xx / 5xx`)：**
```json
{
  "success": false,
  "error": {
    "code": "INVALID_DATE_RANGE",
    "message": "start_date 不能晚於 end_date",
    "details": []
  }
}
```

> [!NOTE]
> **金額欄位序列化規範**：API JSON 中的所有金額與股數建議以**字串（String，如 `"12500.50"`）**傳遞，避免 JavaScript IEEE-754 浮點數精度遺失。

---

## 2. 認證與安全 API (`/api/v1/auth`, `/api/v1/settings`)

| Method | Endpoint | 說明 |
| :--- | :--- | :--- |
| `POST` | `/auth/register` | 註冊帳號（可透過設定關閉公開註冊） |
| `POST` | `/auth/login` | Email + 密碼登入（若啟用 2FA，回傳 `requires_2fa: true` 與暫時 `challenge_token`） |
| `POST` | `/auth/login/2fa` | 提交 6 碼 TOTP 完成登入並簽發 Token |
| `POST` | `/auth/refresh` | 使用 HttpOnly Cookie 換發新 Access Token（同時旋轉 Refresh Token） |
| `POST` | `/auth/logout` | 撤銷當前 Refresh Token |
| `GET` | `/auth/sessions` | 列出所有活躍登入裝置 |
| `DELETE` | `/auth/sessions/:id` | 強制登出指定裝置 |
| `POST` | `/auth/2fa/setup` | 產生 TOTP Secret 與 QR Code URI |
| `POST` | `/auth/2fa/verify` | 驗證並正式啟用 2FA，回傳備用救援碼 |
| `PUT` | `/settings/ai-key` | 設定或更新 Gemini API Key（後端先 Ping 驗證有效後再 AES-256-GCM 加密儲存） |
| `DELETE` | `/settings/ai-key` | 移除已儲存的 Gemini API Key |

---

## 3. 每日花費與分析 API (`/api/v1/transactions`, `/api/v1/analytics`)

### 3.1 花費 CRUD 與多維度篩選

| Method | Endpoint | 說明 |
| :--- | :--- | :--- |
| `GET` | `/transactions` | 查詢交易列表（支援年月、區間、類別、標籤、關鍵字、分頁） |
| `POST` | `/transactions` | 新增一筆花費/收入/轉帳 |
| `GET` | `/transactions/:id` | 取得單筆交易詳情 |
| `PATCH` | `/transactions/:id` | 更新交易內容與標籤 |
| `DELETE` | `/transactions/:id` | 刪除交易 |
| `GET` | `/categories` | 取得系統預設 + 使用者自訂類別 |
| `POST` | `/categories` | 新增自訂類別 |
| `GET` | `/tags` | 取得使用者的所有標籤（含使用次數） |
| `POST` | `/tags` | 建立新標籤 |

**查詢參數設計 (`GET /api/v1/transactions`)：**
- `year_month=2026-11`（快速年月查詢，與 `start_date`/`end_date` 擇一）
- `start_date=2026-11-01&end_date=2026-11-30`（自訂區間查詢）
- `type=EXPENSE`（可選：`EXPENSE`, `INCOME`, `TRANSFER`）
- `category_ids=uuid1,uuid2`（多選類別）
- `tag_ids=uuid1,uuid2&tag_mode=AND`（支援 `AND` / `OR` 標籤組合）
- `q=星巴克`（備註模糊搜尋）
- `sort=tx_date:desc`

**新增花費請求範例 (`POST /api/v1/transactions`)：**
```json
{
  "type": "EXPENSE",
  "amount": "320.00",
  "currency": "TWD",
  "category_id": "cat-food-uuid",
  "account_id": "acc-card-uuid",
  "tx_date": "2026-12-04",
  "tag_ids": ["tag-coffee-uuid", "tag-work-uuid"],
  "note": "下午與團隊開會咖啡"
}
```

### 3.2 圖表與花費統計 API

| Method | Endpoint | 說明 |
| :--- | :--- | :--- |
| `GET` | `/analytics/expenses/summary` | 取得指定區間（支援 `year_month` 或 `start_date`/`end_date`）總花費、日均花費、與上期比較 (MoM%) |
| `GET` | `/analytics/expenses/by-category` | 各類別花費總額與佔比（供圓餅圖/環圈圖使用） |
| `GET` | `/analytics/expenses/by-tag` | 各標籤花費統計排行 |
| `GET` | `/analytics/expenses/trend` | 依時間粒度（`granularity=day\|week\|month`）回傳花費趨勢序列（供折線/長條圖使用） |

---

## 4. 固定開銷與收入管理 API (`/api/v1/recurring`, `/api/v1/incomes`)

| Method | Endpoint | 說明 |
| :--- | :--- | :--- |
| `GET` | `/recurring-rules` | 列出所有固定開銷/貸款/訂閱規則（含貸款剩餘期數計算） |
| `POST` | `/recurring-rules` | 新增固定開銷規則（如車貸 60 期、每月 15 日扣款） |
| `PATCH` | `/recurring-rules/:id` | 更新固定開銷（支援僅套用至未來月份） |
| `DELETE` | `/recurring-rules/:id` | 停用或刪除規則 |
| `GET` | `/income-profiles` | 列出固定收入設定（月薪制 / 年薪制） |
| `POST` | `/income-profiles` | 建立薪資基準設定 |
| `GET` | `/monthly-incomes?year_month=2026-12` | 取得指定月份的實際收入紀錄（若尚無紀錄，自動依 Profile 預填） |
| `PUT` | `/monthly-incomes/:year_month` | **覆寫當月實際收入**（記錄加班費、請假扣薪、獎金等加減項） |
| `GET` | `/cashflow/summary?year_month=2026-12` | 取得當月現金流總覽（實領收入、固定開銷、變動花費、淨儲蓄、儲蓄率） |

**覆寫當月收入請求範例 (`PUT /api/v1/monthly-incomes/2026-12`)：**
```json
{
  "income_profile_id": "prof-salary-uuid",
  "actual_amount": "67100.00",
  "adjustments": [
    { "label": "平日加班費 (12hr)", "amount": "4200.00" },
    { "label": "事假扣薪 (1天)", "amount": "-2100.00" }
  ],
  "note": "12月專案趕工加班"
}
```

---

## 5. 股票投資組合與市場資料 API (`/api/v1/stocks`)

| Method | Endpoint | 說明 |
| :--- | :--- | :--- |
| `GET` | `/stocks/search?q=2330&market=TW` | 搜尋台/美股代號與公司名稱（供前端新增交易自動補全） |
| `GET` | `/stocks/portfolio` | 取得投資組合總覽（總成本、總市值、總未實現損益、報酬率、當日漲跌、各檔持股明細） |
| `GET` | `/stocks/holdings/:symbol` | 取得單一持股詳情（平均成本、損益、歷史價格走勢、買賣歷史） |
| `GET` | `/stocks/transactions` | 查詢所有股票交易歷史（支援依 `symbol`、`action`、日期區間篩選） |
| `POST` | `/stocks/transactions` | 新增買入 / 賣出 / 配息紀錄（自動更新持倉與已實現損益） |
| `PATCH` | `/stocks/transactions/:id` | 修改股票交易紀錄 |
| `DELETE` | `/stocks/transactions/:id` | 刪除交易紀錄 |
| `GET` | `/stocks/prices/:symbol?range=6m` | 取得該股票歷史收盤價序列（支援 `1m`, `3m`, `6m`, `1y`, `ytd`, `all`） |
| `POST` | `/stocks/prices/refresh` | 手動觸發更新個人持股最新報價（具 5 分鐘冷卻限流） |
| `GET` | `/dashboard/net-worth?range=1y` | 取得總淨資產（現金 + 股票市值 - 貸款負債）與歷史成長曲線 |

**投資組合回應範例 (`GET /api/v1/stocks/portfolio`)：**
```json
{
  "success": true,
  "data": {
    "base_currency": "TWD",
    "usd_twd_rate": "32.4500",
    "total_cost_basis": "1250000.00",
    "total_market_value": "1520400.00",
    "total_unrealized_pnl": "270400.00",
    "total_return_percent": "21.63",
    "daily_change_amount": "14200.00",
    "daily_change_percent": "0.94",
    "holdings": [
      {
        "symbol": "2330.TW",
        "market": "TW",
        "name": "台積電",
        "currency": "TWD",
        "shares": "500.000000",
        "avg_cost": "820.00",
        "latest_close": "1065.00",
        "daily_change_percent": "1.43",
        "market_value": "532500.00",
        "unrealized_pnl": "122500.00",
        "return_percent": "29.88",
        "price_updated_at": "2026-12-04T06:31:00Z"
      },
      {
        "symbol": "NVDA",
        "market": "US",
        "name": "NVIDIA Corporation",
        "currency": "USD",
        "shares": "120.500000",
        "avg_cost": "115.20",
        "latest_close": "142.80",
        "daily_change_percent": "2.15",
        "market_value_native": "17207.40",
        "market_value_base": "558380.13",
        "unrealized_pnl_native": "3325.80",
        "return_percent": "23.96",
        "price_updated_at": "2026-12-04T21:32:00Z"
      }
    ]
  }
}
```

---

## 6. AI Agent 與一鍵分析 API (`/api/v1/ai`)

| Method | Endpoint | 說明 |
| :--- | :--- | :--- |
| `GET` | `/ai/conversations` | 取得歷史對話列表 |
| `POST` | `/ai/conversations` | 建立新對話 |
| `GET` | `/ai/conversations/:id/messages` | 取得對話歷史訊息 |
| `DELETE` | `/ai/conversations/:id` | 刪除對話紀錄 |
| `POST` | `/ai/conversations/:id/chat` | 發送訊息給 AI Agent，回應 **`text/event-stream` (SSE)** 串流 |
| `POST` | `/ai/quick-actions/stock-brief` | **一鍵按鈕**：生成指定持股之新聞、財報、近況與持倉分析簡報（支援 SSE） |
| `POST` | `/ai/quick-actions/expense-audit` | **一鍵按鈕**：針對指定月份產出花費習慣診斷與節流建議（支援 SSE） |
| `POST` | `/ai/quick-actions/portfolio-health` | **一鍵按鈕**：產出全投資組合風險與配置健檢報告（支援 SSE） |

**SSE 串流事件格式 (`POST /api/v1/ai/conversations/:id/chat`)：**
```text
event: tool_start
data: {"tool": "get_expense_analytics", "label": "正在讀取近 3 個月花費統計..."}

event: tool_end
data: {"tool": "get_expense_analytics", "status": "ok"}

event: token
data: {"text": "根據您近三個月的消費紀錄，餐飲類別佔總支出 38%..."}

event: done
data: {"message_id": "msg-uuid", "token_usage": {"prompt": 840, "output": 512}}
```
