<script setup lang="ts">
import { ref, computed, nextTick, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { request, get, useAction } from "../api";
import { catalog } from "../catalog";
import { useAuth } from "../auth";
import type { InspectionCase, Model, Provider } from "../types";
import { useDraft, type Preview } from "../task";
const route = useRoute(),
  router = useRouter(),
  auth = useAuth(),
  creating = route.path === "/create";
const { busy, run, error } = useAction(),
  { draft, valid, preview, identity } = useDraft();
const cases = ref<InspectionCase[]>([]),
  models = ref<Model[]>([]),
  providers = ref<Provider[]>([]),
  provider = ref(0),
  word = ref(""),
  category = ref(""),
  panel = ref<HTMLElement>();
const filtered = computed(() =>
  cases.value.filter(
    (c) =>
      (!category.value || category.value === c.category) &&
      (c.name + c.code + c.description)
        .toLowerCase()
        .includes(word.value.toLowerCase()),
  ),
);
function load() {
  run(async (signal) => {
    cases.value = await get("/inspection-cases", {}, signal);
    if (creating) {
      const data = await catalog(auth.admin, signal);
      models.value = data.models.filter((m) => !m.external || m.can_inspect);
      providers.value = data.providers;
      if (models.value.some((m) => m.id === Number(route.query.model)))
        draft.model_ids = [Number(route.query.model)];
    }
  });
}
load();
const external = computed(() =>
  models.value
    .filter((m) => m.external && draft.model_ids.includes(m.id))
    .map((m) => m.id),
);
watch(external, (v) => {
  draft.allow_external = false;
  if (v.length) draft.concurrency = 1;
});
function choose(kind: string) {
  draft.case_codes = cases.value
    .filter(
      (c) =>
        c.enabled &&
        (kind === "全部" ||
          (kind === "必选" && c.required) ||
          (kind === "当前分类" && filtered.value.includes(c)) ||
          (kind === "基础协议" && ["basic", "chat"].includes(c.category)) ||
          (kind === "流式" && c.supports_stream) ||
          (kind === "性能" && c.category === "performance")),
    )
    .map((c) => c.code);
}
function plan() {
  if (!valid.value || (external.value.length && !draft.allow_external)) return;
  const snapshot = JSON.stringify(draft);
  run(async (signal) => {
    const { data } = await request<Preview>("/tasks/preview", {
      method: "post",
      data: draft,
      signal,
    });
    if (snapshot !== JSON.stringify(draft) || signal.aborted) return;
    preview.value = data;
    await nextTick();
    panel.value?.scrollIntoView({ block: "center" });
  });
}
function submit() {
  if (!valid.value || !preview.value) return;
  run(async (signal) => {
    const { data } = await request<{ task_id: number }>("/tasks", {
      method: "post",
      data: draft,
      headers: { "Idempotency-Key": identity() },
      signal,
    });
    if (!signal.aborted) await router.push("/tasks/" + data.task_id);
  });
}
</script>
<template>
  <div v-if="error" class="warn">
    {{ error }}
    <button v-if="!cases.length || !models.length" @click="load">重试</button>
  </div>
  <fieldset :disabled="busy">
    <div v-if="creating" class="card">
      <h2>01　选择模型 · {{ draft.model_ids.length }}</h2>
      <div class="row">
        <select v-if="providers.length" v-model="provider">
          <option :value="0">全部服务</option>
          <option v-for="p in providers" :key="p.id" :value="p.id">
            {{ p.name }}
          </option>
        </select>
        <label
          v-for="m in models.filter(
            (m) => !provider || m.provider_id === provider,
          )"
          :key="m.id"
          class="btn"
          ><input v-model="draft.model_ids" type="checkbox" :value="m.id" />{{
            m.code
          }}{{ m.external ? " · 百炼" : "" }}</label
        ><span v-if="!models.length && !busy">没有可用模型</span>
      </div>
    </div>
    <div class="card">
      <h2 v-if="creating">02　选择用例 · {{ draft.case_codes.length }}</h2>
      <div class="row">
        <input v-model="word" placeholder="搜索用例名称或编码" /><select
          v-model="category"
        >
          <option value="">全部分类</option>
          <option v-for="s in new Set(cases.map((c) => c.category))" :key="s">
            {{ s }}
          </option></select
        ><template v-if="creating"
          ><button
            v-for="s in [
              '全部',
              '当前分类',
              '必选',
              '基础协议',
              '流式',
              '性能',
              '清空',
            ]"
            :key="s"
            @click="choose(s)"
          >
            {{ s }}
          </button></template
        ><router-link v-else class="btn primary" to="/create"
          >创建任务</router-link
        >
      </div>
      <div class="scroll" :style="{ maxHeight: creating ? '310px' : '68vh' }">
        <table>
          <thead>
            <tr>
              <th>用例</th>
              <th>编码</th>
              <th>分类</th>
              <th>要求</th>
              <th>流式</th>
              <th>描述</th>
              <th>版本</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="c in filtered" :key="c.code">
              <td>
                <label
                  ><input
                    v-if="creating"
                    v-model="draft.case_codes"
                    :disabled="!c.enabled"
                    type="checkbox"
                    :value="c.code"
                  />{{ c.name }}</label
                >
              </td>
              <td>{{ c.code }}</td>
              <td>
                <span class="badge">{{ c.category }}</span>
              </td>
              <td>{{ c.required ? "必选" : "可选" }}</td>
              <td>{{ c.supports_stream ? "是" : "否" }}</td>
              <td>{{ c.description }}</td>
              <td>v{{ c.version }} · {{ c.enabled ? "启用" : "禁用" }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-if="!filtered.length">{{ busy ? "正在加载…" : "暂无用例" }}</p>
    </div>
    <div v-if="creating" class="card">
      <h2>03　配置任务</h2>
      <label class="warn" v-if="external.length"
        ><input
          type="checkbox"
          v-model="draft.allow_external"
        />同意向北京百炼发送巡检用例，可能计费。真实巡检并发固定为 1。</label
      >
      <div class="row">
        <label
          >任务名称<input
            v-model="draft.name"
            maxlength="128"
            placeholder="输入任务名称"
        /></label>
        <label
          >并发数<input
            v-model.number="draft.concurrency"
            :disabled="!!external.length"
            type="number"
            min="1"
            max="10" /></label
        ><label
          >单次超时 ms<input
            v-model.number="draft.timeout_ms"
            type="number"
            min="1"
            max="30000" /></label
        ><label
          >任务超时 ms<input
            v-model.number="draft.task_timeout_ms"
            type="number"
            min="1"
            max="600000"
        /></label>
        <button
          class="primary"
          :disabled="!valid || (!!external.length && !draft.allow_external)"
          @click="plan"
        >
          请求预览
        </button>
      </div>
      <small
        >至少选择一个模型和用例，填写名称。并发 1–10，单次最长 30 秒，任务最长
        10 分钟。外部调用默认关闭。</small
      >
    </div>
    <div v-if="preview" ref="panel" class="card">
      <h2>04　预览与确认</h2>
      <strong
        >{{ draft.model_ids.length }} 个模型 ×
        {{ draft.case_codes.length }} 个用例 · {{ preview.total_count }} 条断言
        · {{ preview.estimated_requests }} 次预计请求</strong
      >
      <p v-for="g in preview.groups" :key="g.execution_type">
        <span class="badge">{{ g.execution_type }}</span>　{{
          g.cases.map((c) => c.code).join(" · ")
        }}
      </p>
      <p>
        每组在同一模型上共享请求。提交后立即消耗模型资源，关闭页面不影响后台执行。
      </p>
      <button class="primary" @click="submit">确认创建</button>
    </div>
  </fieldset>
</template>
<style scoped>
fieldset {
  min-width: 0;
  border: none;
  padding: 0;
  margin: 0;
}
td label {
  margin: 0;
  cursor: pointer;
}
</style>
