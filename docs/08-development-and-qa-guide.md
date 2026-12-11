# 08. 開發執行指南、測試完整性清單與 Git 協作規範 (Development, QA & Git Workflow Guide)

本文件為 **Aurelia** 的工程落地總指南，銜接 `01`～`07` 系統設計文件，明確定義：
1. **Git 分支策略、適時推發節奏與 PR 規範（GitHub Flow）**
2. **分階段（Phase 0–4）PR 級距的開發 TODO 清單（含額外建議功能落點規劃）**
3. **四層測試金字塔與完整性檢查清單（單元、邊緣、整合、前端與 E2E）**
4. **CI 品質關卡與 Definition of Done (DoD)**

> [!IMPORTANT]
> **目標讀者**：所有接手本專案的後端工程師、前端工程師與 **AI Coding Agents**。  
> 任何功能開發、重構或修補在推送與合併前，皆須遵守本文件之分支紀律與測試驗收標準。

---

## 1. 核心工程紅線 (Non-Negotiable Engineering Rules)

開發過程中以下五條紅線**絕對不可妥協**，任何違反皆應在 PR 審查階段退回：

1. **金融精度零浮點誤差**：所有金額、股數、單價、匯率在後端一律使用 `shopspring/decimal`，資料庫使用 `NUMERIC(18,4)` / `NUMERIC(18,6)`，API JSON 傳輸使用字串（如 `"1250.50"`），嚴禁 `float32` / `float64` 參與帳務運算。
2. **強制租戶隔離 (Tenant Isolation)**：所有業務表查詢與寫入皆必須由後端 Auth Middleware 注入 `current_user_id` 並帶入 `WHERE user_id = $1`，絕不信任前端傳入的 `user_id`。
3. **敏感金鑰零明文落地**：使用者密碼強制 `Argon2id`；Gemini API Key 強制 `AES-256-GCM` 加密後存庫，Log 與 API 回應一律遮罩，且傳送給 LLM 的 Tool Output 嚴禁夾帶 PII。
4. **背景排程絕對冪等 (Idempotency)**：所有 Asynq 排程必須搭配 Redis 分散式鎖與資料庫唯一約束／狀態標記，重複觸發 N 次結果必須完全一致。
5. **小步快跑、有測才推**：嚴禁把整個 Phase 塞進單一巨型 Commit 或 PR；每個切片完成實作與對應測試後，應即時推送分支並開立 PR 合併回 `main`。

---

## 2. Git 工作流、分支策略與 PR 推發規範

本專案採用適合個人／小團隊與 AI Agent 協作的 **GitHub Flow**，`main` 分支永遠保持**可編譯、測試全綠、可部署**狀態。

### 2.1 開發與推發流程圖

```mermaid
flowchart LR
    Main[(main 保護分支)] -->|1. git checkout -b feat/xxx| Branch[短生命週期功能分支]
    Branch -->|2. 小步開發 + 撰寫測試| LocalCheck[本地跑 Lint / Unit / Integration]
    LocalCheck -->|3. 適時 Commit & Push| Remote[origin/feat/xxx]
    Remote -->|4. 開立 PR 套用模板| CI[GitHub Actions CI 全綠]
    CI -->|5. 自我審查 / AI Review| Merge[Squash & Merge 回 main]
    Merge -->|6. 刪除遠端與本地分支| Main
    Main -->|7. Phase 完成時打 Tag| Release[v0.1.0-phase1 / v0.2.0-phase2 / v1.0.0 / v1.1.0]
```

### 2.2 分支命名規範

| 分支前綴 | 用途 | 範例 |
| :--- | :--- | :--- |
| `feat/<slice>` | 新功能切片（對應下方 TODO 切片） | `feat/auth-jwt-2fa`、`feat/daily-expenses-crud` |
| `fix/<issue>` | Bug 修復或邊緣問題修補 | `fix/leap-year-recurring-date` |
| `test/<scope>` | 單獨補齊測試案例或 E2E 腳本 | `test/portfolio-avg-cost-edge-cases` |
| `refactor/<scope>` | 不改變外部行為的結構重構 | `refactor/market-provider-fallback` |
| `chore/<task>` | 建置工具、Docker、CI、依賴升級 | `chore/infra-docker-compose` |
| `docs/<topic>` | 系統設計文件、README、API 文件更新 | `docs/add-development-qa-guide` |

> [!TIP]
> **分支保護建議設定（GitHub Settings → Branches → `main`）**：
> - 勾選 **Require a pull request before merging**（避免誤推到 `main`）
> - 勾選 **Require status checks to pass before merging**（綁定 CI checks）
> - 合併方式預設僅開啟 **Squash and merge**，並勾選 **Automatically delete head branches**。

### 2.3 Commit Message 規範 (Conventional Commits)

格式：`<type>(<scope>): <concise description>`

- **Type**：`feat`、`fix`、`test`、`refactor`、`chore`、`docs`、`perf`、`ci`
- **Scope**：`infra`、`db`、`auth`、`ledger`、`cashflow`、`portfolio`、`scheduler`、`ai`、`web`、`e2e`
- **範例**：
  - `feat(auth): implement refresh token rotation and reuse detection`
  - `test(portfolio): add weighted average cost and full-exit edge cases`
  - `fix(scheduler): align 31st billing day to last day of February`
  - `chore(ci): add golangci-lint and vitest checks to GitHub Actions`

### 2.4 適時 Commit 與 Push 的節奏紀律

為避免進度遺失、Diff 過大難以 Review 或 AI Agent 上下文失控，請嚴格遵守以下推發節奏：

1. **何時該本地 `git commit`？**
   - 每完成一個**可編譯的邏輯小單位**就 commit（例如：先 commit DB migration + `sqlc` 生成檔 → 再 commit Service + Unit Tests → 再 commit HTTP Handler + Integration Tests → 再 commit Frontend UI）。
   - 單次 commit 盡量控制在 **200–400 行有效變更內**（不含自動生成的 `sqlc` / OpenAPI / lockfile）。
2. **何時該 `git push` 到遠端分支？**
   - 每個工作時段結束前、或完成 2–3 個本地 commit 時，立即 `git push -u origin <branch>` 做雲端備份並觸發 CI 早篩。
   - **禁止**累積超過 1 天或超過 1 個功能切片未推送。
