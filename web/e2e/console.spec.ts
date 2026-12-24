import { test, expect } from "@playwright/test";
test("登录页面", async ({ page }) => {
  await page.goto("http://127.0.0.1:8088/login");
  await expect(page.getByText("登录控制台")).toBeVisible();
});
