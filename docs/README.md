# Aurelia — 個人智慧資產管理系統設計文件 (System Design Document)

> **系統名稱**：**Aurelia** (源自拉丁文 *Aureus*，象徵價值、清晰與穩健增長)  
> **文件版本**：v1.0.0  
> **目標讀者**：後端工程師、前端工程師、系統架構師  
> **設計定位**：高隱私、高自動化、結合 AI Agent 的個人全資產管理與投資分析平台

---

## 1. 系統願景與核心目標

**Aurelia** 旨在解決個人記帳繁瑣、收支與投資分散在不同 App、以及缺乏宏觀財務洞察的痛點。系統以「**安全優先、自動化記帳與報價、AI 按需分析**」為三大核心支柱：

1. **金融級隱私與安全**：個人資產與金鑰屬於高度敏感資料，全系統採用嚴格身分驗證（JWT + 2FA）、敏感欄位靜態加密（AES-256-GCM）與完整稽核日誌。
2. **高度自動化流程**：
   - 固定開銷（車貸、房貸、訂閱）與固定薪資每月自動入帳，並保留當月彈性微調空間。
   - 排程自動抓取台股、美股收盤價與即時匯率，自動計算持倉成本、未實現損益、漲跌幅與每日資產淨值曲線。
3. **AI 智慧助理（BYOK + Skills 架構）**：
   - 使用者可綁定自己的 **Gemini API Key**。
   - 透過模組化的 **Skills（工具集）**，在使用者主動提問或點擊「一鍵分析」時，結合真實帳務、持倉數據與外部財經新聞，提供個人化消費診斷與持股情報簡報。

---

## 2. 設計文件導覽 (Document Index)

本設計文件拆分為以下 8 份模組化文件，工程師可依負責領域直接查閱：

| 編號 | 文件名稱 | 內容摘要 |
| :--- | :--- | :--- |
| **01** | [01-architecture-and-tech-stack.md](./01-architecture-and-tech-stack.md) | 系統整體架構圖、最終技術選型 (Go + Next.js + PostgreSQL + Redis)、資安與驗證架構、1GB RAM 部署調校 |
| **02** | [02-functional-specifications.md](./02-functional-specifications.md) | 核心功能規格（記帳/標籤、固定收支、台美股管理）與**額外建議之進階功能**（淨資產儀表板、預算預警、多帳戶、多幣別） |
| **03** | [03-database-schema.md](./03-database-schema.md) | PostgreSQL 關聯式資料庫 ER 圖、完整資料表 Schema、金融精度規範 (`NUMERIC`)、索引設計 |
| **04** | [04-api-specification.md](./04-api-specification.md) | RESTful API 規格、統一回應格式、錯誤碼定義、分頁與篩選參數、AI 串流 (SSE) 介面 |
| **05** | [05-automation-and-scheduler.md](./05-automation-and-scheduler.md) | 排程引擎設計：台/美股收盤價抓取策略、外部公開資料源、匯率同步、固定收支自動入帳與資產快照 |
| **06** | [06-ai-agent-and-skills.md](./06-ai-agent-and-skills.md) | Gemini AI Agent 整合架構、Skill/Tool Registry 定義、對話與一鍵分析流程、隱私與安全護欄 |
| **07** | [07-frontend-and-ui-design.md](./07-frontend-and-ui-design.md) | 前端串接架構 (Caddy 同源分流、OpenAPI 型別同步、SSE)、狀態管理、跨裝置 PWA 動線、UI 設計系統與 AI 抽屜互動 |
| **08** | [08-development-and-qa-guide.md](./08-development-and-qa-guide.md) | 開發執行指南：GitHub Flow 分支與 PR 推發規範、Phase 0–4 PR 級距 TODO 清單、四層測試完整性清單（單元／邊緣／整合／E2E）與 CI DoD |

---

## 3. 分階段開發路線圖 (Phased Roadmap)

為降低初期開發風險並快速交付可用版本，採用四階段迭代（MVP → 自動化 → AI 智慧化 → 延伸增強），各階段之 PR 級距實作 TODO 與測試驗收標準請見 [08-development-and-qa-guide.md](./08-development-and-qa-guide.md)：

```mermaid
flowchart LR
    P1["Phase 1: Core MVP\n(4-6 週)"] --> P2["Phase 2: Automation & Wealth\n(4 週)"]
    P2 --> P3["Phase 3: AI Agent & Insights\n(3-4 週)"]
    P3 --> P4["Phase 4: Growth & Localization\n(2-3 週)"]

    subgraph Phase1 [核心帳務與安全]
        A1[帳號驗證 JWT + 2FA]
        A2[多帳戶 / 轉帳 + 每日花費與標籤]
        A3[年月與區間篩選 + 基礎圖表]
        A4[固定開銷與月薪/年薪覆寫]
    end

    subgraph Phase2 [股票與自動化引擎]
        B1[台/美股交易 CRUD 與損益計算]
        B2[台美股收盤價 + 多幣別匯率排程]
        B3[固定收支自動入帳排程]
        B4[總淨資產儀表板 + 站內預算預警]
    end

    subgraph Phase3 [AI 智慧分析]
        C1[Gemini BYOK 金鑰安全管理]
        C2[AI Chat + Tool Calling 引擎]
        C3[消費分析 / 持股檢視 Skills]
        C4[個股新聞與財報一鍵簡報]
    end

    subgraph Phase4 [延伸增強與在地化]
        D1[CSV / Excel 匯出與帳單匯入]
        D2[財務目標與緊急預備金追蹤]
        D3[拍收據照片自動記帳 OCR]
        D4[外部推播通知與台灣發票載具]
    end
```

### 階段里程碑重點
- **Phase 1 (Core MVP)**：完成安全底座、多帳戶與帳戶間轉帳、每日記帳（含預設類別與 Tag）、靈活的時間區間查詢與視覺化圖表、以及固定開銷/收入管理，達到可日常記帳的標準。
- **Phase 2 (Automation & Wealth)**：導入背景排程引擎，完成台/美股持倉管理、收盤價自動同步、多幣別匯率換算、固定開銷自動產生帳目，並上線「總淨資產儀表板」與站內預算預警。
- **Phase 3 (AI Agent & Insights)**：串接使用者自帶的 Gemini API Key，實作四大核心 Skills（花費診斷、現金流評估、持股健檢、個股即時新聞與財報簡報），並提供對話與一鍵分析按鈕。
- **Phase 4 (Growth & Localization)**：補齊 CSV/Excel 匯出入、財務目標／緊急預備金追蹤、基於 Gemini Multimodal 的拍收據自動記帳，以及選配的外部預警推播（Telegram/Discord/Email）與台灣電子發票載具。