3. **何時該開 PR 並合併？**
   - 每完成下方「分階段 TODO 清單」中的**一個 PR 切片**，且該切片對應的測試全數通過時，立即開立 PR（自動帶入 `.github/pull_request_template.md`）。
   - PR 合併一律使用 **Squash & Merge**，保持 `main` 的歷史線性且每個 commit 對應一個完整可回滾的功能切片。
4. **何時打 Release Tag？**
   - 每個 Phase 全部 PR 合併、整合/E2E 驗收通過後，於 `main` 上打 annotated tag 並推送：
     - Phase 0 完成：`git tag -a v0.0.1-scaffold -m "Phase 0: Infra, scaffold & CI"`
     - Phase 1 完成：`git tag -a v0.1.0-phase1 -m "Phase 1: Core MVP (Auth, Ledger, Transfers, Cashflow)"`
     - Phase 2 完成：`git tag -a v0.2.0-phase2 -m "Phase 2: Stocks, Schedulers, Multi-Currency & Net Worth"`
     - Phase 3 完成：`git tag -a v1.0.0 -m "Phase 3: AI Agent BYOK & Skills"`
     - Phase 4 完成：`git tag -a v1.1.0 -m "Phase 4: Export/Import, Financial Goals, Receipt OCR & Alerts"`

---

## 3. 分階段開發 TODO 清單 (Phased PR-Sized Roadmap)

每個切片皆設計為**單一 PR 大小**，可直接照表建立分支、完成前後端與測試、開 PR 合併，逐一推進。

### 額外建議功能（`docs/02` 第 6 節）之階段落點總覽

| 建議功能 | 安排階段與 PR | 安排理由 |
| :--- | :--- | :--- |
| **多帳戶管理與轉帳** | **Phase 1**（PR 1.2 + PR 1.3） | `accounts` 與 `transactions.type = 'TRANSFER'` 屬於核心帳務底座，越早納入越能確保帳戶餘額與統計不重複計算，避免事後重構 |
| **多幣別自動換算** | **Phase 2**（PR 2.2 + PR 2.4） | 依賴每日匯率排程 `sync_fx_rates` 與美股持倉換算，與 Phase 2 排程引擎一起落地最自然 |
| **總淨資產儀表板** | **Phase 2**（PR 2.4） | 需整合現金帳戶、股票市值與貸款負債三方資料，作為 Phase 2 收尾里程碑 |
| **預算控制與超支預警** | **Phase 2**（PR 2.4 站內預警）＋ **Phase 4**（PR 4.4 外部推播） | 站內 80%/100% 預算警示開發成本低且實用，先於 Phase 2 上線；Telegram/Discord/Email 外部通知延伸至 Phase 4 |
| **資料匯出與帳單匯入 (CSV/Excel)** | **Phase 4**（PR 4.1） | 需同時涵蓋帳務與股票交易格式，等 Phase 1–2 Schema 穩定後一次實作最省返工 |
| **現金流與財務目標追蹤** | **Phase 4**（PR 4.2） | 需仰賴完整的收支、淨資產與儲蓄率基礎，於 Phase 4 可直接連動 AI 現金流顧問 Skill |
| **拍收據／發票照片自動記帳 & 台灣載具** | **Phase 4**（PR 4.3 + PR 4.4 選配） | 直接複用 Phase 3 已建置之 BYOK Gemini API Key（Multimodal 視覺辨識），不增加額外架構負擔 |

---

### Phase 0：基礎設施、專案骨架與 CI 地基（目標 Tag：`v0.0.1-scaffold`）

#### PR 0.1 — 開發環境與容器編排 ✅
- **建議分支**：`chore/infra-docker-compose`
- **實作項目**：
  - [x] 建立 `docker-compose.yml`（`postgres:16-alpine`、`redis:7-alpine`、`caddy:2-alpine`、`backend`、`frontend`），套用 [01-architecture-and-tech-stack.md](./01-architecture-and-tech-stack.md) 的 1GB RAM 記憶體參數
  - [x] 建立 `.env.example`（列出 `DATABASE_URL`、`REDIS_URL`、`JWT_SECRET`、`MASTER_ENCRYPTION_KEY` 等，不含真實密鑰）與 `.gitignore`
  - [x] 建立 `Caddyfile`（實作同源分流：`/api/*` → Backend，其餘 → Frontend）
  - [x] 建立根目錄 `Makefile`（封裝 `make up`、`make migrate-up`、`make sqlc`、`make test-be`、`make test-fe`、`make lint`）
- **必過驗證**：`docker compose up -d postgres redis` 健康檢查通過；`Makefile` 基礎指令可執行
- **Git 檢查點**：Commit → Push → 開 PR 並 Squash Merge 至 `main`

#### PR 0.2 — Go 後端骨架、DB Migration 與 `sqlc` 管線 ✅
- **建議分支**：`chore/backend-scaffold-db`
- **實作項目**：
  - [x] 初始化 `backend/` 目錄結構（依 `01` 文件：`cmd/server`、`internal/config`、`internal/platform`、`internal/middleware`、`internal/db`、`internal/modules`、`internal/worker`）
  - [x] 撰寫初始 SQL Migration（依 [03-database-schema.md](./03-database-schema.md) 建立全套資料表、索引、約束與 `down` migration）
  - [x] 設定 `sqlc.yaml`（`shopspring/decimal` 型別映射）並確認 `sqlc generate` 正常產碼
  - [x] 實作基礎設施層：`pgxpool`、Redis Client、AES-256-GCM 加解密工具、結構化 Logger（`slog`）、統一 API Response Envelope 與錯誤碼（依 [04-api-specification.md](./04-api-specification.md)）
  - [x] 實作 `GET /api/v1/health`（檢查 DB + Redis 連通性）
- **必過驗證**：Migration up → down → up 往復測試通過；AES-GCM 與 Response Envelope Unit Tests 通過
- **Git 檢查點**：Push → 開 PR → Squash Merge

