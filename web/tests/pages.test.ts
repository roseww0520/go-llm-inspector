// @vitest-environment jsdom
import { afterEach, beforeEach, it, expect, vi } from "vitest";
import { mount, flushPromises, enableAutoUnmount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { http, expire } from "../src/api";
import Login from "../src/views/Login.vue";
import Chat from "../src/views/Chat.vue";
import Create from "../src/views/Create.vue";
import Report from "../src/views/Report.vue";
import Task from "../src/views/Task.vue";
import System from "../src/views/System.vue";
import Home from "../src/views/Home.vue";
import Records from "../src/views/Records.vue";
const { route, push } = vi.hoisted(() => ({
  route: { path: "/create", query: { model: "1" }, params: { id: "1" } },
  push: vi.fn(),
}));
vi.mock("vue-router", () => ({
  useRoute: () => route,
  useRouter: () => ({ push, replace: push }),
}));
enableAutoUnmount(afterEach);
const data: Record<string, unknown> = {};
const calls: string[] = [];
const stubs = {
  Chart: true,
  RouterLink: true,
  ElDrawer: true,
  ElPagination: true,
  ElProgress: true,
  ElSkeleton: true,
};
const options = { global: { stubs } };
beforeEach(() => {
  setActivePinia(createPinia());
  expire();
  calls.length = 0;
  const model = {
    id: 1,
    code: "test",
    support_stream: true,
    model_id: 1,
    model_code: "test",
    provider_name: "test",
    compatibility_score: 0,
  };
  const task = {
    id: 1,
    name: "example",
    status: "completed",
    progress: 100,
    total_count: 1,
    completed_count: 1,
  };
  const result = {
    id: 1,
    model_id: 1,
    case_code: "basic",
    case_name: "基础",
    status: "failed",
  };
  Object.assign(data, {
    "/models": [model],
    "/auth/login": { access_token: crypto.randomUUID() },
    "/auth/me": { role: "user" },
    "/inspection-cases": [
      {
        name: "基础",
        code: "basic",
        description: "",
        enabled: true,
        required: true,
        category: "basic",
      },
    ],
    "/tasks/preview": { groups: [], total_count: 1, estimated_requests: 1 },
    "/tasks": { task_id: 1, total: 1, items: [task] },
    "/tasks/1/progress": task,
    "/tasks/1/results": { items: [result], total: 1 },
    "/tasks/1/report": {
      ...task,
      models: [model],
      results: [result],
      executions: [],
      compatibility_score: 0,
    },
    "/tasks/1/comparison": { models: [model] },
    "/call-logs": {
      total: 1,
      items: [{ id: 1, total_tokens: 0, ttft_ms: 0, status: "success" }],
    },
    "/chat": {
      content: "<script>bad()</script> ![图片](https://example.invalid/x)",
      metrics: { ttft_ms: 0, duration_ms: 1 },
      usage: { total_tokens: 0 },
    },
  });
  http.defaults.adapter = async (config) => {
    calls.push(config.url!);
    return {
      config,
      status: 200,
      statusText: "",
      headers: {},
      data: { code: 0, data: data[config.url!] },
    };
  };
  HTMLElement.prototype.scrollIntoView = vi.fn();
});
afterEach(() => {
  vi.unstubAllGlobals();
  expire();
});
it("表单登录后清空密码并读取身份", async () => {
  const w = mount(Login, options);
  await w.findAll("input")[0].setValue("tester");
  await w.findAll("input")[1].setValue(crypto.randomUUID());
  await w.get("form").trigger("submit");
  await flushPromises();
  expect(calls).toEqual(["/auth/login", "/auth/me"]);
  expect(w.findAll("input")[1].element.value).toBe("");
});
it("预览与提交", async () => {
  route.path = "/create";
  const w = mount(Create, options);
  await flushPromises();
  await w.get("tbody input").setValue(true);
  await w.get('[placeholder="输入任务名称"]').setValue("example");
  await w
    .findAll("button")
    .find((b) => b.text() === "请求预览")!
    .trigger("click");
  await flushPromises();
  expect(w.text()).toContain("1 条断言");
  await w
    .findAll("button")
    .find((b) => b.text() === "确认创建")!
    .trigger("click");
  await flushPromises();
  expect(push).toHaveBeenCalledWith("/tasks/1");
});
it("固定温度模型隐藏滑块，切换回模拟模型后恢复可调", async () => {
  data["/models"] = [
    {
      id: 1,
      code: "kimi-k3.1-pro",
      external: true,
      can_chat: true,
      fixed_temperature: 1,
      max_output_tokens: 64,
      support_stream: true,
    },
    { id: 2, code: "mock-gpt", support_stream: true },
  ];
  const w = mount(Chat, options);
  await flushPromises();
  expect(w.text()).toContain("模型固定为 1.0");
  expect(w.find("input[type=range]").exists()).toBe(false);
  await w.get('[data-testid="model"]').setValue("2");
  expect(w.find("input[type=range]").exists()).toBe(true);
});
it("普通聊天安全渲染与重新生成", async () => {
  const w = mount(Chat, options);
  await flushPromises();
  await w.get("[type=checkbox]").setValue(false);
  await w.get(".conversation textarea").setValue("test");
  await w.get(".conversation .primary").trigger("click");
  await flushPromises();
  expect(w.get(".answer").text()).toContain("<script>");
  expect(w.find(".answer img,.answer script").exists()).toBe(false);
  await w
    .findAll("button")
    .find((b) => b.text() === "重新生成")!
    .trigger("click");
  await flushPromises();
  expect(calls.filter((c) => c === "/chat")).toHaveLength(2);
});
it("卸载时取消发出的流", async () => {
  let signal: AbortSignal | undefined;
  vi.stubGlobal(
    "fetch",
    vi.fn(
      (_: string, o: RequestInit) =>
        new Promise((_, reject) => {
          signal = o.signal!;
          signal.addEventListener("abort", () => reject(new Error()));
        }),
    ),
  );
  const w = mount(Chat, options);
  await flushPromises();
  await w.get(".conversation textarea").setValue("test");
  await w.get(".conversation .primary").trigger("click");
  w.unmount();
  expect(signal?.aborted).toBe(true);
});
it("零分报告与详情", async () => {
  const w = mount(Report, options);
  await flushPromises();
  expect(w.text()).toContain("0%");
  for (const tab of ["模型对比", "兼容性矩阵"]) {
    await w
      .findAll("button")
      .find((b) => b.text() === tab)!
      .trigger("click");
    expect(w.findAll("tbody tr")).toHaveLength(1);
  }
  await w.get("tbody button").trigger("click");
  expect(w.text()).toContain("失败");
});
it("任务进度与结果", async () => {
  const w = mount(Task, options);
  await flushPromises();
  expect(w.text()).toContain("example");
  expect(w.text()).toContain("基础");
});
it("最近统计保留零", async () => {
  const w = mount(Home, options);
  await flushPromises();
  expect(w.text()).toContain("TTFT 0.0 ms");
  expect(w.text()).toContain("已知 Token 0");
});
it("系统状态", async () => {
  route.path = "/status";
  const w = mount(System, options);
  await flushPromises();
  expect(w.text()).toContain("正常");
  expect(calls).toContain("/ready");
});
it("任务列表", async () => {
  route.path = "/tasks";
  const w = mount(Records, options);
  await flushPromises();
  expect(w.text()).toContain("example");
  await w.get("form").trigger("submit");
  await flushPromises();
  expect(calls).toEqual(["/tasks", "/tasks"]);
});
