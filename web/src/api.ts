import axios, { type AxiosRequestConfig } from "axios";
import { ref, onScopeDispose } from "vue";
import { ElMessage } from "element-plus";
import type { ApiResponse } from "./types";
export const base = "/api/v1";
export const token = ref(sessionStorage.getItem("jwt") || "");
export function expire() {
  token.value = "";
  sessionStorage.removeItem("jwt");
}
const messages: Record<number, string> = {
  400: "参数错误",
  401: "账号密码错误或登录已失效",
  403: "权限不足",
  404: "数据不存在",
  409: "状态冲突",
  429: "请求过多",
  500: "服务内部错误",
  502: "上游服务异常",
  503: "服务不可用",
  504: "请求超时",
};
export class ApiError extends Error {
  constructor(
    public status: number,
    public code = 0,
    public retry = 0,
    id = "",
    reason = "",
  ) {
    super(
      [
        reason || messages[status] || "网络或服务异常",
        retry ? "请在 " + retry + " 秒后重试" : "",
        /^[a-f0-9]{32}$/i.test(id) ? id : "",
      ]
        .filter(Boolean)
        .join(" · "),
    );
  }
}
export function failure(
  status: number,
  data: Partial<ApiResponse<unknown>> | null,
  retry: string | null,
  sent: string | undefined,
) {
  if (status === 401 && sent === token.value) expire();
  return new ApiError(
    status,
    data?.code,
    Number(retry) || 0,
    data?.request_id,
    status < 500 && status !== 401 ? data?.message : "",
  );
}
export const http = axios.create({ baseURL: base, timeout: 15000 });
http.interceptors.request.use((c) => {
  if (token.value && c.url != "/auth/login")
    c.headers.Authorization = "Bearer " + token.value;
  return c;
});
http.interceptors.response.use(
  (r) => {
    if (r.data?.code) throw failure(r.status, r.data, null, undefined);
    return r;
  },
  async (e) => {
    if (!axios.isAxiosError(e)) throw new ApiError(0);
    const r = e.response;
    if (!r)
      throw new ApiError(
        0,
        0,
        0,
        "",
        axios.isCancel(e)
          ? "已停止"
          : e.code === "ECONNABORTED"
            ? "请求超时"
            : "网络异常",
      );
    let data = r.data;
    if (data instanceof Blob)
      try {
        data = JSON.parse(await data.text());
      } catch {
        data = null;
      }
    throw failure(
      r.status,
      data,
      r.headers["retry-after"],
      String(e.config?.headers.Authorization).slice(7),
    );
  },
);
export async function request<T>(
  url: string,
  options: AxiosRequestConfig = {},
) {
  return (await http<ApiResponse<T>>(url, options)).data;
}
export async function get<T>(
  url: string,
  params?: object,
  signal?: AbortSignal,
) {
  return (await request<T>(url, { params, signal })).data;
}
export function explain(e: unknown) {
  return e instanceof ApiError ? e.message : "操作未完成，请稍后重试";
}
export function useAction() {
  const busy = ref(false),
    error = ref(""),
    controller = new AbortController();
  onScopeDispose(() => controller.abort());
  async function run(fn: (signal: AbortSignal) => Promise<void>) {
    if (busy.value) return;
    busy.value = true;
    error.value = "";
    try {
      await fn(controller.signal);
    } catch (e) {
      if (!controller.signal.aborted) {
        error.value = explain(e);
        ElMessage.error(error.value);
      }
    } finally {
      busy.value = false;
    }
  }
  return { run, busy, error };
}
export async function download(id: number, format: string) {
  const r = await http.get<Blob>("/tasks/" + id + "/export", {
    params: { format },
    responseType: "blob",
  });
  const a = document.createElement("a");
  a.download =
    /filename="?([\w.-]+)/.exec(r.headers["content-disposition"])?.[1] ||
    "inspection-" + id + "." + format;
  a.href = URL.createObjectURL(r.data);
  try {
    a.click();
  } finally {
    setTimeout(() => URL.revokeObjectURL(a.href), 1000);
  }
}
