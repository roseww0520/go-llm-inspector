import { ref, onScopeDispose } from "vue";
import { ApiError, explain } from "./api";
import { active } from "./format";
import type { InspectionTask } from "./types";
export function useTaskPolling(
  load: (signal: AbortSignal) => Promise<InspectionTask>,
) {
  const task = ref<InspectionTask>(),
    error = ref("");
  let timer: ReturnType<typeof setTimeout>,
    controller: AbortController | undefined,
    failures = 0,
    allowed = 0,
    done = false;
  function stop() {
    clearTimeout(timer);
    controller?.abort();
    controller = undefined;
  }
  async function refresh() {
    if (done || controller || document.hidden) return;
    clearTimeout(timer);
    if (Date.now() < allowed) {
      timer = setTimeout(refresh, allowed - Date.now());
      return;
    }
    const ctl = (controller = new AbortController());
    let delay = 1500;
    try {
      const result = await load(ctl.signal);
      // 即使网络层未及时响应 abort，过期快照也不能写回。
      if (ctl.signal.aborted) return;
      task.value = result;
      failures = 0;
      error.value = "";
      if (!active(result.status)) delay = 0;
    } catch (e) {
      if (ctl.signal.aborted) return;
      error.value = explain(e);
      delay =
        (e instanceof ApiError && [401, 403, 404].includes(e.status)) ||
        ++failures > 5
          ? 0
          : Math.max(
              e instanceof ApiError ? e.retry * 1000 : 0,
              Math.min(30000, 1500 * 2 ** failures),
            );
      allowed = Date.now() + delay;
    } finally {
      if (controller === ctl) {
        controller = undefined;
        if (delay) timer = setTimeout(refresh, delay);
      }
    }
  }
  function visibility() {
    if (document.hidden) stop();
    else if (!task.value || active(task.value.status)) void refresh();
  }
  document.addEventListener("visibilitychange", visibility);
  onScopeDispose(() => {
    done = true;
    stop();
    document.removeEventListener("visibilitychange", visibility);
  });
  void refresh();
  return { task, error, refresh, stop };
}
