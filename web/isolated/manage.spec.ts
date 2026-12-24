import { test, expect } from "@playwright/test";
import { randomUUID } from "node:crypto";
test("隔离环境管理表单和个人密码", async ({ page: p }) => {
  const origin = "http://127.0.0.1:48088",
    pw = process.env.ISOLATED_SECRET!;
  if (!pw) throw Error("请通过隔离测试脚本执行");
  const button = (name: string) => p.getByRole("button", { name, exact: true });
  const nav = (name: string) =>
    p.locator('aside a[href="/' + name + '"]').click();
  const drawer = p.locator(".el-drawer:visible");
  const field = (label: string) => drawer.getByLabel(label, { exact: true });
  const name = "demo" + randomUUID().slice(0, 6);
  async function sign(user: string, value: string) {
    await p.goto(origin + "/login");
    await p.getByPlaceholder("请输入用户名").fill(user);
    await p.locator("input[type=password]").fill(value);
    await button("登录").click();
    await p.waitForURL(origin + "/");
  }
  p.setDefaultTimeout(5000);
  p.on("dialog", (d) => d.accept());
  async function save() {
    const response = p.waitForResponse((r) =>
      ["POST", "PUT"].includes(r.request().method()),
    );
    await button("保存").click();
    expect((await response).status()).toBe(200);
    await drawer.waitFor({ state: "hidden" });
  }
  await sign("admin", pw);
  await nav("budget");
  await p.getByLabel("累计上限（元）").fill("0.01");
  await p.getByLabel("Token 上限").fill("1000");
  await button("保存授权").click();
  await p.locator(".el-message-box .el-button--primary").click();
  await expect(p.getByText("已保存授权")).toBeVisible();
  await nav("audit");
  await p.getByPlaceholder("操作、资源类型或请求 ID").fill("quota.update");
  await button("精确查询").click();
  await expect(p.locator("tbody tr")).toHaveCount(1);
  await expect(p.locator("tbody")).toContainText("quota.update");
  await nav("users");
  await button("＋ 新增").click();
  await field("用户名").fill(name);
  const initial = randomUUID();
  await field("初始密码").fill(randomUUID());
  await save();
  const user = p.locator("tbody tr").filter({ hasText: name });
  await user.getByText("编辑").click();
  await field("昵称").fill("隔离测试");
  await save();
  await user.getByText("禁用").last().click();
  await user.getByRole("button", { name: "启用" }).click();
  await user.getByText("重置密码").click();
  await field("新密码").fill(initial);
  await save();
  for (const kind of ["providers", "models"]) {
    await nav(kind);
    await button("＋ 新增").click();
    await field("名称").fill(name);
    if (kind === "providers") await field("授权地址").fill("http://mock:9090");
    else {
      await field("模型编码").fill(name);
      await field("展示名称").fill(name);
    }
    await save();
    const row = p.locator("tbody tr").filter({ hasText: name });
    await row.getByText("编辑").click();
    await field("说明").fill("临时验证");
    await save();
    await row.getByRole("button", { name: "启用" }).click();
    await row.getByRole("button", { name: "禁用" }).click();
    await row.getByRole("button", { name: "启用" }).waitFor();
    await row.getByText("删除").click();
    await expect(row).toHaveCount(0);
    if (kind === "providers") {
      const local = p.locator("tbody tr").filter({ hasText: "Local Mock" });
      await local.getByText("同步").click();
      await drawer.locator("dd").first().waitFor();
      await p.keyboard.press("Escape");
    }
  }
  await p.getByTitle("退出登录").click();
  await p.waitForURL("**/login");
  await sign(name, initial);
  await nav("profile");
  const next = randomUUID();
  await p.getByLabel("当前密码").fill(initial);
  await p.getByLabel("新密码").fill(next);
  await p.getByLabel("确认密码").fill(next);
  await button("修改密码").click();
  await p.waitForURL("**/login");
  await sign(name, next);
});
