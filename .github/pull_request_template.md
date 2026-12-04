## 摘要 (Summary)
<!-- 簡述本 PR 完成的功能切片、修復的問題，並標明對應 docs/08-development-and-qa-guide.md 的 PR 編號（例如 PR 1.1） -->
- 對應階段 / 切片：
- 變更重點：

## 變更類型 (Type of Change)
- [ ] `feat`: 新功能切片
- [ ] `fix`: Bug 修復或邊緣問題修補
- [ ] `test`: 測試補齊或 E2E 腳本
- [ ] `refactor`: 結構重構（不改變外部行為）
- [ ] `chore` / `ci`: 基礎設施、依賴、CI 設定
- [ ] `docs`: 文件更新

## 核心工程紅線檢查 (Non-Negotiable Checks)
- [ ] **金融精度**：所有金額／股數／匯率皆使用 `shopspring/decimal` 與 `NUMERIC`，無 `float` 運算
- [ ] **租戶隔離**：所有業務查詢／寫入皆強制由 Auth Middleware 注入 `user_id`（無 IDOR 風險）
- [ ] **隱私與安全**：無明文密碼、無明文 API Key 落地或印入 Log，AI Tool Output 不含 PII
- [ ] **冪等性**（若涉及排程）：具備分散式鎖與冪等防重機制

## 測試完整性清單 (Testing Checklist)
- [ ] **L1 單元測試**：核心邏輯已補齊單元測試並通過 (`go test -race` / `pnpm test:unit`)
- [ ] **L2 邊緣測試**：已覆蓋本模組相關金融／日曆時區／資安／容錯邊界案例
- [ ] **L3 整合測試**：已於真實 PostgreSQL / Redis 驗證 Migration、`sqlc` 或 API 鏈路（如適用）
- [ ] **L4 前端與 E2E**：TypeScript 型別檢查、Lint、OpenAPI 型別同步通過；Phase 收尾已通過 Playwright E2E（如適用）

## 同步與發版檢查 (Sync & DoD)
- [ ] 若更動 Schema 或 API，已同步更新 Migration、`sqlc` 生成檔與 `docs/03`、`docs/04`
- [ ] 確認本 PR 僅包含單一功能切片，Commit 符合 Conventional Commits，預備使用 **Squash & Merge**
