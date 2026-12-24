<script setup lang="ts">
import { ref, reactive } from "vue";
import { useRoute } from "vue-router";
import { ElDrawer, ElMessage, ElPagination } from "element-plus";
import { get, request, useAction } from "../api";
import { useAuth } from "../auth";
import { list } from "../catalog";
import type { PageResult, Provider } from "../types";
import { fields, labels, fmt, active } from "../format";
import Details from "../Details.vue";
type Row = Record<string, string | number | boolean | null> & {
  id: number;
  status: string;
};
const path = useRoute().path.slice(1),
  auth = useAuth(),
  users = path === "users",
  models = path === "models",
  providers = path === "providers",
  logs = path === "logs",
  manage = users || providers || models;
const columns: Record<string, string> = {
  users: "username nickname role status last_login_at",
  providers: "name protocol base_url enabled timeout_ms priority description",
  models:
    "code provider_id display_name enabled support_stream context_window max_output_tokens",
  logs: "model_code status stream duration_ms ttft_ms total_tokens provider_id created_at request_id prompt_tokens completion_tokens http_status error_code",
  tasks:
    "name status completed_count total_count concurrency created_at user_id",
};
const keys = (columns[path] || columns.tasks).split(" ");
const rows = ref<Row[]>([]),
  ps = ref<Provider[]>([]),
  all = ref(false),
  page = ref(1),
  total = ref(0),
  size = ref(10),
  filter = reactive<Record<string, string>>({
    status: "",
    enabled: "",
    provider_id: "",
    stream: "",
  });
const { run, busy, error } = useAction(),
  detail = ref<object>(),
  show = ref(false),
  editing = ref(false),
  form = ref<Record<string, string | boolean | number>>({}),
  id = ref(0);
const endpoint = () =>
  (manage || all.value ? "/admin" : "") +
  "/" +
  (logs ? "call-logs" : manage ? path : "tasks");
