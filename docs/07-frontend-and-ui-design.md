# 07. 前端串接架構與 UI/UX 設計規範 (Frontend & UI Design)

本文件定義 **Aurelia** 前端應用程式（Next.js 15 App Router + TypeScript）與 Go 後端的串接架構、型別同步機制、頁面資訊架構（Sitemap）、跨裝置操作動線、設計系統與 AI Copilot 互動規格。

---

## 1. 前後端串接架構 (API Integration & Proxy)

系統採用 **同網域 Reverse Proxy 分流架構**，在 1GB RAM 低規主機上兼顧資安、SSE 效能與極簡維運：

```mermaid
flowchart LR
    Browser([瀏覽器 / Mobile PWA]) -->|HTTPS 同網域| Caddy[Caddy / Nginx Reverse Proxy]
    Caddy -->|/*| Next[Next.js 15 standalone\nUI 渲染 / 靜態資源]
    Caddy -->|/api/v1/*| Go[Go Backend API\nJSON / HttpOnly Cookie / SSE]
```

### 1.1 關鍵串接機制
1. **零 CORS 與原生 Cookie 安全**：
   - 前端與後端透過 Caddy 掛載於同一主網域（如 `https://aurelia.yourdomain.com`），瀏覽器請求 `/api/v1/*` 屬同源請求，完全無須放寬 CORS。
   - Go 後端直接簽發 `HttpOnly; Secure; SameSite=Strict` Refresh Token Cookie，前端 JavaScript 無法存取 Refresh Token，有效防禦 XSS。
2. **Access Token 自動靜默續期 (Silent Refresh) 與全域 Auth Guard**：
   - 前端透過 `AuthProvider` 驗證登入狀態：未登入造訪受保護頁面時自動導向 `/login`（`/login` 與 `/register` 採專注全螢幕版型、隱藏側邊欄），已登入則於側邊欄底部與手機頂部顯示目前使用者資訊與登出按鈕。
   - 前端 API Client 封裝攔截器：當任一 API 回傳 `401 Unauthorized`（Access Token 過期）時，透過 **Single-Flight Promise Lock** 僅發起一次 `POST /api/v1/auth/refresh`，成功後自動重試原先失敗的所有併發請求；若 Refresh 亦失敗，則導向 `/login`。
3. **OpenAPI 契約優先 (Contract-First Type Safety)**：
   - 後端維護 `openapi.yaml`，前端透過 npm script (`openapi-typescript`) 自動產出 `src/lib/api/schema.d.ts`。
   - 搭配 `openapi-fetch` + **TanStack Query (React Query)**，達成端到端靜態型別檢查（後端改欄位名，前端編譯期即報錯）。
4. **AI SSE 串流直連 (`fetch` + `ReadableStream`)**：
   - 由於 `/api/v1/ai/*` 直通 Go 後端且不經過 Next.js 轉發緩衝，前端使用標準 `fetch()` 讀取 `ReadableStream` 解析 SSE 事件（`tool_start` / `tool_end` / `token` / `done`），並支援 `AbortController` 隨時中止生成。

---

## 2. 前端狀態管理與目錄結構

### 2.1 狀態分層原則
| 狀態類型 | 採用工具 | 適用範圍與設計重點 |
| :--- | :--- | :--- |
| **伺服器資料 (Server State)** | **TanStack Query v5** | 交易清單、統計圖表、固定收支、台美股持倉、AI 歷史對話。統一管理 Query Keys（如 `['transactions', { yearMonth, categoryIds, tagIds }]`），Mutation 成功後精準失效重抓或樂觀更新 |
| **全域 UI 狀態 (Client State)** | **Zustand** | 主題 (`dark`/`light`)、漲跌色習慣 (`tw_red_up`/`us_green_up`)、一鍵隱私模糊 (`isPrivacyBlur`)、AI Copilot 抽屜狀態與當前頁面情境 (`aiContext`) |
| **表單狀態 (Form State)** | **React Hook Form + Zod** | 新增/編輯花費、固定開銷、股票交易、設定 API Key；強制驗證金額格式與合法日期區間 |
| **篩選條件狀態 (URL State)** | **URL Search Params (`nuqs`)** | 將 `year_month`、`start_date`、`end_date`、`categories`、`tags` 同步至網址列，重新整理或分享書籤皆可還原檢視狀態 |

### 2.2 前端專案目錄結構 (`frontend/`)

