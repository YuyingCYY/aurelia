# 01. 系統架構、技術選型與資安設計

本文件定義 **Aurelia** 的系統分層架構、技術棧評選建議、安全與認證機制，以及部署策略。

---

## 1. 系統整體架構 (System Architecture)

系統採用 **前分離（Decoupled Frontend + Backend API）** 與 **模組化單體（Modular Monolith）** 架構。對於個人資產系統而言，模組化單體可大幅降低維運成本（單一二進位檔或單一容器即可啟動），同時透過清晰的內部邊界保留未來拆分微服務的彈性。

```mermaid
flowchart TB
    User([使用者瀏覽器 / PWA]) -->|HTTPS| Proxy[Reverse Proxy / Nginx / Caddy]
    Proxy -->|SSR / Static| FE[Frontend: Next.js 15 App Router]
    Proxy -->|/api/v1/*| BE[Backend API Server]

    subgraph Backend [Backend Modular Monolith]
        AuthMod[Auth & Security Module]
        LedgerMod[Ledger & Recurring Module]
        StockMod[Portfolio & Market Module]
        AIMod[AI Agent & Skill Orchestrator]
        Scheduler[Background Scheduler / Worker]
    end

    BE --> AuthMod
    BE --> LedgerMod
    BE --> StockMod
    BE --> AIMod

    Backend --> PG[(PostgreSQL 16\n主資料庫)]
    Backend --> Redis[(Redis 7\n快取 / Rate Limit / 佇列)]

    Scheduler -->|台股收盤| TWSE[TWSE / TPEx / Yahoo Finance API]
    Scheduler -->|美股收盤| USAPI[Yahoo Finance / Finnhub API]
    Scheduler -->|每日匯率| FXAPI[ExchangeRate / 台銀牌告]

    AIMod -->|BYOK Gemini API Key| Gemini[Google Gemini API\nFunction Calling + Google Search]
```

---

## 2. 技術選型分析與建議 (Tech Stack)

### 2.1 後端語言與框架：Golang vs. Java Spring Boot

兩者皆為極佳的工業級選擇，以下針對本專案特性進行對比：

| 評估維度 | **Golang (推薦首選)** | **Java Spring Boot 3 (企業級替代方案)** |
| :--- | :--- | :--- |
| **建議技術組合** | Go 1.23+、**Gin** 或 **Echo**、**sqlc** (型別安全 SQL) / GORM、**Asynq** (Redis 任務佇列) + `robfig/cron` | Java 21 (Virtual Threads)、**Spring Boot 3.4+**、Spring Security、Spring Data JPA + QueryDSL、Quartz / `@Scheduled` |
| **記憶體與部署成本** | 極低（常駐約 30–60 MB RAM），單一編譯檔，極適合部署在低規 VPS、Cloud Run 或家用 NAS | 較高（JVM 常駐約 300–500 MB RAM），但搭配 GraalVM Native Image 可改善 |
| **高併發與排程/SSE** | 原生 Goroutine 極適合同時抓取多檔股票報價與處理 AI 串流 (SSE) 回應 | Java 21 Virtual Threads 表現亦優異，Spring WebFlux / SseEmitter 支援完善 |
| **AI 生態整合** | 官方 `google.golang.org/genai` SDK 輕量直覺，Function Calling 控制度高 | **Spring AI** 生態系極為成熟，抽象化程度高，切換 LLM 模型方便 |
| **金融小數計算** | 使用 `shopspring/decimal` 套件確保零浮點誤差 | 原生 `java.math.BigDecimal` 支援極佳 |

