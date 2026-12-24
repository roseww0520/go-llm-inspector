import { test, expect } from "@playwright/test";
import { readFile } from "node:fs/promises";
import type {
  InspectionReport,
  AdminModel,
  Provider,
  CallLog,
} from "../src/types";
test("Local Mock 全流程", async ({ page: p }) => {
  const base = "http://127.0.0.1:8088";
  const issues: string[] = [];
  p.on("pageerror", (e) => issues.push(e.name));
  p.on("console", (m) => {
    if (["error", "warning"].includes(m.type()))
      issues.push(
        m.type() + " " + m.location().url.split("/").pop()?.split("?")[0],
      );
  });
  p.on("requestfailed", (r) => {
    if (!r.failure()?.errorText.includes("ABORTED"))
      issues.push("network " + r.method());
  });
  const shot = async (name: string) => {
    await p.waitForTimeout(320);
    expect(
      await p.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    ).toBe(true);
    await p.screenshot({
      path: "../docs/screenshots/phase6/" + name + ".png",
      fullPage: true,
    });
  };
  const btn = (name: string) => p.getByRole("button", { name, exact: true });
  const nav = async (path: string) => {
    await p.locator('aside a[href="/' + path + '"]').click();
  };
  await p.goto(base + "/login");
  await p.getByText("登录控制台").waitFor();
  await shot("01-login");
  const password = process.env.INSPECTOR_PASSWORD;
  if (!password) throw Error("使用 scripts/verify-phase6.ps1");
  await p.getByPlaceholder("请输入用户名").fill(process.env.INSPECTOR_USER!);
  await p.locator("input[type=password]").evaluate((el, value) => {
    (el as HTMLInputElement).value = value;
    el.dispatchEvent(new Event("input"));
  }, password);
  await btn("登录").click();
  await p.waitForURL(base + "/");
  await p.getByText(/管理员/).waitFor();
  await p.reload();
  await p.locator("canvas").first().waitFor();
  await shot("02-dashboard");
  for (const [width, height] of [
    [1920, 1080],
    [1366, 768],
    [1280, 720],
    [768, 1024],
    [390, 844],
    [1440, 900],
  ]) {
    await p.setViewportSize({ width, height });
    await p.waitForTimeout(100);
    expect(
      await p.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    ).toBe(true);
    expect(
      await p
        .locator("canvas")
        .first()
        .evaluate((c) => c.clientWidth > 0 && c.clientHeight > 0),
    ).toBe(true);
  }
  const result = async (path: string) =>
    (
      await (
        await p.waitForResponse(
          (r) => new URL(r.url()).pathname === "/api/v1/" + path && r.ok(),
        )
      ).json()
    ).data;
  const providers = result("admin/providers");
  await nav("providers");
  const service = ((await providers).items as Provider[]).filter(
    (p) => p.is_mock,
  );
  expect(
    service.length === 1 &&
      service[0].name === "Local Mock" &&
      service[0].enabled &&
      service[0].is_mock &&
      service[0].base_url === "http://mock:9090",
  ).toBe(true);
  await shot("03-provider-list");
  const models = result("admin/models");
  await nav("models");
  const catalog = ((await models).items as AdminModel[]).filter(
    (m) => m.provider_id === service[0].id,
  );
  const codes = ["mock-gpt", "mock-deepseek", "mock-qwen"];
  expect(catalog.map((m) => m.code).sort()).toEqual([...codes].sort());
  expect(catalog.every((m) => m.provider_id === service[0].id)).toBe(true);
  await shot("04-model-list");
  await p.locator("main select").last().selectOption("2");
  await expect(p.locator("tbody tr")).toHaveCount(2);
  await p.getByPlaceholder("搜索名称").fill("mock-gpt");
  await btn("查询 / 刷新").click();
  await expect(p.locator("tbody tr")).toHaveCount(1);
  await btn("详情").click();
  await p.locator(".el-drawer dd").first().waitFor();
  await p.keyboard.press("Escape");
  await nav("chat");
  const model = p.getByTestId("model"),
    input = p.getByPlaceholder(/输入消息/),
    toggle = p.getByRole("checkbox");
  await model.selectOption({ label: "mock-gpt" });
  await toggle.uncheck();
  await input.fill("你好，协议测试");
  const answer = result("chat");
  await btn("发送").click();
  const response = await answer;
  expect(response.usage.total_tokens).toBeGreaterThan(0);
  expect(response.metrics.duration_ms).toBeGreaterThan(0);
  await p.locator(".answer").waitFor();
  const jsonID = await p.locator(".metrics>div>div").last().innerText();
  expect(jsonID).toMatch(/^[a-f0-9]{32}$/);
  await shot("05-chat-playground");
  await btn("清空对话").click();
  await model.selectOption({ label: "mock-deepseek" });
  await toggle.check();
  // 观测浏览器实际收到的分片，不记录正文或请求头。
  await p.evaluate(() => {
    const native = window.fetch;
    const times: number[] = [];
    Object.assign(window, { times });
    window.fetch = async (...args) => {
      const r = await native(...args);
      if (!String(args[0]).endsWith("/chat") || !r.body) return r;
      const start = performance.now(),
        decoder = new TextDecoder();
      return new Response(
        r.body.pipeThrough(
          new TransformStream({
            transform(chunk, ctl) {
              const s = decoder.decode(chunk, { stream: true });
              if (s.includes("event: message") || s.includes("[DONE]"))
                times.push(Math.round(performance.now() - start));
              ctl.enqueue(chunk);
            },
          }),
        ),
        { headers: r.headers, status: r.status },
      );
    };
  });
  await input.fill("流式中文测试");
  await btn("发送").click();
  await p.locator(".answer").waitFor();
  expect(
    await p
      .locator(".answer")
      .innerText()
      .then((s) => s.includes("你好")),
  ).toBe(true);
  const times = await p.evaluate(
    () => Reflect.get(window, "times") as number[],
  );
  console.log("Nginx SSE relative ms", times);
  expect(times.length).toBeGreaterThan(1);
  expect(times.at(-1)! - times[0]).toBeGreaterThan(30);
  await expect(p.locator(".metrics")).toContainText("stop");
  const measures = await p.locator(".metrics>div>div").allTextContents();
  expect(Number(measures[1])).toBeGreaterThan(0);
  expect(Number(measures[5])).toBe(7);
  await shot("06-chat-streaming");
  await input.fill("取消测试");
  const started = p.waitForRequest((r) => r.url().endsWith("/api/v1/chat"));
  await btn("发送").click();
  await started;
  await p.waitForTimeout(50);
  await btn("停止生成").click();
  await p.getByText(/已停止/).waitFor();
  await p.waitForTimeout(450);
  const logs = result("call-logs");
  await nav("logs");
  const recent = (await logs).items as CallLog[];
  expect(
    recent.some(
      (r) =>
        r.request_id === jsonID &&
        !r.stream &&
        r.status === "success" &&
        r.total_tokens === response.usage.total_tokens,
    ),
  ).toBe(true);
  expect(
    recent.some(
      (r) =>
        r.request_id === measures.at(-1) &&
        r.stream &&
        r.status === "success" &&
        r.ttft_ms === Number(measures[1]),
    ),
  ).toBe(true);
  expect(
    recent[0].stream &&
      recent[0].model_code === "mock-deepseek" &&
      recent[0].status === "cancelled",
  ).toBe(true);
  expect(
    recent.some(
      (r: { model_code: string; status: string }) =>
        r.model_code === "mock-gpt" && r.status === "success",
    ),
  ).toBe(true);
  await shot("07-call-logs");
  await p.getByPlaceholder("请求 ID").fill(jsonID);
  await btn("查询 / 刷新").click();
  await expect(p.locator("tbody tr")).toHaveCount(1);
  await btn("详情").click();
  await expect(p.locator(".el-drawer:visible")).toContainText(jsonID);
  await p.keyboard.press("Escape");
  await nav("cases");
  await expect(p.locator("tbody tr")).toHaveCount(13);
  await shot("08-inspection-cases");
  await nav("create");
  for (const code of codes) await p.getByLabel(code, { exact: true }).check();
  for (const code of [
    "model_available",
    "chat_basic",
    "chat_multi_turn",
    "stream_basic",
    "stream_delta",
    "stream_done",
    "usage_basic",
    "usage_stream",
    "ttft",
    "latency",
  ])
    await p
      .locator("tr")
      .filter({ has: p.getByText(code, { exact: true }) })
      .getByRole("checkbox")
      .check();
  await p.getByPlaceholder("输入任务名称").fill("Local Mock · 三模型协议验收");
  await shot("09-create-task");
  await btn("请求预览").click();
  await p.getByText(/30 条断言 · 9 次预计请求/).waitFor();
  await shot("10-task-preview");
  const created = result("tasks");
  await btn("确认创建").click();
  const id = (await created).task_id;
  console.log("task", id);
  await p.locator(".el-progress").waitFor();
  await shot("12-task-progress");
  await expect(p.locator("main .badge").first()).toContainText("已完成", {
    timeout: 15000,
  });
  await expect(p.locator(".el-progress")).toContainText("100%");
  await nav("tasks");
  await p.getByText("Local Mock · 三模型协议验收").first().waitFor();
  await shot("11-task-list");
  await p
    .locator("tbody tr")
    .filter({ hasText: "三模型协议验收" })
    .first()
    .getByText("查看报告")
    .click();
  await p.waitForURL("**/reports/" + id);
  await p.locator("canvas").first().waitFor();
  await shot("13-inspection-report");
  await btn("模型对比").click();
  await expect(p.locator("tbody tr")).toHaveCount(3);
  await expect(p.locator("canvas")).toHaveCount(3);
  await shot("14-model-comparison");
  await btn("兼容性矩阵").click();
  await expect(p.locator("tbody button")).toHaveCount(30);
  await shot("15-compatibility-matrix");
  await p.locator("tbody button").first().click();
  await p.locator(".el-drawer dd").first().waitFor();
  await p.keyboard.press("Escape");
  for (const ext of ["JSON", "CSV"]) {
    const d = p.waitForEvent("download");
    await btn("导出 " + ext).click();
    const file = await d;
    expect(file.suggestedFilename()).toBe(
      "inspection-" + id + "." + ext.toLowerCase(),
    );
    const raw = await readFile(await file.path(), "utf8");
    if (ext === "JSON") {
      const r: InspectionReport = JSON.parse(raw);
      expect([
        r.models.length,
        r.results.length,
        r.actual_request_count,
        r.total_tokens,
        r.compatibility_score,
      ]).toEqual([3, 30, 9, 63, 100]);
      console.log(
        "report",
        r.duration_ms,
        r.avg_ttft_ms,
        r.p50_ms,
        r.p95_ms,
        r.total_tokens,
      );
    } else {
      expect(raw.startsWith("\ufeff任务编号")).toBe(true);
      const rows = raw
        .trim()
        .split(/\r?\n/)
        .slice(1)
        .map((s) => s.split(","));
      expect(rows).toHaveLength(30);
      expect(new Set(rows.map((r) => r[5])).size).toBe(3);
      expect(new Set(rows.map((r) => r[6])).size).toBe(9);
      expect(rows.reduce((n, r) => n + Number(r[15]), 0)).toBe(63);
    }
  }
  await btn("模型对比").click();
  await p.getByTitle("切换主题").click();
  await shot("16-dark-mode");
  await p.reload();
  await expect(p.locator("html")).toHaveClass("dark");
  await nav("profile");
  await p.getByText("账号信息").waitFor();
  await nav("status");
  await p.getByText("API 就绪").waitFor();
  await nav("users");
  await p.locator("tbody tr").first().waitFor();
  expect(issues).toEqual([]);
});
