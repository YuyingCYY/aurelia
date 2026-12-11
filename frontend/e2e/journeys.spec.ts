import { expect, test, type BrowserContext, type Page } from "@playwright/test";

function uniqueEmail(): string {
  const rand = Math.random().toString(36).slice(2, 8);
  return `e2e-${Date.now()}-${rand}@example.com`;
}

test.describe.serial("Aurelia Critical User Journeys (L4 E2E)", () => {
  let context: BrowserContext;
  let page: Page;
  const email = uniqueEmail();
  const password = "Str0ngE2E@Password1";

  test.beforeAll(async ({ browser }) => {
    context = await browser.newContext({ viewport: { width: 1280, height: 800 } });
    page = await context.newPage();
  });

  test.afterAll(async () => {
    await context.close();
  });

  test("Journey 1: Auth Guard, Register, Privacy Blur (P), Sign Out & Re-login", async () => {
    // 1. Unauthenticated access redirects to /login
    await page.goto("/");
    await expect(page).toHaveURL(/\/login$/);

    // 2. Register fresh user -> lands on dashboard
    await page.goto("/register");
    await page.locator("#displayName").fill("E2E User");
    await page.locator("#email").fill(email);
    await page.locator("#password").fill(password);
    await page.getByRole("button", { name: "註冊帳號" }).click();

    await expect(page).toHaveURL(/\/$/);
    await expect(page.getByRole("heading", { name: "總淨資產儀表板" })).toBeVisible();

    // 3. Privacy blur shortcut 'p' toggles blur on money amounts
    const firstAmount = page.getByTestId("money-amount").first();
    await expect(firstAmount).toHaveAttribute("data-blurred", "false");
    await page.keyboard.press("p");
    await expect(firstAmount).toHaveAttribute("data-blurred", "true");
    await page.keyboard.press("P");
    await expect(firstAmount).toHaveAttribute("data-blurred", "false");

    // 4. Sign out -> returns to /login -> re-login succeeds
    await page.getByRole("button", { name: "登出" }).first().click();
    await expect(page).toHaveURL(/\/login$/);

    await page.locator("#email").fill(email);
    await page.locator("#password").fill(password);
    await page.getByRole("button", { name: "登入" }).click();
    await expect(page).toHaveURL(/\/$/);
    await expect(page.getByRole("heading", { name: "總淨資產儀表板" })).toBeVisible();
  });

  test("Journey 2: Daily Expense Quick-Add, Clean Money Format & Delete", async () => {
    await page.goto("/expenses");
    await page.getByRole("button", { name: "快速記帳" }).click();

    await page.getByPlaceholder("金額（例：250.50）").fill("1250");
    await page.getByPlaceholder("備註（選填）").fill("E2E 午餐拉麵");
    await page.getByRole("button", { name: "儲存交易" }).click();

    // Verify formatted integer TWD 1,250 and note appear
    await expect(page.getByText("E2E 午餐拉麵")).toBeVisible();
    await expect(page.getByText("TWD 1,250").first()).toBeVisible();

    // Delete the expense
    await page.getByRole("button", { name: "刪除交易" }).first().click();
    await expect(page.getByText("E2E 午餐拉麵")).toBeHidden();
  });

  test("Journey 3: Fixed Income Profile Creation on /cashflow", async () => {
    await page.goto("/cashflow");
    await page.locator("#prof-name").fill("E2E 本業月薪");
    await page.locator("#prof-amount").fill("68000");
    await page.getByRole("button", { name: "新增固定收入" }).click();

    await expect(page.getByText("E2E 本業月薪").first()).toBeVisible();
    await expect(page.getByText("TWD 68,000").first()).toBeVisible();
  });

  test("Journey 4: Taiwan Stock Auto-.TW Normalization & Portfolio Display", async () => {
    await page.goto("/stocks");
    await page.getByRole("button", { name: "新增交易紀錄" }).click();

    await page.locator("#stock-symbol").fill("2330");
    await page.locator("#stock-name").fill("台積電");
    await page.locator("#stock-shares").fill("100");
    await page.locator("#stock-price").fill("1000");
    await page.getByRole("button", { name: "儲存交易" }).click();

    // Auto-normalized to 2330.TW in holdings table
    await expect(page.getByText("2330.TW").first()).toBeVisible();
    await expect(page.getByText("TWD 100,000").first()).toBeVisible();
  });

  test("Journey 5: Group Trip Greedy Settlement & Personal Ledger Sync", async () => {
    await page.goto("/trips");
    await page.locator("#trip-title").fill("E2E 東京賞楓");
    await page.locator("#trip-dest").fill("東京");
    await page.getByPlaceholder("輸入朋友名字後按 Enter 或點擊加入（例：小明、小美）").fill("小明");
    await page.getByRole("button", { name: "加入旅伴" }).click();
    await page.getByRole("button", { name: "建立旅程並開始記帳" }).click();

    await expect(page).toHaveURL(/\/trips\/.+$/);
    await expect(page.getByRole("heading", { name: "E2E 東京賞楓" })).toBeVisible();

    // Add shared hotel expense 6000 paid by Me
    await page.locator("#exp-title").fill("新宿飯店");
    await page.locator("#exp-amount").fill("6000");
    await page.getByRole("button", { name: "新增花費" }).click();

    // Live greedy preview shows 小明 -> 我 TWD 3,000
    await expect(page.getByText("新宿飯店")).toBeVisible();
    await expect(page.getByText("TWD 3,000").first()).toBeVisible();

    // Finalize settlement
    await page.getByRole("button", { name: "執行最終結算並保存紀錄" }).click();
    await expect(page.getByText("已結算歸檔")).toBeVisible();
    await expect(page.getByText("同步我的花費至個人帳本")).toBeVisible();

    // One-click sync my share to personal ledger
    await page.getByRole("button", { name: "一鍵入帳我的真實花費至個人帳本" }).click();
    await expect(page.getByText("前往每日花費檢視紀錄")).toBeVisible();
  });

  test("Journey 6: Mobile PWA Responsive Layout (390x844) & Quick-Add FAB", async () => {
    await page.setViewportSize({ width: 390, height: 844 });

    const mobileNav = page.locator('nav[aria-label="行動導覽"]');
    await expect(mobileNav).toBeVisible();

    await page.goto("/expenses");
    const fab = page.getByRole("button", { name: "快速新增花費" });
    await expect(fab).toBeVisible();
    await fab.click();
    await expect(page.getByRole("heading", { name: "新增交易紀錄" })).toBeVisible();
  });
});