> [!IMPORTANT]
> **最終架構決策紀錄 (ADR-001：選定 Golang 作為後端主力)**：
> 經評估本系統預計部署於 **1GB RAM 以下之輕量雲端 / 低規 VPS / 家用 NAS**，且兼具 **Golang 實戰精進與作品集展示** 目標，正式拍板採用 **Golang** 作為後端語言。
>
> **定案後端技術棧 (Finalized Go Stack)**：
> - **語言與 Web 框架**：Go 1.23+、**Gin**（或 Echo）
> - **資料存取層**：**`sqlc` + `pgx/v5`**（SQL-First 編譯期型別安全，最適合多維度財務聚合查詢）
> - **金融小數計算**：**`shopspring/decimal`**（對應 PostgreSQL `NUMERIC(18,4)` / `NUMERIC(18,6)`，零浮點誤差）
> - **非同步排程與快取**：**Redis 7 + `Asynq`**（分散式排程佇列、失敗指數退避重試、報價快取與限流）
> - **AI Agent 整合**：**薄層 `LLMProvider` Interface + 官方 `google.golang.org/genai` SDK**（原生支援 Gemini Function Calling 與 Google Search Grounding，同時保留未來擴充其他模型的彈性）
> - **資安與驗證**：`golang.org/x/crypto/argon2`、`golang-jwt/jwt/v5`、標準庫 `crypto/aes` (GCM)

#### 建議 Go 後端專案目錄結構 (Modular Monolith)

```text
backend/
├── cmd/
│   └── server/main.go            # 應用程式進入點（DI 裝配、啟動 HTTP 與 Asynq Worker）
├── internal/
│   ├── config/                   # 環境變數與設定檔載入
│   ├── platform/                 # 基礎設施層（DB Pool、Redis、Crypto AES-GCM、Logger）
│   ├── middleware/               # JWT Auth、Tenant Context、Rate Limit、Audit Log
│   ├── db/
│   │   ├── migrations/           # SQL Schema Migrations (golang-migrate / goose)
│   │   ├── queries/              # 原始 .sql 查詢檔 (供 sqlc 編譯)
│   │   └── sqlc/                 # sqlc 自動生成的強型別 Go 程式碼
│   ├── modules/                  # 領域模組（依業務邊界拆分）
│   │   ├── auth/                 # 登入、2FA、Session、使用者設定
│   │   ├── ledger/               # 每日花費、類別、標籤、多維統計
│   │   ├── cashflow/             # 固定開銷、貸款追蹤、月薪/年薪與當月覆寫
│   │   ├── portfolio/            # 台/美股交易、持倉成本計算、外部報價 Provider
│   │   └── ai/                   # LLMProvider 介面、Gemini 實作、Skills Registry、SSE
│   └── worker/                   # Asynq 排程任務註冊（台美股收盤、匯率、固定入帳、淨資產快照）
├── sqlc.yaml
├── Dockerfile
└── go.mod
```

---

### 2.2 前端框架：Next.js vs. React (Vite)

| 評估維度 | **Next.js 15 (App Router) — 推薦** | **React 19 + Vite (SPA)** |
| :--- | :--- | :--- |
| **定位優勢** | 內建 **BFF (Backend-for-Frontend)** 能力，可透過 Route Handlers 安全管理 HttpOnly Cookie、隱藏後端位址；檔案式路由與 Layout 機制極適合多層級 Dashboard | 純靜態打包，部署極簡單（可放 CDN 或直接嵌入 Go/Spring 靜態資源） |
| **生態套件建議** | **TypeScript** + **Tailwind CSS v4** + **shadcn/ui** + **TanStack Query (React Query)** + **ECharts / Recharts** + **Zod** (表單驗證) | 同左，搭配 React Router / TanStack Router |

> [!TIP]
> **架構師建議**：採用 **Next.js 15 (App Router) + TypeScript + shadcn/ui + Tailwind CSS**。金融圖表推薦使用 **Apache ECharts**（支援複雜 K 線、資產折線縮放、多維度 Tooltip）或 **Recharts**（輕量美觀）。

---

### 2.3 資料儲存、基礎設施與 1GB RAM 部署調校

- **主資料庫：PostgreSQL 16+**
  - 理由：財務系統高度依賴 **ACID 交易一致性** 與精確十進位運算（`NUMERIC(18, 4)`），PostgreSQL 亦原生支援 `JSONB`（儲存 AI 對話工具參數、彈性擴充欄位）與完善的窗口函數（Window Functions，用於計算累積資產與移動平均）。
