// @vitest-environment jsdom
import { it, expect, vi } from "vitest";
import { mount } from "@vue/test-utils";
import { effectScope } from "vue";
import { guard, safe } from "../src/auth";
import { fmt, active } from "../src/format";
import Details from "../src/Details.vue";
import { useDraft } from "../src/task";
import { useTaskPolling } from "../src/useTaskPolling";
import { flags, matrix } from "../src/report";
import type { InspectionTask, InspectionResult, Stats } from "../src/types";
it.each(["//evil", "https://evil", "/\\evil", "/login", "/%2fevil"])(
  "禁止跳转 %s",
  (s) => expect(safe(s)).toBe("/"),
);
it("角色", () => {
  expect(guard("/users", "user", true)).toBe("/403");
  expect(guard("/users", "admin", true)).toBe(true);
  expect(guard("/tasks/1")).toEqual({
    path: "/login",
    query: { next: "/tasks/1" },
  });
  expect(guard("/login", "admin")).toBe("/");
});
it("预览校验与幂等键", () => {
  const { draft, identity, valid } = useDraft();
  draft.name = "test";
  expect(valid.value).toBe(false);
  draft.model_ids = [1];
  expect(valid.value).toBe(false);
  draft.case_codes = ["chat_basic"];
  expect(valid.value).toBe(true);
  const first = identity();
  expect(identity()).toBe(first);
  draft.concurrency = 11;
  expect(valid.value).toBe(false);
  expect(identity()).not.toBe(first);
  draft.concurrency = 1;
  draft.timeout_ms = -1;
  expect(valid.value).toBe(false);
});
it.each(["completed", "failed", "interrupted", "cancelled"])(
  "终态停止 %s",
  async (status) => {
    vi.useFakeTimers();
    const scope = effectScope(),
      load = vi
        .fn()
        .mockResolvedValueOnce({ status: "running" })
        .mockResolvedValue({ status });
    scope.run(() => useTaskPolling(load));
    await vi.advanceTimersByTimeAsync(10000);
    expect(load).toHaveBeenCalledTimes(2);
    expect(active(status)).toBe(false);
    scope.stop();
    vi.useRealTimers();
  },
);
it("取消过期请求", async () => {
  const scope = effectScope();
  let resolve!: (v: InspectionTask) => void;
  const poll = scope.run(() =>
    useTaskPolling(() => new Promise((r) => (resolve = r))),
  )!;
  scope.stop();
  resolve({ status: "failed" } as InspectionTask);
  await Promise.resolve();
  expect(poll.task.value).toBeUndefined();
});
it.each([100, 50, 0, null])("评分 %s", (score) =>
  expect(fmt(score, "%")).toBe(score === null ? "—" : score + "%"),
);
it("合法零与缺失值", () => {
  const w = mount(Details, {
    props: { data: { ttft_ms: 0, total_tokens: null } },
  });
  expect(w.findAll("dd").map((n) => n.text())).toEqual(["0", "—"]);
});
it("报告警告与矩阵", () => {
  expect(
    flags({
      limited_coverage: true,
      small_sample: true,
      usage_incomplete: true,
    } as Stats),
  ).toBe("小样本 · 覆盖受限 · 用量不完整");
  expect(matrix([], "", false)).toEqual([]);
  const data = [1, 2].map(
    (model_id) =>
      ({
        model_id,
        case_code: "a",
        status: model_id === 1 ? "passed" : "error",
      }) as InspectionResult,
  );
  expect(matrix(data, "", true)[0].cells.size).toBe(2);
  expect(matrix(data.slice(0, 1), "", true)).toEqual([]);
});