#### PR 0.3 — Next.js 前端骨架、OpenAPI 型別同步與 GitHub Actions CI ✅
- **建議分支**：`chore/frontend-scaffold-ci`
- **實作項目**：
  - [x] 初始化 `frontend/`（Next.js 15 App Router、TypeScript strict、Tailwind CSS v4、shadcn/ui、TanStack Query、Zod、`output: 'standalone'`）
  - [x] 設定 OpenAPI 規格檔與 `openapi-typescript` 自動產出腳本，建立共用 API Client（含 `credentials: 'include'`）
  - [x] 建立基礎 Layout（Desktop Sidebar + Mobile Bottom Tab + Privacy Blur Context）
  - [x] 建立 `.github/workflows/ci.yml`（自動執行 Go lint/test、Frontend typecheck/lint/test）
- **必過驗證**：`pnpm typecheck && pnpm lint && pnpm build` 通過；GitHub Actions CI 在 PR 上顯示全綠
- **Phase 0 收尾檢查點**：PR 合併後於 `main` 打 Tag `v0.0.1-scaffold` 並推送 ✅

---

### Phase 1：Core MVP — 安全底座與個人帳務（目標 Tag：`v0.1.0-phase1`）

#### PR 1.1 — 帳號驗證、JWT Rotation、2FA (TOTP) 與稽核日誌 ✅
- **建議分支**：`feat/auth-jwt-2fa`
- **實作項目**：
  - [x] 後端：`Argon2id` 密碼雜湊、`/api/v1/auth/register`、`/login`、`/refresh`（HttpOnly Cookie + Token Rotation + Reuse Detection）、`/logout`
  - [x] 後端：RFC 6238 TOTP 2FA（`/2fa/setup`、`/2fa/verify`、`/2fa/disable`、一次性 Recovery Codes）
  - [x] 後端：Auth & Tenant Isolation Middleware、Redis 登入 Rate Limiting（5 分鐘 10 次）、`audit_logs` 寫入
  - [x] 前端：登入 / 註冊 / 2FA 驗證頁、安全設定頁（QR Code 綁定與救援碼顯示）、Token 過期自動靜默刷新攔截器
- **必過驗證**：Auth 單元測試、2FA / 重放攻擊 / Rate Limit / IDOR 邊緣測試、Auth API 整合測試全綠
- **Git 檢查點**：Push → PR → CI 全綠 → Squash Merge

#### PR 1.2 — 多帳戶、類別與標籤管理 ✅
- **建議分支**：`feat/accounts-categories-tags`
- **實作項目**：
  - [x] 後端：`accounts`（區分 `CASH`、`BANK`、`CREDIT_CARD`、`BROKERAGE`、`LOAN`）、`categories`、`tags` CRUD API，註冊新帳號時自動初始化預設類別（餐飲、交通、娛樂等）與預設帳戶
  - [x] 前端：帳戶管理頁（含即時帳戶餘額顯示）、類別管理設定頁、標籤選擇與快速新建元件
- **必過驗證**：跨使用者 IDOR 測試、軟刪除／有關聯交易時刪除防護測試
- **Git 檢查點**：Push → PR → Squash Merge

#### PR 1.3 — 每日花費 CRUD、帳戶間轉帳與快速記帳 UI ✅
- **建議分支**：`feat/daily-expenses-crud`
- **實作項目**：
  - [x] 後端：`/api/v1/transactions` CRUD（含多標籤關聯、年月／自訂起訖日／類別／標籤／關鍵字篩選、分頁、總計彙整）
  - [x] 後端：**帳戶間轉帳 (`type = 'TRANSFER'`)**（如銀行活存轉交割戶、繳信用卡費）：以 DB Transaction 原子更新轉出／轉入帳戶餘額，且**嚴格排除於花費與收入統計外**避免重複計算
  - [x] 前端：`/expenses` 頁面、Desktop 表格＋快速新增彈窗（支援支出／收入／轉帳分頁）、Mobile PWA 底部 `+` 記帳表單、快捷鍵 `P` 隱私模糊金額模式
- **必過驗證**：金額精度（`NUMERIC(18,4)`）、轉帳不計入花費與雙邊餘額一致、複合篩選、分頁邊界與整合測試通過
- **Git 檢查點**：Push → PR → Squash Merge

#### PR 1.4 — 多維度花費統計與視覺化圖表 ✅
- **建議分支**：`feat/expense-analytics-charts`
- **實作項目**：
  - [x] 後端：`/api/v1/analytics/expenses`（依類別佔比、依標籤排行、每日/每月趨勢、與前一期 MoM 比較）
  - [x] 前端：整合 Apache ECharts（圓餅圖、折線趨勢圖、月度長條圖）、時間維度切換器（本月／上月／近 3 個月／年度／自訂區間）
- **必過驗證**：空資料月份、零支出、跨年區間統計邊緣測試通過
- **Git 檢查點**：Push → PR → Squash Merge

#### PR 1.5 — 固定開銷、貸款追蹤與彈性收入管理 ✅
- **建議分支**：`feat/recurring-and-income`
- **實作項目**：
  - [x] 後端：`/api/v1/recurring` CRUD（支援貸款總期數、已繳期數、剩餘本金與利率）、`/api/v1/incomes/profile` 與 `/api/v1/incomes/monthly`（當月實領覆寫與獎金／加班費加項）
  - [x] 前端：`/cashflow` 頁面（固定開銷清單、貸款還款進度條、當月實領薪資微調介面）
- **必過驗證**：貸款計算與當月收入覆寫單元／整合測試通過
- **Phase 1 收尾檢查點**：PR 合併後於 `main` 打 Tag `v0.1.0-phase1` 並推送

---

### Phase 2：Automation & Wealth — 台美股與自動化引擎（目標 Tag：`v0.2.0-phase2`）

#### PR 2.1 — 台/美股交易 CRUD 與持倉損益計算 ✅
- **建議分支**：`feat/stock-portfolio-crud`
- **實作項目**：
  - [x] 後端：`stock_securities`、`stock_transactions`（`BUY`、`SELL`、`CASH_DIVIDEND`、`STOCK_DIVIDEND`）CRUD、加權平均成本法引擎（計算持股數、均價、總成本、已實現損益、未實現損益、報酬率）、關注清單 `stock_watchlist`
  - [x] 前端：`/stocks` 投資組合總覽頁（台/美股分頁與合併視角）、`/stocks/[symbol]` 個股詳情與交易紀錄頁
- **必過驗證**：均價計算、多次買賣、部分賣出、全數出清後再買進、超賣防呆、股票股利攤薄成本等邊緣測試全綠
- **Git 檢查點**：Push → PR → Squash Merge