```text
frontend/
├── src/
│   ├── app/
│   │   ├── (auth)/                   # 無 Sidebar 版型
│   │   │   ├── login/page.tsx        # 登入 + 2FA 驗證頁
│   │   │   └── register/page.tsx
│   │   ├── (dashboard)/              # 主系統 Layout (桌機 Sidebar + 手機 BottomNav + AI Drawer)
│   │   │   ├── layout.tsx
│   │   │   ├── page.tsx              # 總覽儀表板 (Net Worth + 本月現金流 + 持股快覽)
│   │   │   ├── expenses/page.tsx     # 每日花費 CRUD、年月/區間篩選、圖表分析
│   │   │   ├── cashflow/page.tsx     # 固定開銷、貸款進度、薪資設定與當月實領覆寫
│   │   │   ├── stocks/
│   │   │   │   ├── page.tsx          # 台/美股投資組合總覽與交易紀錄
│   │   │   │   └── [symbol]/page.tsx # 單一持股詳情、K線/收盤走勢、✨ AI 個股情報簡報
│   │   │   ├── ai/page.tsx           # 專屬全頁 AI 助理與歷史對話管理
│   │   │   └── settings/page.tsx     # 安全(2FA/Sessions)、Gemini API Key、偏好(幣別/漲跌色)
│   ├── components/
│   │   ├── ui/                       # shadcn/ui 基礎元件
│   │   ├── layout/                   # Sidebar, MobileBottomNav, TopBar, QuickAddFAB
│   │   ├── charts/                   # ECharts 封裝 (Donut, CashflowBar, NetWorthLine)
│   │   └── ai/                       # AICopilotDrawer, SSEMessageBubble, ToolStatusPill
│   ├── lib/
│   │   ├── api/                      # openapi-fetch client, schema.d.ts, auth-refresh.ts
│   │   ├── formatters.ts             # 金額千分位、隱私遮罩、多幣別與紅綠漲跌色工具
│   │   └── stores/                   # Zustand stores (ui-store.ts, ai-store.ts)
│   └── manifest.ts                   # PWA Manifest (支援手機加入主畫面)
└── next.config.ts                    # output: 'standalone'
```

---

## 3. UI / UX 設計系統與跨裝置動線

### 3.1 視覺風格與金融介面規範
- **風格定位**：現代極簡金融風（Modern Fintech Minimal），採用 **Tailwind CSS v4**，預設深色模式並於全域啟用 `color-scheme: dark`，全站下拉選單統一採用自製深色圓角毛玻璃元件 `<Select />`（`components/ui/select.tsx`），提供平滑展開／收合轉場動畫、鍵盤方向鍵導覽與選中勾選高亮，取代原生 OS 下拉選單。
- **字體與數字排版規範**：英文字體與數字採用圓潤無襯線字體 **Nunito / `SF Pro Rounded` / `ui-rounded`** 搭配 `Noto Sans TC`，所有金額、股價、百分比一律套用 CSS `font-variant-numeric: tabular-nums`（等寬數字）。後端與資料庫維持 `NUMERIC(18,4)` / `NUMERIC(18,6)` 高精度計算，前端 `<MoneyAmount />` 採純字串千分位與幣別智慧顯示：`TWD/JPY/KRW` 整數金額不顯示 `.0000`（有小數時最多顯示 2 位，單價欄位最多 4 位）；`USD` 等外幣預設顯示 2 位小數（單價欄位於低價小數時自動保留至 4 位），滑鼠懸停可檢視原始 4 位稽核數值（隱私模糊模式啟用時隱藏 Tooltip）。
- **表單易用性規範**：所有數字輸入欄位（如扣款日、貸款期數、手續費、證交稅、年薪換算月數）皆須附帶明確 `<label>` 與單位提示；收支頁將「固定收入設定（自動化基準）」與「當月彈性實領微調（選填）」拆分為獨立區塊降低認知負擔。
- **台/美股漲跌配色切換（CSS Variables 驅動）**：
  - `tw_red_up`（預設，台灣習慣）：漲/正報酬 = 紅 (`#ef4444`)、跌/負報酬 = 綠 (`#22c55e`)。
  - `us_green_up`（美股習慣）：漲/正報酬 = 綠 (`#22c55e`)、跌/負報酬 = 紅 (`#ef4444`)。
- **一鍵隱私模糊模式 (Privacy Blur)**：
  - 頂部工具列眼睛圖示或快捷鍵 `P` 立即切換；啟用後，所有金額元件透過統一 `<MoneyAmount />` 元件顯示為模糊效果或 `••••••`，保護個人資產隱私。

### 3.2 跨裝置雙動線設計 (Desktop + Mobile PWA)

