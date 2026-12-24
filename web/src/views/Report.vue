<script setup lang="ts">
import { ref, computed } from "vue";
import { useRoute } from "vue-router";
import { ElDrawer } from "element-plus";
import { Download } from "lucide-vue-next";
import { useAction, get, download } from "../api";
import type {
  InspectionReport,
  ModelComparison,
  InspectionResult,
} from "../types";
import { labels, fields, fmt } from "../format";
import { flags, matrix } from "../report";
import Details from "../Details.vue";
import Chart from "../Chart.vue";
const route = useRoute(),
  all = route.query.all === "1",
  id = Number(route.params.id),
  path = (all ? "/admin" : "") + "/tasks/" + id;
const { busy, error, run } = useAction(),
  report = ref<InspectionReport>(),
  tab = ref("报告概览"),
  category = ref(""),
  abnormal = ref(false),
  selected = ref<InspectionResult>(),
  show = ref(false);
const word = ref(""),
  sort = ref("model_code"),
  desc = ref(false);
function load() {
  run(async (signal) => {
    const r = await get<InspectionReport>(path + "/report", {}, signal);
    if (!all && !r.provisional)
      r.models = (
        await get<{ models: ModelComparison[] }>(
          path + "/comparison",
          {},
          signal,
        )
      ).models;
    report.value = r;
  });
}
load();
const rows = computed(() =>
  matrix(report.value?.results || [], category.value, abnormal.value),
);
const columns =
  "provider_name model_code compatibility_score coverage_rate execution_success_rate passed_count failed_count warning_count error_count avg_ttft_ms min_ttft_ms max_ttft_ms avg_duration_ms p50_ms p95_ms total_tokens duration_samples ttft_samples".split(
    " ",
  );