#### PR 2.2 — Asynq 排程引擎、台美股收盤價與匯率同步 ✅
- **建議分支**：`feat/market-data-fx-scheduler`
- **實作項目**：
  - [x] 後端：整合 Asynq Worker + Cron 排程、Redis 分散式鎖、`job_runs` 執行紀錄表
  - [x] 後端：Market Data Provider 介面與實作（TWSE/TPEx Primary → Yahoo v8 Fallback；Yahoo/Finnhub Primary → Alpha Vantage/Stooq Fallback）
  - [x] 後端：實作按需活躍標的查詢、`sync_tw_stock_prices`、`sync_us_stock_prices`（含 DST 時區）、`sync_fx_rates`、休市日 `SKIPPED_HOLIDAY` 處理與指數退避重試
  - [x] 前端：系統設定頁顯示最近排程同步狀態、持倉列表超過 3 個交易日未更新顯示 Stale Data 黃色警示徽章
- **必過驗證**：Mock 外部 API 成功/逾時/429/休市/Fallback 降級測試、Redis 鎖與冪等整合測試全綠
- **Git 檢查點**：Push → PR → Squash Merge

#### PR 2.3 — 固定開銷與每月收入自動入帳排程 ✅
- **建議分支**：`feat/recurring-income-scheduler`
- **實作項目**：
  - [x] 後端：實作 `generate_recurring_tx`（每日 00:05 `Asia/Taipei`）與 `generate_monthly_incomes`（每月 1 號 00:10）
  - [x] 後端：實作月底扣款對齊（31 號於 2/4/6/9/11 月自動對齊當月最後一天）、DB Transaction 原子更新 `last_generated_month`、貸款期數遞減與清償自動關閉規則
- **必過驗證**：閏年 2/29、平年 2/28、重複執行不重複入帳、最後一期清償自動停用邊緣與整合測試全綠
- **Git 檢查點**：Push → PR → Squash Merge

#### PR 2.4 — 每日淨資產快照、總淨資產儀表板與預算預警 ✅
- **建議分支**：`feat/net-worth-dashboard-budgets`
- **實作項目**：
  - [x] 後端：實作 `snapshot_daily_net_worth`（每日 08:00 `Asia/Taipei`，`ON CONFLICT DO UPDATE`）、多幣別依最新 `fx_rates` 換算、`/api/v1/budgets` 預算設定與超支/80% 預警計算
  - [x] 前端：總淨資產首頁 Dashboard（總淨資產卡片、現金／股票／負債構成、歷史淨資產折線圖、預算警示橫幅）
- **必過驗證**：多幣別匯率換算精度測試、負債扣除計算、預算門檻測試 + **Phase 2 Playwright E2E 驗收通過**
- **Phase 2 收尾檢查點**：PR 合併後於 `main` 打 Tag `v0.2.0-phase2` 並推送

---

### Phase 3：AI Agent & Insights — Gemini BYOK 與 Skills（目標 Tag：`v1.0.0`）

#### PR 3.1 — Gemini BYOK 金鑰安全管理與設定介面 ✅
- **建議分支**：`feat/ai-byok-settings`
- **實作項目**：
  - [x] 後端：`/api/v1/settings/ai`（AES-256-GCM 加密儲存 Gemini API Key、遮罩回傳、支援刪除金鑰、模型選擇 `gemini-2.5-pro` / `gemini-2.5-flash`、連通性驗證端點）
  - [x] 前端：「設定 → AI 助理」頁面（金鑰輸入、遮罩顯示、測試連線按鈕、模型切換）
- **必過驗證**：金鑰密文儲存驗證（DB 不出現明文）、遮罩格式測試、無效金鑰錯誤處理測試
- **Git 檢查點**：Push → PR → Squash Merge

#### PR 3.2 — AI Orchestrator、SSE 串流與對話抽屜 UI ✅
- **建議分支**：`feat/ai-chat-sse-orchestrator`
- **實作項目**：
  - [x] 後端：定義薄層 `LLMProvider` Interface 與官方 `google.golang.org/genai` 實作、Tool Calling 循環（上限 5 輪）、上下文滑動視窗（保留近 10 輪）、Token 消耗紀錄、Redis AI 端點 Rate Limiting
  - [x] 後端：`ai_conversations` / `ai_messages` CRUD 與 `POST /api/v1/ai/conversations/:id/chat` SSE 串流（`tool_start`、`tool_end`、`token`、`done`、`error`）
  - [x] 前端：全域混合式 AI Copilot 抽屜（支援 SSE 逐字渲染、Tool 執行中狀態提示、Markdown 表格渲染、Token 用量顯示、中斷請求 AbortController）
- **必過驗證**：Mock `LLMProvider` 測試 5 輪上限防呆、SSE 客戶端斷線資源釋放、10 輪上下文裁切與整合測試全綠
- **Git 檢查點**：Push → PR → Squash Merge

#### PR 3.3 — 三大帳務與投資唯讀 Skills + PII 去識別化 ✅
- **建議分支**：`feat/ai-core-skills`
- **實作項目**：
  - [x] 後端：實作並註冊 `expense_analyzer` (`get_expense_analytics`)、`cashflow_and_debt_advisor` (`get_cashflow_overview`)、`portfolio_reviewer` (`get_stock_portfolio`)
  - [x] 後端：實作統一 PII Stripping 層與嚴格 Read-Only 查詢驗證，確保傳入 Gemini 的 JSON 不含姓名、Email、銀行帳號或卡號
- **必過驗證**：各 Skill 輸出 Schema 驗證、無資料時不捏造數字驗證、PII 洩漏掃描斷言測試全綠
- **Git 檢查點**：Push → PR → Squash Merge

#### PR 3.4 — 個股新聞財報情報 Skill 與一鍵分析按鈕 (Quick Actions) ✅
- **建議分支**：`feat/ai-stock-intel-quick-actions`
- **實作項目**：
  - [x] 後端：實作 `stock_intel_brief`（結合 `get_holding_detail` + Gemini Google Search Grounding + Citations 來源連結）
  - [x] 後端：實作三個 Quick Action 端點（`/ai/quick-actions/stock-brief`、`/expense-audit`、`/portfolio-health`）與 System Prompt 投資免責聲明護欄
  - [x] 前端：在個股詳情頁、花費分析頁、投資組合頁加入 `✨ AI 一鍵分析` 按鈕，點擊自動展開 AI 抽屜並串流輸出
