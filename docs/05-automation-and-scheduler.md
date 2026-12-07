# 05. 自動化排程引擎設計 (Automation & Scheduler)

本文件定義 **Aurelia** 的背景排程與自動化資料同步架構，涵蓋台股/美股收盤價抓取、匯率更新、固定開銷自動入帳與每日淨資產快照。

---

## 1. 排程總覽 (Cron Schedule Matrix)

所有排程任務皆透過 **Redis 分散式鎖 (`SETNX` + TTL)** 保證單實例執行，並設計為 **冪等（Idempotent）**，即使重跑也不會產生重複資料。

| 任務名稱 | 執行時間 (Cron) | 時區 | 觸發對象與邏輯 |
| :--- | :--- | :--- | :--- |
| `sync_tw_stock_prices` | `30 14 * * 1-5`（重試 `0 15 * * 1-5`） | `Asia/Taipei` | 抓取目前有持股或關注清單之**台股**當日收盤價 |
| `sync_us_stock_prices` | `30 17 * * 1-5`（重試 `0 18 * * 1-5`） | `America/New_York` | 抓取目前有持股或關注清單之**美股**當日收盤價（自動適應日光節約時間 DST） |
| `sync_fx_rates` | `0 16 * * 1-5` | `Asia/Taipei` | 同步 `USD/TWD`、`JPY/TWD` 等常用匯率 |
| `generate_recurring_tx` | `5 0 * * *` | `Asia/Taipei` | 每日 00:05 檢查當天扣款之固定開銷（房貸、車貸、訂閱）並自動入帳 |
| `generate_monthly_incomes` | `10 0 1 * *` | `Asia/Taipei` | 每月 1 號自動依 `income_profiles` 建立當月預設收入紀錄 |
| `snapshot_daily_net_worth` | `0 8 * * *` | `Asia/Taipei` | 每日早上 08:00（台美股收盤價皆已更新完成）計算並歸檔昨日總淨資產快照 |

---

## 2. 台/美股收盤價抓取策略 (Market Data Pipeline)

### 2.1 按需抓取 (Smart Active-Symbol Fetching)
為避免抓取全市場數千檔股票造成效能與限流問題，排程先從資料庫撈出「活躍標的」清單：
```sql
SELECT DISTINCT s.symbol, s.market
FROM stock_securities s
WHERE s.market = $1
  AND (
    -- 1. 任何使用者目前持有股數 > 0
    EXISTS (
      SELECT 1 FROM stock_transactions st
      WHERE st.symbol = s.symbol
      GROUP BY st.user_id, st.symbol
      HAVING SUM(CASE WHEN st.action IN ('BUY', 'STOCK_DIVIDEND') THEN st.shares
                      WHEN st.action = 'SELL' THEN -st.shares ELSE 0 END) > 0
    )
    -- 2. 或在使用者關注清單內
    OR EXISTS (SELECT 1 FROM stock_watchlist sw WHERE sw.symbol = s.symbol)
  );
```

### 2.2 公開資料源與降級備援 (Data Sources & Fallback)

系統採用 **Provider Pattern（介面抽象層）**，主資料源失敗時自動降級至備援資料源：

```mermaid
flowchart LR
    Job[Market Sync Worker] --> Primary{市場別}
    Primary -->|TW 台股| TW1["Primary: TWSE / TPEx Open API\n(證交所/櫃買中心官方公開資料)"]
    TW1 -->|失敗/缺漏| TW2["Fallback: Yahoo Finance v8 Chart API\n(2330.TW / 8069.TWO)"]

    Primary -->|US 美股| US1["Primary: Yahoo Finance / Finnhub API\n(免費額度 60 req/min)"]
    US1 -->|失敗/限流| US2["Fallback: Alpha Vantage / Stooq CSV"]

    TW1 & TW2 & US1 & US2 --> Upsert[(UPSERT stock_daily_prices)]
    Upsert --> Cache[更新 Redis 最新報價快取]
```

