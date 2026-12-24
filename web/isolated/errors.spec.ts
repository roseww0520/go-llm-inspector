import { test, expect } from "@playwright/test";
import { randomUUID } from "node:crypto";
test("独立 MySQL / Redis / Mock 异常验收", async ({ page, request }) => {
  const host = "http://127.0.0.1:48088",
    base = host + "/api/v1";
  const password = process.env.ISOLATED_SECRET;
  if (!password) throw Error("请使用隔离启动脚本");
  const user = "tester" + randomUUID().slice(0, 6);
  let token = "";
  async function api(
    path: string,
    method = "GET",
    data?: object,
    status = 200,
  ) {
    const r = await request.fetch(base + path, {
      method,
      data,
      headers: token ? { Authorization: "Bearer " + token } : {},
    });
    expect(r.status(), path).toBe(status);
    return (await r.json()).data;
  }
  const login = (username: string) =>
    api("/auth/login", "POST", { username, password });
  token = (await login("admin")).access_token;
  const provider = await api("/admin/providers", "POST", {
    name: "Local Mock",
    protocol: "openai_compatible",
    base_url: "http://mock:9090",
    enabled: true,
    timeout_ms: 30000,
  });
  expect(provider.is_mock).toBe(true);
  const path = "/admin/providers/" + provider.id;
  expect((await api(path + "/sync-models", "POST")).added).toBe(3);
  const models = await api("/models");
  const input = {
    model_id: models[0].id,
    messages: [{ role: "user", content: "isolated" }],
    timeout_ms: 5,
  };
  await api("/chat", "POST", input, 504);
  for (const [url, code] of [
    [path, 409],
    ["/admin/models/" + models[0].id, 404],
  ] as const) {
    await api(url + "/status", "PATCH", { enabled: false });
    await api("/chat", "POST", input, code);
    await api(url + "/status", "PATCH", { enabled: true });
  }
  await api("/admin/users", "POST", { username: user, password, role: "user" });
  const task = await api(
    "/tasks",
    "POST",
    {
      name: "isolated cancel",
      model_ids: models.map((m: { id: number }) => m.id),
      case_codes: ["stream_basic", "chat_basic", "chat_multi_turn"],
      concurrency: 1,
    },
    202,
  );
  async function sign(name: string) {
    await page.goto(host + "/login");
    await page.getByPlaceholder("请输入用户名").fill(name);
    await page.locator("input[type=password]").evaluate((e, v) => {
      (e as HTMLInputElement).value = v;
      e.dispatchEvent(new Event("input"));
    }, password!);
    await page.getByRole("button", { name: "登录", exact: true }).click();
    await page.waitForURL(host + "/");
  }
  await sign("admin");
  await page.goto(host + "/tasks/" + task.task_id);
  page.once("dialog", (d) => d.accept());
  await page.getByRole("button", { name: "取消任务" }).click();
  await expect(page.locator("main .badge")).toContainText("已取消");
  await page.getByTitle("退出登录").click();
  await page.waitForURL("**/login");
  await page.getByPlaceholder("请输入用户名").fill(user);
  await page.locator("input[type=password]").fill(randomUUID());
  await page.getByRole("button", { name: "登录", exact: true }).click();
  await expect(page.locator("form .warn")).toContainText("账号密码错误");
  await sign(user);
  await page.goto(host + "/users");
  await expect(page.locator("h1")).toContainText("403");
  const denied = page.waitForResponse((r) =>
    r.url().endsWith("/tasks/" + task.task_id + "/progress"),
  );
  await page.goto(host + "/tasks/" + task.task_id);
  expect((await denied).status()).toBe(404);
  await expect(page.locator("main .warn")).toContainText("资源不存在");
  await page.context().setOffline(true);
  await page.getByText(/网络已断开/).waitFor();
  await page.context().setOffline(false);
  token = (await login(user)).access_token;
  await api("/admin/users", "GET", undefined, 403);
  let limited = false;
  for (let i = 0; i < 26; i++) {
    const r = await request.get(base + "/models", {
      headers: { Authorization: "Bearer " + token },
    });
    if (r.status() === 429) {
      expect(Number(r.headers()["retry-after"])).toBeGreaterThan(0);
      limited = true;
      break;
    }
    expect(r.status()).toBe(200);
  }
  expect(limited).toBe(true);
  await page.waitForTimeout(21000);
  await page.reload();
  await page.waitForURL(
    (u) =>
      u.pathname === "/login" &&
      u.searchParams.get("next") === "/tasks/" + task.task_id,
  );
  await expect(page.getByText("登录控制台")).toBeVisible();
});