- **必過驗證**：Quick Actions 整合測試 + **Phase 3 完整系統 E2E 驗收 + 1GB RAM Docker 實測記憶體驗證**
- **Phase 3 收尾檢查點**：PR 合併後於 `main` 打 Tag `v1.0.0` 並推送

---

### Phase 4：Growth, Export & Localization — 延伸增強與在地化（目標 Tag：`v1.1.0`）

> [!NOTE]
> Phase 4 收斂 [02-functional-specifications.md](./02-functional-specifications.md) 第 6 節中屬於「進階加值」的功能；待 `v1.0.0` 核心系統穩定上線後依需求逐一推進。

#### PR 4.1 — 資料匯出與帳單匯入 (CSV / Excel Export & Import) ✅
- **建議分支**：`feat/data-export-import-csv`
- **實作項目**：
  - [x] 後端：交易紀錄與股票交易一鍵匯出為 CSV / Excel（串流寫出避免 1GB RAM 主機 OOM，並防範 CSV Formula Injection）
  - [x] 後端：CSV 對帳單匯入（支援欄位對應、匯入前預覽、交易去重指紋檢查、單一批次 DB Transaction 失敗全數回滾、`source = 'IMPORT'`）
  - [x] 前端：「設定 → 資料匯出與匯入」頁面（精靈式欄位對應與預覽確認表）
- **必過驗證**：大筆數匯出記憶體邊界、CSV 惡意公式跳脫（`=`, `+`, `-`, `@`）、重複匯入去重與部分格式錯誤回滾測試全綠
- **Git 檢查點**：Push → PR → Squash Merge

#### PR 4.2 — 現金流與財務目標追蹤 (Financial Goals / Emergency Fund) ✅
- **建議分支**：`feat/financial-goals-tracker`
- **實作項目**：
  - [x] 後端：新增 `financial_goals` Migration 與 CRUD API（目標名稱、目標金額、目前累積金額／綁定帳戶、目標日期），依近 3 個月平均月儲蓄自動推算「預估達標月份」
  - [x] 後端：擴充 AI `cashflow_and_debt_advisor` Skill，讓 AI 診斷時能一併評估財務目標達成進度
  - [x] 前端：財務目標進度卡片與專屬追蹤頁（達成率進度條、預估達標時間、與緊急預備金建議月數對照）
- **必過驗證**：月儲蓄 ≤ 0 時不除以零且回傳「無法預估達標」、目標已達成（≥ 100%）顯示狀態測試全綠
- **Git 檢查點**：Push → PR → Squash Merge

#### PR 4.3 — 拍收據／發票照片自動記帳 (Gemini Multimodal OCR) ✅
- **建議分支**：`feat/ai-receipt-ocr-multimodal`
- **實作項目**：
  - [x] 後端：`POST /api/v1/ai/receipt-parse`（複用 BYOK Gemini API Key 與 Multimodal 能力，解析收據／發票照片回傳結構化 JSON：品項、金額、日期、建議類別；照片僅於記憶體中處理、**不落地儲存**以維護隱私）
  - [x] 前端：快速記帳彈窗與 Mobile PWA 底部 `+` 頁加入「📷 拍收據自動填寫」按鈕，解析完成後自動回填表單供使用者核對送出
- **必過驗證**：檔案大小上限（如 5MB）與 MIME Type 驗證、非收據或模糊圖片降級回傳、未綁定 Gemini Key 錯誤引導測試全綠
- **Git 檢查點**：Push → PR → Squash Merge

#### PR 4.4 — 外部預警推播與台灣電子發票載具串接（選配） ✅
- **建議分支**：`feat/external-alerts-and-tw-invoice`
- **實作項目**：
  - [x] 後端：Notification Provider 抽象層（支援 Telegram Bot、Discord Webhook、Email），於預算達 80%/100%、貸款清償、排程連續失敗時發送非同步通知（Webhook URL 同採 AES-256-GCM 加密儲存）
  - [ ] 後端（選配）：台灣財政部電子發票手機條碼載具定期同步草稿交易，供使用者一鍵確認入帳（保留為後續獨立擴充）
  - [x] 前端：通知渠道設定與「發送測試通知」按鈕
- **必過驗證**：Webhook 逾時／失效不影響主交易流程（Asynq 非同步重試）、敏感 Webhook URL 加密遮罩測試全綠
- **Phase 4 收尾檢查點**：PR 合併後於 `main` 打 Tag `v1.1.0` 並推送 ✅

---

### Phase 5 — 旅遊與多人分帳結算系統 (Group Trips & Split-Bill Settlement)

#### PR 5.1 — 旅遊分帳資料庫、貪婪結算引擎與後端 API ✅
- **建議分支**：`feat/trips-split-billing-backend`
- **實作項目**：
  - [x] 文件同步：更新 `docs/02`、`docs/03`、`docs/08`、`docs/openapi.yaml`
  - [x] 資料庫：新增 Migration `000004_trips_split_billing`（`trips`、`trip_participants`、`trip_expenses`、`trip_expense_shares`、`trip_settlements`，並擴充 `transactions.source` 支援 `'TRIP_SPLIT'`）與 `sqlc` 查詢
  - [x] 貪婪結算演算法（`internal/modules/trips/calc.go`）：純 `shopspring/decimal` 實作 Minimum Cash Flow（最多 $N-1$ 筆轉帳）與均分餘數守恆（如 `TWD 100 ÷ 3 -> 34/33/33`）
  - [x] 後端 API：旅程／旅伴／消費（`EQUAL` 與 `EXACT` 分攤、自動帶入 `fx_rates` 匯率）／即時預覽／最終結算／重新開啟編輯／收款打勾追蹤
- **必過驗證**：貪婪結算餘數守恆、多付款人最多 $N-1$ 筆轉帳歸零驗證、已結算鎖定防護、跨租戶 IDOR 測試全綠

