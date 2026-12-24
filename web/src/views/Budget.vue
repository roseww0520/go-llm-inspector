<script setup lang="ts">
import { ref } from "vue";
import { ElMessage, ElMessageBox } from "element-plus";
import { useAuth } from "../auth";
import { get, request, useAction } from "../api";
import { list } from "../catalog";
import type { AdminModel, Provider, User } from "../types";
type Usage = { micros: number; tokens: number; held: number; count: number };
type Grant = {
  model_id: number;
  provider_id: number;
  code: string;
  chat: boolean;
  inspection: boolean;
};
type Summary = {
  tokens: number;
  micros: number;
  used: Usage;
  global?: Usage;
  limit?: Usage;
  grants?: Grant[];
};
const auth = useAuth(),
  { busy, run, error } = useAction();
const uid = ref(auth.user!.id),
  users = ref<User[]>([]),
  summary = ref<Summary>(),
  grants = ref<Grant[]>([]),
  amount = ref(0),
  tokens = ref(0);
const money = (value: number) => "¥" + (value / 1e6).toFixed(6);
async function load(signal: AbortSignal) {
  summary.value = undefined;
  const v = await get<Summary>(
    auth.admin ? "/admin/quotas/" + uid.value : "/quota",
    {},
    signal,
  );
  if (auth.admin) {
    const [all, providers, target, models] = await Promise.all([
      list<User>("/admin/users", signal),
      list<Provider>("/admin/providers", signal),
      get<{ origin: string }>("/admin/bailian", {}, signal),
      list<AdminModel>("/admin/models", signal),
    ]);
    users.value = all;
    grants.value = models
      .filter(
        (m) =>
          providers.some(
            (p) => p.id === m.provider_id && p.base_url === target.origin,
          ) && ["qwen-max", "qwen3.7-plus", "kimi-k3.1-pro"].includes(m.code),
      )
      .map((m) => {
        const prior = v.grants?.find(
          (g) =>
            g.model_id === m.id &&
            g.provider_id === m.provider_id &&
            g.code === m.code,
        );
        return {
          model_id: m.id,
          provider_id: m.provider_id,
          code: m.code,
          chat: !!prior?.chat,
          inspection: !!prior?.inspection,
        };
      });
    amount.value = Math.min(v.micros, v.limit?.micros ?? 0) / 1e6;
    tokens.value = Math.min(v.tokens, v.limit?.tokens ?? 0);
  }
  summary.value = v;
}
function save() {
  run(async (signal) => {
    const target = uid.value;
    const ok = await ElMessageBox.confirm(
      "覆盖用户 #" + target + " 的真实调用额度和模型授权？已用额度将保留。",
      "保存授权",
    ).then(
      () => true,
      () => false,
    );
    if (!ok) return;
    await request("/admin/quotas/" + target, {
      method: "put",
      data: {
        micros: Math.round(amount.value * 1e6),
        tokens: tokens.value,
        grants: grants.value.filter((g) => g.chat || g.inspection),
      },
      signal,
    });
    ElMessage.success("已保存授权");
    await load(signal);
  });
}
run(load);
</script>
<template>
  <div class="row">
    <label v-if="auth.admin"
      >查看账户
      <select v-model="uid" :disabled="busy" @change="run(load)">
        <option v-for="u in users" :key="u.id" :value="u.id">
          {{ u.username }} · #{{ u.id }}
        </option>
      </select></label
    ><i /><button :disabled="busy" @click="run(load)">刷新</button>
  </div>
  <p class="warn">{{ error }}</p>
  <template v-if="summary">
    <div class="stats">
      <div class="card">
        账户占用 · 含预占<b>{{ money(summary.used.micros) }}</b
        >上限 {{ money(summary.micros) }}
      </div>
      <div class="card">
        Token 占用<b>{{ summary.used.tokens.toLocaleString() }}</b
        >上限 {{ summary.tokens.toLocaleString() }}
      </div>
      <div class="card">
        待核对预占<b>{{ money(summary.used.held) }}</b
        >累计 {{ summary.used.count }} 次预占
      </div>
      <div class="card" v-if="summary.global && summary.limit">
        共享余额 · 全部账户<b>{{
          money(Math.max(0, summary.limit.micros - summary.global.micros))
        }}</b
        >共享 {{ money(summary.limit.micros) }} ·
        {{ summary.limit.tokens.toLocaleString() }} Token
      </div>
    </div>
    <div class="card">
      <h2>北京百炼 · 累计预算</h2>
      <p>
        费用按公开原价估算，未抵扣免费额度。实际扣款以百炼账单为准。聊天和巡检共用额度，Local
        Mock 不计费。
      </p>
      <p>
        每次推理先按 30,720 个输入 Token 和本次输出上限预占。用量完整后按实际
        Token 结算，断流或缺失用量会保留预占。
      </p>
    </div>
    <form v-if="auth.admin" class="card" @submit.prevent="save">
      <h2>真实调用授权 · 用户 #{{ uid }}</h2>
      <div class="row">
        <label
          >累计上限（元）<input
            v-model.number="amount"
            type="number"
            min="0"
            :max="(summary.limit?.micros ?? 0) / 1e6"
            step="0.000001"
            required /></label
        ><label
          >Token 上限<input
            v-model.number="tokens"
            type="number"
            min="0"
            :max="summary.limit?.tokens ?? 0"
            required
        /></label>
      </div>
      <div v-if="grants.length" class="scroll">
        <table>
          <thead>
            <tr>
              <th>模型</th>
              <th>Provider</th>
              <th>聊天</th>
              <th>巡检</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="g in grants" :key="g.model_id">
              <td>{{ g.code }}</td>
              <td>#{{ g.provider_id }}</td>
              <td>
                <input
                  v-model="g.chat"
                  :aria-label="g.code + ' 聊天'"
                  type="checkbox"
                />
              </td>
              <td>
                <input
                  v-model="g.inspection"
                  :aria-label="g.code + ' 巡检'"
                  type="checkbox"
                />
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-else>尚无可授权的百炼模型，请检查后端配置和模型目录。</p>
      <p>取消勾选并保存可撤销相应权限。停用的模型仍需在模型管理中启用。</p>
      <button class="primary" :disabled="busy">保存授权</button>
    </form>
  </template>
</template>
