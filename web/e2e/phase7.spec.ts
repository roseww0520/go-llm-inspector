import { readFile } from "node:fs/promises";
import { test, expect } from "@playwright/test";
test("个人部署 · 额度、审计与真实调用确认", async ({ page: p }) => {
  test.skip(!process.env.PHASE7_UI, "使用 verify-phase7.ps1 执行");
  p.setDefaultTimeout(12000);
  const base = "http://127.0.0.1:8088";
  const errors: string[] = [];
  p.on("pageerror", (e) => errors.push(e.name));
  await p.goto(base + "/login");
  await p.getByPlaceholder("请输入用户名").fill(process.env.INSPECTOR_USER!);
  await p.locator("input[type=password]").evaluate((el, v) => {
    (el as HTMLInputElement).value = v;
    el.dispatchEvent(new Event("input"));
  }, process.env.INSPECTOR_PASSWORD!);
  await p.getByRole("button", { name: "登录", exact: true }).click();
  await p.waitForURL(base + "/");
  const shot = async (name: string) => {
    await p.waitForTimeout(300);
    expect(
      await p.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    ).toBe(true);
    await p.screenshot({
      path: "../docs/screenshots/phase7/" + name + ".png",
      fullPage: true,
    });
  };
  const nav = async (path: string) =>
    p.locator('aside a[href="/' + path + '"]').click();
  await p.getByText(/我的聊天趋势/).waitFor();
  await p.locator("canvas").first().waitFor();
  await shot("dashboard");
  await nav("budget");
  await expect(p.getByLabel("qwen-max 聊天")).toBeChecked();
  await shot("quota");
  await p.setViewportSize({ width: 390, height: 844 });
  await expect(p.locator("aside")).toBeHidden();
  await shot("quota-mobile");
  await p.setViewportSize({ width: 1440, height: 900 });
  await nav("audit");
  await p.getByPlaceholder("操作、资源类型或请求 ID").fill("quota.update");
  await p.getByText("精确查询").click();
  await p.locator("tbody").getByText("quota.update").first().waitFor();
  await shot("audit");
  await nav("create");
  await p.getByLabel("qwen-max · 百炼").check();
  await expect(p.getByLabel("并发数")).toHaveValue("1");
  await expect(p.getByLabel(/同意向北京百炼/)).not.toBeChecked();
  await nav("chat");
  await p.getByTestId("model").selectOption({ label: "qwen-max · 百炼" });
  const send = p.getByRole("button", { name: "发送", exact: true });
  await p.getByPlaceholder(/输入消息/).fill("Reply OK.");
  await expect(send).toBeDisabled();
  await shot("confirmation");
  await p.getByLabel(/确认本次将提示词/).check();
  await expect(send).toBeEnabled();
  if (process.env.PHASE7_REAL_SSE === "1") {
    const response = p.waitForResponse(
      (r) => r.url() === base + "/api/v1/chat",
      { timeout: 35000 },
    );
    await send.click();
    expect((await response).status()).toBe(200);
    await p.locator("article").getByText(/完成/).waitFor({ timeout: 35000 });
    await expect(p.getByLabel(/确认本次将提示词/)).not.toBeChecked();
    await shot("sse");
  }
  const id = Number(process.env.PHASE7_REPORT);
  if (Number.isSafeInteger(id) && id > 0) {
    await p.goto(base + "/reports/" + id);
    const btn = (name: string) => p.getByRole("button", { name, exact: true });
    await btn("模型对比").click();
    await expect(p.locator("tbody tr")).toHaveCount(3);
    await expect(p.locator("canvas")).toHaveCount(3);
    await shot("comparison");
    await btn("兼容性矩阵").click();
    await expect(p.locator("tbody button")).toHaveCount(27);
    await shot("matrix");
    for (const format of ["JSON", "CSV"]) {
      const dl = p.waitForEvent("download");
      await btn("导出 " + format).click();
      const file = await dl;
      const name = "inspection-" + id + "." + format.toLowerCase();
      expect(file.suggestedFilename()).toBe(name);
      const raw = await readFile(await file.path(), "utf8");
      expect(
        /authorization|secret_ref|api_key|password|bearer |\bsk-[a-z0-9]{16}/i.test(
          raw,
        ),
      ).toBe(false);
      if (format === "JSON") {
        const r = JSON.parse(raw);
        expect([
          r.models.length,
          r.total_count,
          r.actual_request_count,
        ]).toEqual([3, 27, 6]);
        console.log(
          "Selected report",
          r.passed_count,
          r.compatibility_score,
          r.total_tokens,
          r.duration_ms,
        );
      } else expect(raw.trim().split(/\r?\n/)).toHaveLength(28);
      await file.saveAs("../reports/" + name);
    }
  }
  expect(errors).toEqual([]);
});