#### PR 5.2 — 前端旅遊歷史紀錄與分帳工作台 (`/trips`, `/trips/[id]`) ✅
- **建議分支**：`feat/trips-split-billing-ui`
- **實作項目**：
  - [x] 側邊欄與行動導覽列加入「旅遊」入口
  - [x] `/trips`：建立旅程（標題、地點、日期、主幣別、初始旅伴名單）與歷史紀錄列表（進行中／已結算分區、顯示總花費與我的真實花費）
  - [x] `/trips/[id]`：旅伴管理、記帳表單（支援均分／指定部分人／自訂金額）、即時預覽貪婪結算結果、「最終結算」與「重新開啟編輯」、收付款打勾追蹤、一鍵複製 LINE 結算摘要

#### PR 5.3 — 個人帳本一鍵連動、CSV 匯出與發版 (`v1.2.0`) ✅
- **建議分支**：`feat/trips-ledger-sync-and-export`
- **實作項目**：
  - [x] 後端 + 前端：結算完成後提供「將我的真實花費一鍵入帳至個人花費（`source = 'TRIP_SPLIT'`）」功能，避免代墊汙染個人月花費
  - [x] 旅遊消費與結算結果匯出 CSV（UTF-8 BOM + Formula Injection 防護）
  - [x] **Phase 5 收尾檢查點**：PR 合併後於 `main` 打 Tag `v1.2.0` 並推送 ✅

---

### Phase 6 — AI 旅遊分析、Playwright E2E 品質護城河與 PWA／年度報表打磨

#### PR 6.1 — AI Copilot 旅遊分帳分析 Skill (`get_trips_overview`) ✅
- **建議分支**：`feat/ai-trips-skill`
- **實作項目**：
  - [x] 後端：新增唯讀 AI Skill `get_trips_overview`（支援依年份、地點、狀態篩選，彙總各幣別總花費與個人真實分攤 `my_share`，嚴格不洩漏旅伴姓名 PII，無資料回傳 `has_data: false`）
  - [x] 前端：於 `/trips` 頁面加入 **「✨ AI 分析旅遊花費」** 一鍵觸發按鈕
- **必過驗證**：無旅遊資料防幻覺、年份／地點篩選彙總與旅伴 PII 零外洩 PG16 整合測試全綠

#### PR 6.2 — Playwright E2E 關鍵旅程測試與 CI 整合 ✅
- **建議分支**：`test/playwright-e2e-journeys`
- **實作項目**：
  - [x] 建置 Playwright E2E 測試套件（覆蓋登入註冊、日常記帳、固定收支、台美股持倉、旅遊分帳與 Mobile 390×844 響應式檢查）
  - [x] 整合進 GitHub Actions CI（或提供可重現一鍵執行腳本）

#### PR 6.3 — 手機 PWA 體驗強化與年度財務回顧報表 (`/reports/annual`) ✅
- **建議分支**：`feat/pwa-and-annual-report`
- **實作項目**：
  - [x] 補齊 PWA Manifest、App Icon 與手機快捷記帳動線強化（`/expenses?quickAdd=1`）
  - [x] 新增後端與前端年度財務回顧報表（年總收支、月度儲蓄率曲線、年度旅遊總花費、台美股年度交易與股息總計）

---

## 4. 四層測試金字塔與完整性清單 (Comprehensive QA Checklist)

### 4.1 測試層級與覆蓋率目標

| 層級 | 測試類型 | 工具鏈 | 執行時機 | 覆蓋率 / 門檻要求 |
| :--- | :--- | :--- | :--- | :--- |
| **L1** | **單元測試 (Unit)** | Go `testing` + `testify` / Frontend `Vitest` | 每次 Commit & PR CI | 後端領域邏輯（`ledger`/`cashflow`/`portfolio`/`auth`/`ai`）**≥ 80%**；金融計算與加解密核心 **≥ 95%** |
| **L2** | **邊緣測試 (Edge Cases)** | Go Table-Driven Tests | 每次 Commit & PR CI | 下方 4.3 節列出之所有金融／時間／資安／排程／AI 邊緣案例 **100% 必須有自動化測試覆蓋** |
| **L3** | **整合測試 (Integration)** | Go `testing` + `testcontainers-go` (真實 PG16 + Redis7) | 每次 PR CI | 覆蓋所有 Migration、關鍵 `sqlc` 查詢、HTTP API 鏈路與 Asynq 排程冪等性 |
| **L4** | **前端與 E2E 測試** | `Vitest` + Testing Library + `Playwright` | Vitest 每次 PR；Playwright 每個 Phase 收尾 PR & `main` | 核心表單／Hook 有單元測試；五大關鍵使用者旅程 E2E 100% 通過 |

---

### 4.2 單元測試完整性清單 (L1: Unit Tests)

- **Auth & Crypto (`internal/platform/crypto`, `internal/modules/auth`)**
  - [x] Argon2id 雜湊與驗證（正確密碼通過、錯誤密碼失敗、不同鹽值產生不同雜湊）
  - [x] AES-256-GCM 加密與解密往復一致，且相同明文每次產生不同 Nonce
  - [x] JWT Access / Refresh Token 簽發、驗簽、過期拒絕與 Claims 解析
  - [x] TOTP 驗證碼產生與 RFC 6238 時間窗（±1 step）驗證、Recovery Code 一次性消耗
- **Ledger (`internal/modules/ledger`)**
  - [x] 交易金額與多幣別換算邏輯（純 `shopspring/decimal`）
  - [x] 多維統計彙整（類別佔比總和、MoM 增減百分比計算）
- **Cashflow (`internal/modules/cashflow`)**
  - [x] 固定開銷到期日與扣款日計算邏輯
  - [x] 貸款等額本息攤還與剩餘本金／剩餘期數計算
  - [x] 當月收入覆寫邏輯（預設月薪 + 加班/獎金微調優先於 `income_profiles`）
- **Portfolio (`internal/modules/portfolio`)**
  - [x] 加權平均成本（Weighted Average Cost）計算公式
  - [x] 含手續費、證交稅（台股）之買賣淨額與已實現／未實現損益計算
  - [x] 現金股利（`CASH_DIVIDEND`）與股票股利（`STOCK_DIVIDEND`）對持股數與均價的影響
- **AI Orchestrator & Skills (`internal/modules/ai`)**
  - [ ] System Prompt 組裝與上下文滑動視窗裁切（嚴格保留近 10 輪）
  - [ ] Tool Calling 迴圈終止條件（一般回應結束、達 5 輪上限強制結束）
  - [ ] PII Stripping 函式測試（確保姓名、Email、帳號、API Key 被完全濾除）

