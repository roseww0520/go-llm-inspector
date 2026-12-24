import type { InspectionResult, Stats } from "./types";
export function matrix(
  results: InspectionResult[],
  category: string,
  abnormal: boolean,
) {
  const rows = new Map<string, Map<number, InspectionResult>>();
  for (const r of results) {
    if (category && r.category !== category) continue;
    if (!rows.has(r.case_code)) rows.set(r.case_code, new Map());
    rows.get(r.case_code)!.set(r.model_id, r);
  }
  return Array.from(rows, ([code, cells]) => ({
    code,
    cells,
    name: Array.from(cells.values())[0].case_name,
  })).filter(
    (r) =>
      !abnormal ||
      Array.from(r.cells.values()).some((c) => c.status !== "passed"),
  );
}
export function flags(s: Stats) {
  return [
    s.small_sample && "小样本",
    s.limited_coverage && "覆盖受限",
    s.usage_incomplete && "用量不完整",
    s.uncertain_requests && "不确定请求 " + s.uncertain_requests,
    s.required_failed && "必选失败 " + s.required_failed,
    s.required_unverified && "必选未验证 " + s.required_unverified,
  ]
    .filter(Boolean)
    .join(" · ");
}