- **快取與佇列：Redis 7+**
  - 用途：Asynq 任務佇列、API Rate Limiting、JWT Refresh Token 黑名單/輪替管理、股票即時/當日收盤報價快取、非同步排程任務鎖（Distributed Lock，避免重複入帳）。
- **部署與容器化：Docker + Docker Compose**
  - 一鍵啟動 `frontend`、`backend`、`postgres`、`redis` 與 `caddy`（自動簽發 Let's Encrypt HTTPS 憑證）。
  - **1GB RAM 低規主機記憶體預算配置**：
    - `backend` (Go)：常駐約 **30–50 MB**（單一靜態編譯二進位檔 + `distroless/alpine` 映像）
    - `postgres`：設定 `shared_buffers=128MB`、`work_mem=4MB`、`max_connections=30`
    - `redis`：啟動參數加上 `--maxmemory 64mb --maxmemory-policy allkeys-lru`
    - `frontend` (Next.js)：啟用 `output: 'standalone'` 精簡部署模式（限制 Node `--max-old-space-size=256`）

---

## 3. 資安與隱私防護設計 (Security Architecture)

個人資產與 API Key 屬於高度敏感資料，系統必須在設計階段即內建防禦深度（Defense in Depth）：

### 3.1 身分驗證與授權 (Authentication & Authorization)
1. **密碼雜湊**：使用 **Argon2id**（或 bcrypt cost >= 12），絕不儲存明文密碼。
2. **雙 Token 機制 (JWT)**：
   - **Access Token**：短效期（**15 分鐘**），存於前端記憶體或 HttpOnly Cookie，降低 XSS 竊取風險。
   - **Refresh Token**：長效期（**7 天**），強制存於 `HttpOnly; Secure; SameSite=Strict` Cookie，並實作 **Refresh Token Rotation（每次換發作廢舊 Token）** 與偵測重放攻擊（Reuse Detection）。
3. **雙重驗證 (2FA / TOTP)**：
   - 支援標準 RFC 6238 TOTP（相容 Google Authenticator / 1Password / Authy），並提供一次性備用救援碼（Recovery Codes）。
4. **資料隔離 (Tenant Isolation)**：
   - 所有業務資料表皆包含 `user_id`，後端 Middleware / Repository 層強制注入 `WHERE user_id = :current_user_id`，杜絕 IDOR（越權存取）漏洞。

### 3.2 敏感資料靜態加密 (Encryption at Rest)
- 使用者輸入的 **Gemini API Key** 或未來串接的券商/發票憑證，**嚴禁以明文存入資料庫**。
- 採用 **Envelope Encryption（信封加密）** 或伺服器端主金鑰 (`MASTER_ENCRYPTION_KEY`，透過環境變數/KMS 注入) 搭配 **AES-256-GCM** 加密，資料庫僅儲存 `ciphertext`、`nonce` 與 `key_version`。
- API 回傳給前端時，金鑰一律遮罩（例如：`AIzaSy**********9xQk`），僅在後端呼叫 Gemini API 時於記憶體中短暫解密。

### 3.3 傳輸與應用層防護
- **強制 HTTPS (TLS 1.3)** 與 HSTS 標頭。
- **Rate Limiting**：登入端點（如每 IP 5 分鐘最多 10 次）、AI 對話端點（防刷額度）實施 Redis 滑動視窗限流。
- **稽核日誌 (Audit Logs)**：記錄所有登入成功/失敗、密碼變更、2FA 開關、API Key 更新、大量資料匯出等行為（含 IP、User-Agent、時間戳）。
- **隱私模式 (UI Privacy Blur)**：前端提供一鍵「模糊金額」快捷鍵（例如按 `P` 或點擊眼睛圖示），避免在公共場合瀏覽資產時被旁人窺視。