---

### 4.3 邊緣測試完整性清單 (L2: Edge-Case Tests — 必測項目)

金融與自動化系統最容易在邊界條件出錯，以下清單每一項都必須撰寫自動化 Table-Driven 測試：

#### A. 金融精度與數值邊界
- [x] `0` 元、負數金額、極小值（`0.0001`）、極大值（超過 10 億 `NUMERIC(18,4)` 上限前）的輸入驗證與拒絕規則
- [x] 多筆小額除法與百分比加總的捨入誤差處理（確保無 `0.1 + 0.2 = 0.30000000000000004`）
- [x] MoM 比較時「上期金額為 0」的除零保護（回傳 `null` 或 `N/A`，不產生 `NaN` / `Inf`）
- [ ] 多幣別換算時若當日匯率缺失，能安全降級取最近一個交易日匯率，若完全無匯率則回傳明確錯誤而非靜默當作 1:1
- [x] **帳戶間轉帳邊界**：轉出與轉入為同一帳戶時拒絕（`400`）；轉帳交易嚴格不計入月支出／月收入統計與預算額度，但兩邊帳戶餘額增減總和為 0
- [x] **財務目標與匯出入邊界（Phase 4）**：平均月儲蓄 ≤ 0 時預估達標月份回傳 `null`（防除零）；CSV 匯出對 `=`, `+`, `-`, `@` 開頭欄位進行 Formula Injection 跳脫；CSV 匯入中途發生格式錯誤時整個批次交易完整回滾

#### B. 時間、日曆與時區邊界
- [x] 固定開銷設定 `billing_day = 31`：在 4/6/9/11 月自動對齊 30 號；平年 2 月對齊 28 號；**閏年（如 2028）2 月對齊 29 號**
- [x] 固定開銷設定 `billing_day = 29` 或 `30` 在 2 月的對齊行為
- [ ] 跨年邊界（12/31 23:59 → 01/01 00:05 `Asia/Taipei`）的月份字串 `YYYY-MM` 與年度統計查詢
- [ ] 美股排程 `America/New_York` 跨越 **日光節約時間 (DST)** 切換日前後的觸發時間正確性
- [x] 使用者查詢起訖日 `start_date > end_date` 或無效日期格式（如 `2026-02-30`）回傳 `400 Bad Request`

#### C. 股票投資組合邊界
- [x] **超賣防呆**：賣出股數 > 目前持有股數時拒絕寫入並回傳明確業務錯誤碼
- [x] **全數出清後再買進**：持倉歸零後再次買入同一檔股票，平均成本必須從新買入價重新起算，不受先前歷史成本汙染
- [x] **零股與美股碎股**：台股零股（如 `100` 股）與美股小數股（如 `0.123456` 股 `NUMERIC(18,6)`）精確計算
- [x] **回補歷史交易**：補登一筆日期早於現有賣出紀錄的買進交易時，持倉成本重算邏輯一致
- [ ] **空持倉 / 剛賣光**：持股數為 0 的標的不再進入排程活躍抓取清單（除非仍在 `stock_watchlist`）

#### D. 資安、認證與租戶隔離邊界
- [x] **IDOR 越權測試**：User B 嘗試以 User A 的 `transaction_id`、`account_id`、`recurring_id`、`conversation_id` 進行 GET/PUT/DELETE，一律回傳 `404` 或 `403`（不洩漏資源是否存在）
- [x] **Refresh Token 重放攻擊 (Reuse Detection)**：已輪替作廢的舊 Refresh Token 再次被使用時，立即撤銷該使用者同一 Session Family 的所有 Token 並寫入 `audit_logs`
- [x] **2FA 暴力破解與重放**：錯誤 TOTP 超過限流次數觸發 `429`；已使用過的 Recovery Code 不可重複使用
- [x] **金鑰密文保護**：即使資料庫加密欄位被竄改 1 byte（GCM Auth Tag 失效），解密必回傳錯誤而非損毀明文

#### E. 排程容錯與冪等邊界
- [x] **重複觸發冪等**：同日連續執行 `generate_recurring_tx`、`generate_monthly_incomes`、`snapshot_daily_net_worth` 兩次以上，資料表皆只會存在一筆正確紀錄
- [x] **貸款最後一期清償**：`paid_installments + 1 == total_installments` 時自動將 `is_active` 設為 `FALSE`、`principal_remaining` 歸零，下個月不再扣款
- [x] **股市休市日**：TWSE/TPEx/美股 API 回傳日期等於 DB 最新交易日時，標記 `SKIPPED_HOLIDAY` 不重複寫入
- [x] **主資料源失敗降級**：Primary Provider 回傳 500/429/Timeout 時自動切換 Fallback Provider；全數失敗時記錄 `job_runs` 並觸發指數退避重試，且超過 3 個交易日未更新時 API 回傳 `is_stale: true`

#### F. AI Agent 與 SSE 護欄邊界
- [x] **未設定或無效的 Gemini API Key**：回傳友善錯誤碼引導設定，不噴出內部 stack trace 或洩漏金鑰
- [x] **Tool Calling 無限迴圈保護**：模擬 LLM 連續請求呼叫 Tool 超過 5 輪時強制中斷並回傳安全訊息
- [x] **無帳務資料防幻覺**：當月無任何消費紀錄時，Skill 回傳空摘要結構，確認 Orchestrator 不會出錯
- [x] **SSE 中途中斷**：前端取消請求（`context.Canceled`）時，後端立即終止 Gemini 請求並釋放 Goroutine，避免記憶體洩漏
- [x] **收據照片 OCR 邊界（Phase 4）**：拒絕超過大小上限或非圖片格式（JPEG/PNG/WebP）之檔案；照片不寫入磁碟；模糊圖片回傳友善提示而非寫入錯誤金額

---

### 4.4 整合測試完整性清單 (L3: Integration Tests)

使用真實 **PostgreSQL 16** 與 **Redis 7**（推薦 `testcontainers-go` 或專用測試 Docker Compose），禁止用 SQLite 取代 PostgreSQL：