#### 資料源技術細節：
1. **台股上市 (TWSE)**：
   - 官方公開 JSON：`https://www.twse.com.tw/exchangeReport/STOCK_DAY_ALL?response=json`
   - 優點：單次 HTTP GET 即可取得當日全上市股票之開、高、低、收、成交量與漲跌價差，無須逐檔請求，極不易觸發 Rate Limit。
2. **台股上櫃 (TPEx)**：
   - 官方公開 JSON：`https://www.tpex.org.tw/openapi/v1/tpex_mainboard_daily_close_quotes`
3. **美股 (US)**：
   - **Finnhub Free Tier**（需免費 API Key，每分鐘 60 次請求，穩定且官方授權）或 **Yahoo Finance v8 API**（支援批次查詢與歷史 OHLCV）。
   - 休市日處理（僅限背景自動排程）：若排程自動執行時回傳之 `trade_date` 等於資料庫中已存在之最新日期（代表當天為國定假日休市），則略過寫入並標記任務為 `SKIPPED_HOLIDAY`。若為使用者於設定頁手動點擊同步按鈕（`forceRefresh = true`），則一律強制 Upsert 最新報價並回傳 `SUCCESS`。

---

## 3. 固定開銷與貸款自動入帳引擎

每日 `00:05` 執行 `generate_recurring_tx`：

1. **篩選今日應扣款規則**：
   - `is_active = TRUE`
   - `start_date <= TODAY` 且 (`end_date IS NULL OR end_date >= TODAY`)
   - `last_generated_month != 'YYYY-MM'`（冪等保護，確保本月未入帳過）
   - 扣款日對齊規則：`billing_day = DAY(TODAY)`，若設定為 31 號且本月僅有 28/29/30 天，則於**當月最後一天**觸發。
2. **交易寫入 (DB Transaction)**：
   - 在 `transactions` 表插入一筆 `source = 'RECURRING'`、`recurring_rule_id = rule.id` 之支出紀錄。
   - 更新 `recurring_rules.last_generated_month = 'YYYY-MM'`。
   - 若 `is_loan = TRUE`：自動將 `paid_installments + 1`，並依等額本息公式（或使用者設定）遞減 `principal_remaining`；若 `paid_installments >= total_installments`，自動將 `is_active = FALSE`（標記貸款已清償，並發送恭喜通知！）。

---

## 4. 每日資產淨值快照 (`snapshot_daily_net_worth`)

為讓儀表板能夠快速繪製「近 1 年 / 歷史淨資產成長折線圖」，每日於台股與美股收盤價皆同步完成後（例如台灣時間每日 08:00）執行快照計算：

1. **現金與銀行帳戶總額 (`cash_total`)**：
   - `initial_balance + SUM(INCOME) - SUM(EXPENSE)`（依當日匯率換算為使用者 `base_currency`）。
2. **股票總市值 (`stock_market_value`) & 總投入成本 (`stock_cost_basis`)**：
   - 讀取各檔持股股數 × `stock_daily_prices` 最新收盤價，美股依 `fx_rates` 最新匯率換算。
3. **負債總額 (`liabilities_total`)**：
   - 加總所有 `recurring_rules` 中 `is_loan = TRUE AND is_active = TRUE` 之 `principal_remaining`。
4. **總淨資產 (`net_worth`)**：
   - `net_worth = cash_total + stock_market_value - liabilities_total`
   - 寫入 `net_worth_snapshots`（`ON CONFLICT (user_id, snapshot_date) DO UPDATE`）。

---

## 5. 錯誤處理與監控 (Resilience & Observability)

- **指數退避重試 (Exponential Backoff)**：外部股市 API 逾時或回傳 `429/5xx` 時，自動重試 3 次（間隔 1m → 5m → 15m）。
- **排程執行紀錄表 (`job_runs`)**：記錄每次排程的開始/結束時間、成功筆數、失敗代號與錯誤訊息，並於系統設定頁以使用者友善的中文任務名稱與語意狀態徽章（執行成功／休市略過／執行中／執行失敗）呈現。
- **資料過期提示 (Stale Data Indicator)**：若某檔股票超過 3 個交易日未更新成功，前端持倉列表會顯示黃色警示徽章（如「報價更新於 3 天前」），確保使用者不會誤判損益。
