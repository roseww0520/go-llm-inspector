import { ref, watch, reactive, computed } from "vue";
import type { InspectionCase } from "./types";
export interface Preview {
  total_count: number;
  estimated_requests: number;
  groups: { execution_type: string; cases: InspectionCase[] }[];
}
export function useDraft() {
  const draft = reactive({
    name: "",
    allow_external: false,
    model_ids: [] as number[],
    case_codes: [] as string[],
    concurrency: 3,
    timeout_ms: 30000,
    task_timeout_ms: 600000,
  });
  const valid = computed(
    () =>
      !!draft.name.trim() &&
      draft.model_ids.length > 0 &&
      draft.case_codes.length > 0 &&
      [draft.concurrency, draft.timeout_ms, draft.task_timeout_ms].every(
        (v) => Number.isInteger(v) && v >= 1,
      ) &&
      draft.concurrency <= 10 &&
      draft.timeout_ms <= 30000 &&
      draft.task_timeout_ms <= 600000,
  );
  const preview = ref<Preview>(),
    key = ref("");
  // 同一份已预览请求重试时保留键。任何字段变化都必须重新预览。
  watch(
    draft,
    () => {
      preview.value = undefined;
      key.value = "";
    },
    { flush: "sync" },
  );
  function identity() {
    return (key.value ||= crypto.randomUUID());
  }
  return { draft, valid, preview, identity };
}
