// @vitest-environment jsdom
import { it, expect, vi, beforeEach, afterEach } from "vitest";
import { effectScope } from "vue";
import { createPinia, setActivePinia } from "pinia";
import { AxiosError, CanceledError } from "axios";
import {
  get,
  http,
  token,
  expire,
  download,
  useAction,
  ApiError,
} from "../src/api";
import { useAuth } from "../src/auth";
import { useTaskPolling } from "../src/useTaskPolling";
import { streamChat } from "../src/sse";
import type { ChatRequest } from "../src/types";
const original = http.defaults.adapter;
beforeEach(() => {
  setActivePinia(createPinia());
  expire();
});
afterEach(() => {
  http.defaults.adapter = original;
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});
it.each(["ECONNABORTED", "ERR_NETWORK", "ERR_CANCELED"])(
  "安全处理 %s",
  async (code) => {
    http.defaults.adapter = async (c) => {
      throw code === "ERR_CANCELED"
        ? new CanceledError()
        : new AxiosError("sensitive", code, c);
    };
    await expect(get("/")).rejects.toMatchObject({
      message:
        code === "ERR_CANCELED"
          ? "已停止"
          : code === "ERR_NETWORK"
            ? "网络异常"
            : "请求超时",
    });
  },
);
it("登录、恢复、退出", async () => {
  const value = crypto.randomUUID();
  http.defaults.adapter = async (config) => {
    if (config.url != "/auth/login")
      expect(config.headers.Authorization === "Bearer " + value).toBe(true);
    return {
      config,
      headers: {},
      status: 200,
      statusText: "",
      data: {
        code: 0,
        data:
          config.url === "/auth/login"
            ? { access_token: value }
            : { role: "admin" },
      },
    };
  };
  const auth = useAuth();
  await auth.login("tester", crypto.randomUUID());
  expect(auth.admin).toBe(true);
  auth.user = undefined;
  await auth.restore();
  expect(auth.admin).toBe(true);
  await auth.logout();
  expect(sessionStorage.getItem("jwt")).toBeNull();
  expect(auth.user).toBeUndefined();
});
it("登录失败", async () => {
  http.defaults.adapter = async (config) => {
    throw new AxiosError("", undefined, config, undefined, {
      config,
      status: 401,
      statusText: "",
      headers: {},
      data: { code: 10002 },
    });
  };
  await expect(
    useAuth().login("tester", crypto.randomUUID()),
  ).rejects.toMatchObject({ code: 10002, status: 401 });
  expect(token.value).toBe("");
});
it.each(["json", "csv"])("下载与释放 %s", async (format) => {
  vi.useFakeTimers();
  const name = "inspection-10." + format;
  http.defaults.adapter = async (config) => ({
    config,
    status: 200,
    statusText: "",
    headers: { "content-disposition": "attachment; filename=" + name },
    data: new Blob(["测试"]),
  });
  const release = vi.fn();
  vi.stubGlobal("URL", {
    createObjectURL: () => "blob:test",
    revokeObjectURL: release,
  });
  const click = vi
    .spyOn(HTMLAnchorElement.prototype, "click")
    .mockImplementation(function (this: HTMLAnchorElement) {
      expect(this.download).toBe(name);
    });
  await download(10, format);
  expect(click).toHaveBeenCalledOnce();
  vi.advanceTimersByTime(1000);
  expect(release).toHaveBeenCalledWith("blob:test");
});
it("重复提交与卸载", async () => {
  const scope = effectScope(),
    action = scope.run(useAction)!;
  let signal: AbortSignal | undefined;
  const fn = vi.fn(async (s: AbortSignal) => {
    signal = s;
    await Promise.resolve();
  });
  const first = action.run(fn);
  await action.run(fn);
  scope.stop();
  await first;
  expect(signal?.aborted).toBe(true);
  expect(fn).toHaveBeenCalledOnce();
  expect(action.busy.value).toBe(false);
});
it("遵守 Retry-After", async () => {
  vi.useFakeTimers();
  const load = vi
    .fn()
    .mockRejectedValueOnce(new ApiError(429, 10029, 8))
    .mockResolvedValue({ status: "completed" });
  const scope = effectScope();
  scope.run(() => useTaskPolling(load));
  await vi.advanceTimersByTimeAsync(7999);
  expect(load).toHaveBeenCalledOnce();
  await vi.advanceTimersByTimeAsync(1);
  expect(load).toHaveBeenCalledTimes(2);
  scope.stop();
});
it("取消 fetch 并传播信号", async () => {
  const ctl = new AbortController();
  vi.stubGlobal(
    "fetch",
    vi.fn(
      (_: string, options: RequestInit) =>
        new Promise((_, reject) =>
          options.signal?.addEventListener("abort", () =>
            reject(options.signal?.reason),
          ),
        ),
    ),
  );
  const response = streamChat({} as ChatRequest, ctl.signal, vi.fn(), vi.fn());
  ctl.abort();
  await expect(response).rejects.toMatchObject({ name: "AbortError" });
});
it("SSE 首帧前异常", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async () =>
      Response.json(
        { code: 10029 },
        { status: 429, headers: { "Retry-After": "9" } },
      ),
    ),
  );
  await expect(
    streamChat(
      {} as ChatRequest,
      new AbortController().signal,
      vi.fn(),
      vi.fn(),
    ),
  ).rejects.toMatchObject({ status: 429, code: 10029, retry: 9 });
});
