<script setup lang="ts">
import { ref, computed } from "vue";
import { Plus, ArrowUpRight, RefreshCw } from "lucide-vue-next";
import { ElSkeleton } from "element-plus";
import { useAuth } from "../auth";
import { get, useAction, request } from "../api";
import type {
  InspectionTask,
  CallLog,
  Model,
  PageResult,
  InspectionReport,
} from "../types";
import { fmt, labels } from "../format";
import Chart from "../Chart.vue";
const { busy, error, run } = useAction(),
  auth = useAuth();
const stats = ref<Record<string, number>>({}),
  tasks = ref<InspectionTask[]>([]),
  logs = ref<CallLog[]>([]),
  report = ref<InspectionReport>(),
  ready = ref(false);
// 只统计页面显示的最近记录，缺失用量不补零。
const recent = computed(() => {
  const rows = logs.value;
  if (!rows.length) return "";
  const samples = rows.flatMap((l) =>
    l.status === "success" && l.ttft_ms !== null ? [l.ttft_ms] : [],
  );
  const tokens = rows.flatMap((l) =>
    l.total_tokens === null ? [] : [l.total_tokens],
  );
  const sum = (a: number[]) => a.reduce((n, v) => n + v, 0);
  return (
    "最近 " +
    rows.length +
    " 次 · 成功率 " +
    (
      (rows.filter((l) => l.status === "success").length * 100) /
      rows.length
    ).toFixed(1) +
    "% · 已知 Token " +
    (tokens.length ? sum(tokens) : "—") +
    "（" +
    tokens.length +
    " 条有用量） · 平均 TTFT " +
    (samples.length
      ? (sum(samples) / samples.length).toFixed(1) + " ms"
      : "—") +
    "（" +
    samples.length +
    " 个成功样本）"
  );
});
interface Counts {
  day: string;
  calls: number;
  success: number;
  known: number;
  tokens: number;
}
const trend = ref<{ total: Counts; days: Counts[] }>();
function load() {
  run(async (signal) => {
    const page = <T,>(path: string, params = {}) =>
      get<PageResult<T>>(path, { page_size: 5, ...params }, signal);
    const [m, t, l, r, p, h, d] = await Promise.all([
      get<Model[]>("/models", {}, signal),
      page<InspectionTask>("/tasks"),
      page<CallLog>("/call-logs"),
      page("/tasks", { status: "running" }),
      auth.admin ? page("/admin/providers", { enabled: true }) : null,
      request("/ready", { baseURL: "", signal }).then(
        () => true,
        () => false,
      ),
      get<{ total: Counts; days: Counts[] }>("/dashboard", {}, signal),
    ]);
    trend.value = d;
    ready.value = h;
    tasks.value = t.items;
    logs.value = l.items;
    stats.value = {
      ...(p ? { "启用 Provider": p.total } : {}),
      可用模型: m.length,
      我的检测任务: t.total,
      执行中: r.total,
      我的聊天调用: l.total,
    };
    report.value = t.items.length
      ? await get<InspectionReport>(
          "/tasks/" + t.items[0].id + "/report",
          {},
          signal,
        )
      : undefined;
  });
}
load();
</script>
<template>
  <div class="row">
    <span :class="['badge', ready ? 'ok' : 'warning']"
      >● API {{ busy ? "检查中" : ready ? "就绪" : "未就绪" }}</span
    ><i /><button :disabled="busy" @click="load"><RefreshCw />刷新</button
    ><router-link class="btn primary" to="/create"
      ><Plus />创建任务</router-link
    >
  </div>
  <p class="warn">{{ error }}</p>
  <ElSkeleton v-if="busy" animated />
  <template v-else
    ><div class="stats">
      <div v-for="(v, k) in stats" :key="k" class="card">
        {{ k }}<b>{{ v }}</b>
      </div>
    </div>
    <div class="card" v-if="trend">
      <h2>我的聊天趋势 · 近 7 天 UTC</h2>
      <p>
        累计 {{ trend.total.calls }} 次 · 成功 {{ trend.total.success }} 次 ·
        已知用量 {{ trend.total.tokens.toLocaleString() }} Token（{{
          trend.total.known
        }}
        条记录）
      </p>
      <Chart
        v-if="trend.days.some((d) => d.calls)"
        :names="trend.days.map((d) => d.day.slice(5))"
        :series="[
          { name: '成功', data: trend.days.map((d) => d.success) },
          { name: '未成功', data: trend.days.map((d) => d.calls - d.success) },
        ]"
      />
      <p v-else>近 7 天暂无聊天调用</p>
    </div>
    <div class="grid">
      <div class="card">
        <h2>最新任务 · 模型兼容性</h2>
        <template v-if="report"
          ><router-link :to="'/reports/' + report.task_id"
            >{{ report.task_name }} <ArrowUpRight /></router-link
          >　{{ report.provisional ? "临时报告" : "" }}
          {{ fmt(report.compatibility_score, "%") }} · 覆盖
          {{ fmt(report.coverage_rate, "%") }}
          <Chart
            v-if="report.models.some((m) => m.compatibility_score != null)"
            :names="report.models.map((m) => m.model_code)"
            :series="[
              {
                name: '兼容性 %',
                data: report.models.map((m) => m.compatibility_score),
              },
            ]"
          />
          <p v-else>暂无可判定的协议项</p></template
        >
        <p v-else>暂无检测报告</p>
      </div>
      <div class="card">
        <h2>最近检测任务</h2>
        <div v-for="t in tasks" :key="t.id" class="row">
          <router-link :to="'/tasks/' + t.id">{{
            t.name
          }}</router-link><i /><small
            >{{ t.completed_count }} / {{ t.total_count }}</small
          ><span :class="['badge', t.status]">{{ labels[t.status] }}</span>
        </div>
        <p v-if="!tasks.length">暂无任务</p>
      </div>
    </div>
    <div class="card">
      <h2>最近聊天调用</h2>
      <p>{{ recent }}</p>
      <div class="scroll">
        <table>
          <thead>
            <tr>
              <th>模型</th>
              <th>模式</th>
              <th>状态</th>
              <th>TTFT</th>
              <th>耗时</th>
              <th>Token</th>
              <th>时间</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="l in logs" :key="l.id">
              <td>{{ l.model_code }}</td>
              <td>{{ l.stream ? "SSE" : "JSON" }}</td>
              <td :class="l.status">{{ labels[l.status] }}</td>
              <td>{{ fmt(l.ttft_ms, " ms") }}</td>
              <td>{{ l.duration_ms }} ms</td>
              <td>{{ fmt(l.total_tokens) }}</td>
              <td>{{ fmt(l.created_at) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-if="!logs.length">暂无调用</p>
    </div></template
  >
</template>