const cell = (m: ModelComparison, k: string): unknown => Reflect.get(m, k);
const models = computed(
  () =>
    report.value?.models
      .filter((m) => (m.provider_name + m.model_code).includes(word.value))
      .sort(
        (a, b) =>
          (typeof cell(a, sort.value) === "number" &&
          typeof cell(b, sort.value) === "number"
            ? Number(cell(a, sort.value)) - Number(cell(b, sort.value))
            : String(cell(a, sort.value)).localeCompare(
                String(cell(b, sort.value)),
                undefined,
                { numeric: true },
              )) * (desc.value ? -1 : 1),
      ) || [],
);
const names = computed(() => models.value.map((m) => m.model_code));
const outcomes = [
  ["passed_count", "通过"],
  ["failed_count", "失败"],
  ["warning_count", "警告"],
  ["error_count", "错误"],
  ["skipped_count", "跳过"],
  ["cancelled_count", "取消"],
] as const;
const selectedExecution = computed(() =>
  report.value?.executions.find(
    (e) => e.execution_id === selected.value?.execution_id,
  ),
);
const summary = computed(() => {
  const r = report.value;
  if (!r) return {};
  return {
    协议兼容性: fmt(r.compatibility_score, "%"),
    协议覆盖率: fmt(r.coverage_rate, "%"),
    请求成功率: fmt(r.execution_success_rate, "%"),
    实际请求: r.actual_request_count,
    逻辑断言: r.total_count,
    "已知 Token": fmt(r.total_tokens),
    "平均 TTFT": fmt(r.avg_ttft_ms, " ms"),
    "P50 / P95 (ms)": fmt(r.p50_ms) + " / " + fmt(r.p95_ms),
  };
});
</script>
<template>
  <div class="row">
    <button :disabled="busy" @click="load">刷新报告</button><i /><template
      v-if="!all"
      ><button
        v-for="format in ['json', 'csv']"
        :key="format"
        :disabled="busy || !report"
        @click="run(() => download(id, format))"
      >
        <Download />导出 {{ format.toUpperCase() }}
      </button></template
    >
  </div>
  <p class="warn">{{ error }}</p>
  <template v-if="report">
    <div class="card">
      <h2>
        #{{ id }}　{{ report.task_name }}　<span
          :class="['badge', report.status]"
          >{{ labels[report.status] }}</span
        >
        <span v-if="report.provisional" class="warn">临时报告</span>
      </h2>
      <p>
        开始 {{ fmt(report.started_at) }}　任务耗时
        {{ fmt(report.duration_ms, " ms") }}　已判定 {{ report.judged_count }} /
        {{ report.protocol_count }} 项协议　耗时样本
        {{ report.duration_samples }}　TTFT 样本 {{ report.ttft_samples }}
      </p>
      <span class="warn">{{ flags(report) }}</span>
      <div class="row">
        <button
          v-for="s in ['报告概览', '模型对比', '兼容性矩阵']"
          :key="s"
          :class="{ primary: tab === s }"
          @click="tab = s"
        >
          {{ s }}
        </button>
      </div>
    </div>
    <template v-if="tab === '报告概览'">
      <div class="stats">
        <div v-for="(v, k) in summary" :key="k" class="card">
          {{ k }}<b>{{ v }}</b>
        </div>
      </div>
      <div class="grid">
        <div class="card">
          <h2>断言分布 · 条</h2>
          <p>
            断言通过率（含性能项）
            {{
              report.total_count && report.passed_count != null
                ? fmt(
                    Number(
                      (
                        (100 * report.passed_count) /
                        report.total_count
                      ).toFixed(2),
                    ),
                    "%",
                  )
                : "—"
            }}
            · 已通过 / 全部断言
          </p>
          <Chart
            v-if="report.results.length"
            :names="
              outcomes.map(([key, name]) => name + ' ' + fmt(report![key]))
            "
            :category-colors="[
              '#11a37f',
              '#db425a',
              '#db8a25',
              '#c03965',
              '#8d97ab',
              '#687488',
            ]"
            :series="[
              {
                name: '断言数',
                data: outcomes.map(([key]) => report![key]),
              },
            ]"
          />
          <p v-else>暂无结果</p>
        </div>
        <div class="card">
          <h2>模型兼容性 · %</h2>
          <p>仅统计已判定的协议断言，性能项不参与评分。</p>
          <Chart
            v-if="report.models.some((m) => m.compatibility_score != null)"
            :names="report.models.map((m) => m.model_code)"
            :series="[
              {
                name: '协议兼容性 %',
                data: report.models.map((m) => m.compatibility_score),
              },
            ]"
          />
          <p v-else>无有效评分</p>
        </div>
      </div>
      <div class="card">
        <h2>统计口径</h2>
        <p>
          兼容性只计已判定协议项，性能项不参与评分。failed 表示断言失败，error
          表示执行异常。用量按执行去重，未知值显示 —。小样本分位数仅供参考。
        </p>
        <details>
          <summary>查看全部服务端指标</summary>
          <Details :data="report" />
        </details>
      </div>
    </template>
    <template v-if="tab === '模型对比'"
      ><div class="card">
        <div class="row">
          <input v-model="word" placeholder="筛选模型或 Provider" /><small
            >点击列名排序 · 空值表示未知</small
          >
        </div>
        <div class="scroll">
          <table>
            <thead>
              <tr>
                <th v-for="k in columns" :key="k">
                  <button
                    @click="
                      desc = sort === k ? !desc : false;
                      sort = k;
                    "
                  >
                    {{ fields[k] }} {{ sort === k ? (desc ? "↓" : "↑") : "" }}
                  </button>
                </th>
                <th>样本提示</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="m in models" :key="m.model_id">
                <td v-for="k in columns" :key="k">{{ fmt(cell(m, k)) }}</td>
                <td>{{ flags(m) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
      <div v-if="models.length" class="grid">
        <div class="card">
          <h2>响应速度 · ms</h2>
          <Chart
            v-if="models.some((m) => m.duration_samples)"
            :names="names"
            :series="[
              { name: '平均 TTFT', data: models.map((m) => m.avg_ttft_ms) },
              { name: '平均耗时', data: models.map((m) => m.avg_duration_ms) },
            ]"
          />
          <p v-else>无成功样本</p>
        </div>
        <div class="card">
          <h2>耗时分位 · ms</h2>
          <Chart
            v-if="models.some((m) => m.duration_samples)"
            :names="names"
            :series="[
              { name: 'P50', data: models.map((m) => m.p50_ms) },
              { name: 'P95', data: models.map((m) => m.p95_ms) },
            ]"
          />
          <p v-else>无成功样本</p>
        </div>
      </div>
      <p v-else>暂无模型</p>
      <div v-if="models.length" class="card">
        <h2>模型用量 · Token</h2>
        <p>输入与输出按执行去重。缺失分项保留为空，总量以对比表为准。</p>
        <Chart
          v-if="
            models.some(
              (m) =>
                m.total_prompt_tokens != null ||
                m.total_completion_tokens != null,
            )
          "
          :names="names"
          :series="[
            {
              name: '输入 Token',
              stack: 'tokens',
              data: models.map((m) => m.total_prompt_tokens),
            },
            {
              name: '输出 Token',
              stack: 'tokens',
              data: models.map((m) => m.total_completion_tokens),
            },
          ]"
        />
        <p v-else>无已知分项用量</p>
      </div></template
    >
    <div v-if="tab === '兼容性矩阵'" class="card">
      <div class="row">
        <select v-model="category">
          <option value="">全部分类</option>
          <option
            v-for="c in new Set(report.results.map((r) => r.category))"
            :key="c"
          >
            {{ c }}
          </option></select
        ><label
          ><input v-model="abnormal" type="checkbox" />仅显示异常用例</label
        ><small>点击状态查看预期、实际结果与执行记录</small>
      </div>
      <div class="scroll">
        <table>
          <thead>
            <tr>
              <th>检测用例</th>
              <th v-for="m in report.models" :key="m.model_id">
                {{ m.model_code }}
              </th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="r in rows" :key="r.code">
              <td>
                {{ r.name }}　<small>{{ r.code }}</small>
              </td>
              <td v-for="m in report.models" :key="m.model_id">
                <button
                  v-if="r.cells.has(m.model_id)"
                  :class="['badge', r.cells.get(m.model_id)?.status]"
                  @click="
                    selected = r.cells.get(m.model_id);
                    show = true;
                  "
                >
                  {{ r.cells.get(m.model_id)?.status === "passed" ? "✓" : "●" }}
                  {{ labels[r.cells.get(m.model_id)!.status] }}</button
                ><span v-else>—</span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-if="!rows.length">暂无匹配用例</p>
    </div>
    <ElDrawer v-model="show" size="min(540px,100%)" title="断言与执行详情"
      ><template v-if="selected"
        ><Details :data="selected" />
        <h2>共享请求</h2>
        <Details v-if="selectedExecution" :data="selectedExecution" />
        <p v-else>暂无关联请求</p></template
      ></ElDrawer
    ></template
  >
  <p v-else-if="busy">读取报告中…</p>
</template>
<style scoped>
th:first-child,
td:first-child {
  position: sticky;
  left: 0;
  background: var(--paper);
  z-index: 1;
}
th:first-child {
  z-index: 3;
}
td {
  padding: 8px 12px;
}
.badge {
  border: none;
}
.stats {
  grid-template-columns: repeat(4, 1fr);
}
@media (max-width: 850px) {
  .stats {
    grid-template-columns: 1fr 1fr;
  }
}
</style>