| 裝置 | 導覽架構 | 核心使用情境 |
| :--- | :--- | :--- |
| **桌機版 (`>= 1024px`)** | 左側可收合 Sidebar + 頂部操作列 (`⌘K` 快速記帳、`P` 隱私模式、AI 抽屜開關) | 深度分析多月花費圖表、對帳、管理貸款與薪資覆寫、檢視台美股投資組合與 AI 長篇健檢 |
| **手機版 PWA (`< 1024px`)** | 底部固定導覽列（總覽 / 記帳 / 收支 / 股票 / 更多）+ 中央突出 **`+` 懸浮按鈕 (FAB)** | 外出消費當下點擊 `+` 彈出 Bottom Sheet 快速記帳抽屜（內建金額大鍵盤、常用類別九宮格、常用標籤膠囊），**3 秒完成一筆花費紀錄** |

---

## 4. 核心頁面版面與互動設計 (Page Wireframes)

### 4.1 每日花費與分析頁 (`/expenses`)
- **頂部時間與篩選列**：
  - 左側：**年月快速切換器** (`◀ 2026 年 12 月 ▶`) ＋ 快速區間按鈕（本月、上月、近 30 天、今年）＋ **自訂日期區間選擇器** (`YYYY-MM-DD ~ YYYY-MM-DD`)。
  - 右側：類別多選、Tag 標籤多選（支援 `AND/OR` 切換）、關鍵字搜尋，以及 **`✨ AI 診斷本月花費`** 一鍵按鈕。
- **上半部視覺化區（2 欄式）**：
  - 左：類別佔比環圈圖（Donut Chart，點擊任一類別自動過濾下方明細表）。
  - 右：每日/每月花費長條趨勢圖 ＋ KPI 摘要卡（總花費、日均花費、較上期 MoM%）。
- **下半部明細區**：
  - 依日期分組的交易列表（顯示類別圖示、備註、彩色 Tag 膠囊、幣別與金額），支援行內快速編輯與刪除。

### 4.2 固定開銷與彈性收入頁 (`/cashflow`)
- **頂部現金流公式橫幅**：
  - 視覺化呈現：`當月實領總收入` − `固定開銷` − `每日變動花費` ＝ **`本月淨儲蓄 (儲蓄率 %)`**。
- **左欄 — 當月收入與彈性調整**：
  - 顯示本業薪資基準（月薪制 / 年薪拆算），點擊 **`調整本月實領`** 開啟彈窗，可動態新增/刪除加減項（如 `+ 加班費`、`- 請假扣薪`、`+ 績效獎金`），即時重算實領總額。
- **右欄 — 固定開銷與貸款卡片**：
  - 區分「貸款類（顯示進度條：如車貸已繳 24/60 期、剩餘本金）」與「訂閱/固定支出類」，並標示本月是否已自動入帳。

### 4.3 股票投資組合與個股詳情頁 (`/stocks`, `/stocks/[symbol]`)
- **投資組合總覽 (`/stocks`)**：
  - 頂部資產卡：總投入成本、總市值（自動依最新匯率換算為主幣別）、總未實現損益與總報酬率、當日漲跌；旁附「最新收盤同步時間」與「手動更新報價」按鈕。
  - 市場篩選 Tab：`全部` / `台股 (TW)` / `美股 (US)`，右側提供 **`✨ AI 持股健檢`** 按鈕。
  - 持股明細表：代號、名稱、股數、均價、現價、當日漲跌幅、市值、未實現損益與報酬率。
- **個股詳情頁 (`/stocks/[symbol]`)**：
  - 顯示個人持有成本線與歷史收盤走勢圖（ECharts）、買賣與配息歷史時間軸。
  - 頁面顯眼處提供 **`✨ AI 個股新聞與財報簡報`** 按鈕，點擊後立即喚起右側 AI 抽屜分析該標的。

---

## 5. 混合式 AI Copilot 互動設計

- **右側滑出式抽屜 (`AICopilotDrawer`)**：
  - 桌機寬度 `440px`（手機滿版 Sheet），開啟時不中斷使用者瀏覽當前圖表或持股。
  - 支援 **Context 注入**：從個股頁點擊一鍵按鈕時，自動在抽屜頂部顯示情境標籤（如 `目前分析：2330.TW 台積電`），並即時呼叫對應 Quick Action SSE 端點。
  - **Tool Calling 視覺回饋**：當後端推播 `event: tool_start` 時，在訊息氣泡上方顯示動態載入膠囊（例：`🔍 正在讀取近 3 個月花費統計...` / `🌐 正在檢索台積電最新財報與新聞...`），完成後收合為綠色勾選狀態。
- **專屬全頁模式 (`/ai`)**：
  - 點擊抽屜右上角「展開全頁」即可帶著目前 `conversation_id` 無縫跳轉至 `/ai`，提供左側歷史對話列表與寬版 Markdown 表格/報表閱讀體驗。
  - 每則 AI 回覆底部顯示該次請求消耗的 Token 數（Prompt / Output）與投資免責聲明提示。
