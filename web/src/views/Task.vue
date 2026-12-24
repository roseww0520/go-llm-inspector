<script setup lang="ts">
import { ref, watch, reactive, computed } from "vue";
import { useRoute } from "vue-router";
import { ElDrawer, ElPagination, ElProgress } from "element-plus";
import { get, request, useAction } from "../api";
import { useTaskPolling } from "../useTaskPolling";
import { active, labels, fmt } from "../format";
import type { InspectionTask, InspectionResult, PageResult } from "../types";
import Details from "../Details.vue";
const route = useRoute(),
  all = route.query.all === "1",
  url = (all ? "/admin" : "") + "/tasks/" + route.params.id;
const { task, error, refresh, stop } = useTaskPolling((signal) =>
  get<InspectionTask>(url + (all ? "" : "/progress"), {}, signal),
);
const { run, busy } = useAction(),
  rows = ref<InspectionResult[]>([]),
  page = ref(1),
  total = ref(0),
  filter = reactive<Record<string, string>>({ status: "" }),
  selected = ref<InspectionResult>(),
  show = ref(false);
const elapsed = computed(() =>
  task.value?.started_at && task.value.finished_at
    ? Date.parse(task.value.finished_at) - Date.parse(task.value.started_at)
    : null,
);
// 终态可能恰好在上一页查询期间到达，等请求结束后补读最终快照。
let pendingPage: number | undefined;
function results(n = 1) {
  if (busy.value) {
    pendingPage = n;
    return;
  }
  page.value = n;
  run(async (signal) => {
    const params = Object.fromEntries(
      Object.entries(filter).filter(([, v]) => v),
    );
    const data = await get<PageResult<InspectionResult>>(
      url + "/results",
      { ...params, page: n, page_size: 10 },
      signal,
    );
    rows.value = data.items;
    total.value = data.total;
  });
}
watch(busy, (loading) => {
  if (!loading && pendingPage !== undefined) {
    const n = pendingPage;
    pendingPage = undefined;
    results(n);
  }
});
watch(task, (v, old) => {
  if (!all && v && (!old || !active(v.status))) results(page.value);
});
const cancellation = useAction();
function cancel() {
  if (confirm("确认取消后台任务？已发出的请求仍可能消耗 Token。"))
    cancellation.run(async (signal) => {
      await request(url + "/cancel", { method: "post", signal });
      stop();
      await refresh();
    });
}
</script>
<template>
  <div class="row">
    <button @click="refresh">刷新进度</button
    ><button
      v-if="task && active(task.status)"
      :disabled="cancellation.busy.value || task.status === 'cancelling'"
      @click="cancel"
    >
      取消任务</button
    ><i /><router-link
      class="btn primary"
      :to="'/reports/' + route.params.id + (all ? '?all=1' : '')"
      >查看报告</router-link
    >
  </div>
  <p v-if="error" class="warn">{{ error }}</p>
  <template v-if="task"
    ><div class="card">
      <h2>
        #{{ task.id }}　{{ task.name }}　<span
          :class="['badge', task.status]"
          >{{ labels[task.status] }}</span
        >
      </h2>
      <ElProgress
        :percentage="
          task.progress ??
          (task.total_count
            ? Math.round((task.completed_count / task.total_count) * 100)
            : 0)
        "
        :stroke-width="12"
        color="#655cf1"
      />
      <p>
        {{ task.completed_count }} / {{ task.total_count }} 条断言 · 执行耗时
        {{ fmt(elapsed, " ms") }}
      </p>
      <details open>
        <summary>执行信息</summary>
        <Details :data="task" />
      </details>
    </div>
    <div v-if="!all" class="card">
      <h2>检测结果</h2>
      <form class="row" @submit.prevent="results()">
        <input
          v-for="(title, k) in {
            model_id: '模型 ID',
            provider_id: 'Provider ID',
            case_code: '用例编码',
            category: '分类',
          }"
          :key="k"
          v-model="filter[k]"
          :placeholder="title"
          size="12"
        /><select v-model="filter.status">
          <option value="">全部状态</option>
          <option
            v-for="s in [
              'passed',
              'failed',
              'error',
              'warning',
              'skipped',
              'cancelled',
              'running',
              'pending',
            ]"
            :key="s"
            :value="s"
          >
            {{ labels[s] }}
          </option></select
        ><button :disabled="busy">查询结果</button>
      </form>
      <div class="scroll">
        <table>
          <thead>
            <tr>
              <th>模型</th>
              <th>用例</th>
              <th>状态</th>
              <th>实际</th>
              <th>执行 ID</th>
              <th>操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="r in rows" :key="r.id">
              <td>{{ r.model_code }}</td>
              <td>{{ r.case_name }}</td>
              <td :class="r.status">{{ labels[r.status] }}</td>
              <td>{{ r.actual_summary }}</td>
              <td>{{ r.execution_id }}</td>
              <td>
                <button
                  :disabled="busy"
                  @click="
                    run(async (signal) => {
                      selected = await get<InspectionResult>(
                        url + '/results/' + r.id,
                        {},
                        signal,
                      );
                      show = true;
                    })
                  "
                >
                  详情
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-if="!rows.length">暂无结果</p>
      <ElPagination
        :disabled="busy"
        :current-page="page"
        :total="total"
        layout="prev,pager,next"
        @current-change="results"
      />
    </div>
    <p v-else>管理员跨用户明细请在报告矩阵查看。</p></template
  >
  <p v-else-if="!error">读取进度中…</p>
  <ElDrawer v-model="show" size="min(480px,100%)" title="断言详情"
    ><Details v-if="selected" :data="selected"
  /></ElDrawer>
</template>
<style scoped>
@media (min-width: 1100px) {
  :deep(dl) {
    grid-template-columns: 120px 1fr 120px 1fr;
  }
}
</style>