async function load(signal: AbortSignal) {
  const params: Record<string, unknown> = {
    page: page.value,
    page_size: size.value,
  };
  for (const [k, v] of Object.entries(filter))
    if (v)
      params[k] = ["from", "to"].includes(k) ? new Date(v).toISOString() : v;
  const r = await get<PageResult<Row>>(endpoint(), params, signal);
  rows.value = r.items;
  total.value = r.total;
  if (models) ps.value = await list("/admin/providers", signal);
}
function refresh(n = 1) {
  page.value = n;
  run(load);
}
refresh();
function open(r?: Row, reset = false) {
  id.value = r?.id || 0;
  const defaults: Record<string, string | number | boolean> = reset
    ? { new_password: "" }
    : users
      ? {
          ...(r ? {} : { username: "", password: "" }),
          nickname: "",
          role: "user",
        }
      : models
        ? {
            provider_id: ps.value[0]?.id || 0,
            name: "",
            code: "",
            display_name: "",
            support_stream: true,
            context_window: 0,
            max_output_tokens: 0,
            enabled: false,
            description: "",
          }
        : {
            name: "",
            protocol: "openai_compatible",
            base_url: "",
            secret_ref: "",
            timeout_ms: 30000,
            priority: 100,
            enabled: false,
            description: "",
          };
  for (const k in defaults) defaults[k] = r?.[k] ?? defaults[k];
  form.value = defaults;
  editing.value = true;
}
function change(message: string, url: string, method = "post", data?: object) {
  if (!confirm(message)) return;
  run(async (signal) => {
    const res = await request<object>(url, {
      method,
      data,
      signal,
      timeout: 125000,
    });
    if (url.endsWith("sync-models")) {
      detail.value = res.data;
      show.value = true;
    }
    editing.value = false;
    form.value = {};
    ElMessage.success("操作成功");
    await load(signal);
  });
}
function save() {
  const reset = "new_password" in form.value;
  change(
    "确认保存？权限、密码或服务配置变更可能影响现有访问。",
    endpoint() +
      (id.value ? "/" + id.value : "") +
      (reset ? "/reset-password" : ""),
    id.value && !reset ? "put" : "post",
    form.value,
  );
}
function toggle(r: Row) {
  const enabled = users ? r.status === "enabled" : r.enabled;
  change(
    enabled ? "确定禁用？相关用户或模型将无法继续使用。" : "确认启用？",
    endpoint() + "/" + r.id + "/status",
    "patch",
    users
      ? { status: enabled ? "disabled" : "enabled" }
      : { enabled: !enabled },
  );
}
const range = (s: string) => s + (all.value ? "?all=1" : "");
</script>
<template>
  <div class="card">
    <form class="row" @submit.prevent="refresh()">
      <select
        v-if="!manage && auth.admin"
        v-model="all"
        :disabled="busy"
        @change="
          filter.user_id = '';
          refresh();
        "
      >
        <option :value="false">仅我的</option>
        <option :value="true">全部用户</option>
      </select>
      <input
        v-model="filter[logs ? 'request_id' : manage ? 'q' : 'keyword']"
        :placeholder="logs ? '请求 ID' : '搜索名称'"
      />
      <select v-if="models || providers" v-model="filter.enabled">
        <option value="">全部状态</option>
        <option value="true">启用</option>
        <option value="false">禁用</option>
      </select>
      <select v-if="models" v-model="filter.provider_id">
        <option value="">全部 Provider</option>
        <option v-for="p in ps" :key="p.id" :value="String(p.id)">
          {{ p.name }}
        </option>
      </select>
      <template v-if="!manage"
        ><select v-model="filter.status">
          <option value="">全部状态</option>
          <option
            v-for="s in logs
              ? ['success', 'failed', 'timeout', 'cancelled']
              : [
                  'queued',
                  'running',
                  'cancelling',
                  'completed',
                  'failed',
                  'cancelled',
                  'interrupted',
                ]"
            :key="s"
            :value="s"
          >
            {{ labels[s] }}
          </option>
        </select>
        <input
          v-if="all"
          v-model="filter.user_id"
          placeholder="用户 ID"
          size="8" />
        <template v-if="logs"
          ><input
            v-model="filter.model_id"
            placeholder="模型 ID"
            size="8"
          /><input
            v-model="filter.provider_id"
            placeholder="Provider ID"
            size="10"
          /><select v-model="filter.stream">
            <option value="">全部模式</option>
            <option value="true">SSE</option>
            <option value="false">JSON</option>
          </select></template
        >
        <input
          v-model="filter.from"
          title="开始"
          type="datetime-local" />至<input
          v-model="filter.to"
          title="结束"
          type="datetime-local"
      /></template>
      <button :disabled="busy">
        {{ busy ? "查询中…" : "查询 / 刷新" }}</button><i /><button
        v-if="manage"
        class="primary"
        type="button"
        @click="open()"
      >
        ＋ 新增</button
      ><router-link v-if="models" to="/providers">前往同步模型</router-link
      ><router-link v-if="!logs && !manage" class="btn primary" to="/create"
        >创建任务</router-link
      >
    </form>
    <p class="warn">{{ error }}</p>
    <div class="scroll">
      <table>
        <thead>
          <tr>
            <th v-for="k in keys" :key="k">{{ fields[k] }}</th>
            <th>操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="r in rows" :key="r.id">
            <td v-for="k in keys" :key="k" :title="fmt(r[k])">
              <span
                v-if="k === 'enabled' || k === 'status'"
                :class="[
                  'badge',
                  k === 'enabled'
                    ? r.enabled
                      ? 'enabled'
                      : 'disabled'
                    : r.status,
                ]"
                >●
                {{
                  labels[
                    k === "enabled"
                      ? r.enabled
                        ? "enabled"
                        : "disabled"
                      : r.status
                  ]
                }}</span
              ><template v-else-if="models && k === 'provider_id'">{{
                ps.find((p) => p.id === r.provider_id)?.name || r.provider_id
              }}</template
              ><template v-else-if="logs && k === 'stream'">{{
                r.stream ? "SSE" : "JSON"
              }}</template
              ><template v-else>{{
                k === "role" ? labels[String(r.role)] : fmt(r[k])
              }}</template>
            </td>
            <td>
              <template v-if="manage || logs"
                ><button
                  :disabled="busy"
                  @click="
                    run(async (signal) => {
                      detail = await get<object>(
                        endpoint() + '/' + r.id,
                        {},
                        signal,
                      );
                      show = true;
                    })
                  "
                >
                  详情
                </button>
                <template v-if="manage"
                  ><button @click="open(r)">编辑</button
                  ><button :disabled="busy" @click="toggle(r)">
                    {{
                      (users ? r.status === "enabled" : r.enabled)
                        ? "禁用"
                        : "启用"
                    }}
                  </button>
                  <button v-if="users" @click="open(r, true)">重置密码</button>
                  <template v-else
                    ><button
                      v-if="providers"
                      :disabled="busy"
                      @click="
                        change(
                          '同步该授权服务的模型目录？',
                          endpoint() + '/' + r.id + '/sync-models',
                        )
                      "
                    >
                      同步</button
                    ><button
                      class="danger"
                      :disabled="busy"
                      @click="
                        change(
                          '确认删除 ' +
                            r.name +
                            '？关联调用可能无法继续，操作不可撤销。',
                          endpoint() + '/' + r.id,
                          'delete',
                        )
                      "
                    >
                      删除
                    </button>
                    <div v-if="models && r.enabled">
                      <router-link :to="'/chat?model=' + r.id">对话</router-link
                      >　<router-link :to="'/create?model=' + r.id"
                        >检测</router-link
                      >
                    </div></template
                  ></template
                ></template
              >
              <template v-else
                ><router-link :to="range('/tasks/' + r.id)">详情</router-link
                >　<router-link :to="range('/reports/' + r.id)"
                  >查看报告</router-link
                >　<button
                  v-if="active(r.status) && r.status !== 'cancelling'"
                  :disabled="busy"
                  @click="
                    change(
                      '取消后台任务？',
                      endpoint() + '/' + r.id + '/cancel',
                    )
                  "
                >
                  取消
                </button></template
              >
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-if="!rows.length && !busy && !error">暂无匹配记录</p>
    <div class="row">
      共 {{ total }} 条<select
        v-model.number="size"
        :disabled="busy"
        @change="refresh()"
      >
        <option v-for="n in [2, 10, 20, 50]" :key="n" :value="n">
          {{ n }}
        </option></select
      ><ElPagination
        :disabled="busy"
        :total="total"
        :page-size="size"
        :current-page="page"
        layout="prev,pager,next"
        @current-change="refresh"
      />
    </div>
  </div>
  <ElDrawer v-model="show" title="详情" size="min(480px,100%)"
    ><Details v-if="detail" :data="detail"
  /></ElDrawer>
  <ElDrawer
    v-model="editing"
    :title="id ? '修改配置' : '新增'"
    size="min(480px,100%)"
    @closed="form = {}"
    ><form @submit.prevent="save">
      <label v-for="(v, k) in form" :key="k"
        >{{ fields[k] }}
        <select v-if="k === 'role'" v-model="form[k]">
          <option value="user">普通用户</option>
          <option value="admin">管理员</option>
        </select>
        <select v-else-if="k === 'provider_id'" v-model="form[k]" required>
          <option v-for="p in ps" :key="p.id" :value="p.id">
            {{ p.name }}
          </option>
        </select>
        <input
          v-else-if="typeof v === 'boolean'"
          v-model="form[k]"
          type="checkbox" />
        <input
          v-else-if="typeof v === 'number'"
          v-model.number="form[k]"
          type="number"
          min="0"
          required />
        <input
          v-else
          v-model="form[k]"
          :type="k.includes('password') ? 'password' : 'text'"
          :readonly="k === 'protocol'"
          :required="!['nickname', 'description', 'secret_ref'].includes(k)"
          :pattern="k === 'secret_ref' ? '[A-Z][A-Z0-9_]{0,127}' : undefined"
          autocomplete="off"
      /></label>
      <p v-if="providers">
        只能填写后端已授权的目标。外部服务编辑时需重新填写引用名。
      </p>
      <button class="primary" :disabled="busy">保存</button>
    </form></ElDrawer
  >
</template>
<style scoped>
td:last-child,
th:last-child {
  position: sticky;
  right: 0;
  background: var(--paper);
  box-shadow: -1px 0 var(--line);
  max-width: none;
}
th:last-child {
  z-index: 3;
}
.row {
  overflow: auto;
}
</style>
