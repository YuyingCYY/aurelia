# Aurelia — 個人智慧資產管理系統

**Aurelia** 是一套以高隱私、高自動化與 AI 智慧分析為核心的個人全資產管理平台，整合每日花費追蹤、固定收支/貸款管理、台/美股自動化投資組合，以及基於 Gemini BYOK 的 AI Agent 助理。

## 技術架構總覽
- **Backend**: Go 1.23+ (Gin/Echo)、`sqlc` + `pgx/v5`、`shopspring/decimal`、Asynq、Google Gen AI SDK (`google.golang.org/genai`)
- **Frontend**: Next.js 15 (App Router)、TypeScript、Tailwind CSS v4、shadcn/ui、TanStack Query、Apache ECharts
- **Infrastructure**: PostgreSQL 16+、Redis 7+、Docker Compose、Caddy

## 系統設計文件
完整系統設計請參閱 [docs/README.md](./docs/README.md)：
- [01. 系統架構、技術選型與資安設計](./docs/01-architecture-and-tech-stack.md)
- [02. 完整功能規格書](./docs/02-functional-specifications.md)
- [03. 資料庫設計 (PostgreSQL Schema)](./docs/03-database-schema.md)
- [04. API 規格設計 (REST & SSE)](./docs/04-api-specification.md)
- [05. 自動化排程引擎設計](./docs/05-automation-and-scheduler.md)
- [06. AI Agent 與 Skills 架構 (Gemini BYOK)](./docs/06-ai-agent-and-skills.md)
- [07. 前端串接架構與 UI/UX 設計規範](./docs/07-frontend-and-ui-design.md)
- [08. 開發執行指南、測試完整性清單與 Git 協作規範](./docs/08-development-and-qa-guide.md)