- [x] **Migration 完整性**：對空資料庫執行 `migrate up` → 執行 `migrate down` 全退 → 再次 `migrate up` 皆無錯誤
- [ ] **資料表約束驗證**：外鍵刪除行為、`UNIQUE` 約束（如 `net_worth_snapshots(user_id, snapshot_date)`、`stock_daily_prices(symbol, trade_date)`）生效
- [ ] **`sqlc` 複雜查詢驗證**：多維篩選（日期 + 類別 + 多標籤 + 分頁）、活躍股票標的 `EXISTS` 查詢、窗口函數與聚合查詢結果與預期完全一致
- [ ] **HTTP API 完整鏈路**：走過 Router → Rate Limit → JWT Auth → Tenant Context → Handler → Service → PostgreSQL，驗證統一 Response Envelope、Cookie 屬性（`HttpOnly; SameSite=Strict`）與 HTTP 狀態碼
- [x] **Asynq + Redis 整合**：驗證分散式鎖在併發觸發時僅允許單一 Worker 執行，以及任務失敗後正確進入重試佇列

---

### 4.5 前端與 E2E 測試完整性清單 (L4: Frontend & Playwright E2E)

#### 前端單元與元件測試 (`Vitest` + Testing Library)
- [x] OpenAPI 型別同步檢查（CI 確認生成的型別檔與規格一致無漂移）
- [x] 表單驗證 Schema（Zod）：金額格式、日期區間、股票股數與手續費輸入驗證
- [x] 隱私模糊模式（Privacy Blur）：按下快捷鍵 `P` 或切換按鈕後，所有金額元件套用模糊樣式
- [x] SSE Hook 測試：模擬 `tool_start` → `tool_end` → `token` 串流拼接 → `done` 與錯誤重試狀態

#### Playwright 關鍵旅程 E2E 測試（以 Mock Gemini / Market API 確保穩定可重現）
- [x] **旅程 1（認證與安全）**：註冊 → 登入 → 隱私模糊 `P` → 登出 → 重新登入驗證
- [x] **旅程 2（日常記帳與格式）**：快速新增花費 → 驗證千分位智慧格式顯示 → 刪除花費
- [x] **旅程 3（固定收支與月薪）**：建立固定月薪設定並驗證即時呈現
- [x] **旅程 4（投資組合與自動 `.TW`）**：新增台股 `2330` → 確認自動正規化為 `2330.TW` 與成本顯示
- [x] **旅程 5（旅遊分帳與帳本連動）**：建立旅程與旅伴 → 新增共同花費 → 驗證貪婪結算預覽 → 最終結算 → 一鍵入帳個人花費
- [x] **響應式檢查**：在 Mobile viewport（390×844）驗證底部導覽列與快速記帳 `+` 按鈕可正常操作

##### 本地執行 Playwright E2E 指令（可視覺化觀看自動操作）
首次執行需先安裝 Chromium 瀏覽器（`cd frontend && pnpm exec playwright install chromium`），確認本地系統已啟動於 `http://localhost:8080` 後即可執行：
```bash
cd frontend

# 1. 無頭快速驗證（與 CI 相同）
E2E_BASE_URL=http://localhost:8080 pnpm test:e2e

# 2. 互動式 UI 模式（推薦：可時間軸回放每一步截圖、DOM 與 API 請求）
E2E_BASE_URL=http://localhost:8080 pnpm exec playwright test --ui

# 3. 有頭模式（直接彈出真實瀏覽器觀看自動操作流程）
E2E_BASE_URL=http://localhost:8080 pnpm exec playwright test --headed

# 4. 單步除錯模式（開啟 Playwright Inspector 逐步執行）
E2E_BASE_URL=http://localhost:8080 pnpm exec playwright test --debug
```

---

## 5. CI 品質關卡與 Definition of Done (DoD)

### 5.1 GitHub Actions CI 必過關卡 (`.github/workflows/ci.yml`)

每次 Push 至功能分支或開立 PR 時，CI 自動執行以下檢查：

| Job | 執行指令（範例） | 失敗即阻擋合併 |
| :--- | :--- | :---: |
| **Backend Lint & Vet** | `go vet ./...`、`golangci-lint run` | 是 |
| **Backend Unit & Edge Tests** | `go test -race -coverprofile=coverage.out ./internal/...` | 是 |
| **Backend Integration Tests** | 啟動 PG16 + Redis7 service container 執行 `go test -tags=integration ./...` | 是 |
| **`sqlc` 一致性檢查** | `sqlc generate && git diff --exit-code backend/internal/db/sqlc` | 是 |
| **Frontend Quality & Tests** | `pnpm typecheck && pnpm lint && pnpm test:unit && pnpm build` | 是 |
| **Playwright E2E** | Phase 收尾 PR 與合併回 `main` 時執行 `pnpm test:e2e` | Phase PR 必過 |

### 5.2 單一 PR 的 Definition of Done (DoD)

開立與合併每一個 PR 前，必須全部打勾：
- [ ] 分支從最新 `main` 切出，無合併衝突，且僅涵蓋單一功能切片（不夾帶無關重構）
- [ ] Commit 訊息符合 Conventional Commits 規範
- [ ] 新增或修改的邏輯皆已補齊對應的 **Unit / Edge / Integration 測試**
- [ ] 所有紅線檢查通過（無 `float` 金額運算、查詢皆帶 `user_id`、無明文密鑰或 PII 外洩）
- [ ] 若變更了資料庫 Schema 或 API 規格，已同步更新 Migration、`sqlc`、OpenAPI 型別與對應設計文件（`docs/03`、`docs/04`）
- [ ] GitHub Actions CI 全數綠燈，並完成 `.github/pull_request_template.md` 檢查項

### 5.3 階段發版 (Phase Release) 的 DoD

每完成一個 Phase（準備打 `v0.1.0-phase1`、`v0.2.0-phase2`、`v1.0.0`、`v1.1.0`）前額外確認：
- [ ] 該階段所有 PR 切片已 Squash Merge 回 `main`
- [ ] Playwright E2E 對應旅程全數通過
- [ ] 以 `docker compose up --build` 完整啟動整套系統，透過 `docker stats` 確認所有容器總記憶體占用符合 **1GB RAM 低規主機預算**
- [ ] 於 `main` 建立 Annotated Git Tag 並推送至遠端倉庫
