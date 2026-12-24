<script setup lang="ts">
import { ref } from "vue";
import { useRoute } from "vue-router";
import { ElMessage } from "element-plus";
import { request, useAction, get, expire } from "../api";
import { useAuth } from "../auth";
import type { Model, PageResult } from "../types";
import Details from "../Details.vue";
const path = useRoute().path,
  auth = useAuth(),
  { busy, run, error } = useAction(),
  old = ref(""),
  password = ref(""),
  check = ref(""),
  status = ref<object>();
function save() {
  if (!confirm("修改密码后需要重新登录，确定继续？")) return;
  run(async (signal) => {
    await request("/auth/password", {
      method: "put",
      data: { old_password: old.value, new_password: password.value },
      signal,
    });
    expire();
    ElMessage.success("密码已更新，请重新登录");
  });
}
function load() {
  run(async (signal) => {
    const health = (url: string) =>
      request(url, { baseURL: "", signal }).then(
        () => "正常",
        () => "不可用",
      );
    const [live, ready, m, p] = await Promise.all([
      health("/health"),
      health("/ready"),
      get<Model[]>("/models", {}, signal).catch(() => null),
      auth.admin
        ? get<PageResult<unknown>>(
            "/admin/providers",
            { enabled: true },
            signal,
          ).catch(() => null)
        : null,
    ]);
    status.value = {
      "API 存活": live,
      "API 就绪": ready,
      控制台环境: import.meta.env.MODE,
      可用模型: m?.length,
      ...(auth.admin ? { "启用 Provider": p?.total } : {}),
      最近检查: new Date().toLocaleString(),
    };
  });
}
if (path === "/status") load();
</script>
<template>
  <div v-if="path === '/profile'" class="grid">
    <div class="card">
      <h2>账号信息</h2>
      <Details v-if="auth.user" :data="auth.user" /><button
        :disabled="busy"
        @click="run(auth.logout)"
      >
        退出登录
      </button>
    </div>
    <form class="card" @submit.prevent="save">
      <h2>修改密码</h2>
      <label
        >当前密码<input
          v-model="old"
          type="password"
          required
          autocomplete="current-password" /></label
      ><label
        >新密码<input
          v-model="password"
          type="password"
          autocomplete="new-password"
          required /></label
      ><label
        >确认密码<input
          v-model="check"
          type="password"
          required
          autocomplete="new-password" /></label
      ><button class="primary" :disabled="busy || check !== password">
        修改密码
      </button>
      <p>{{ error }}</p>
    </form>
  </div>
  <div v-else-if="path === '/status'" class="card">
    <Details v-if="status" :data="status" /><button
      :disabled="busy"
      @click="load"
    >
      重新检查
    </button>
  </div>
  <router-link v-else to="/">返回首页</router-link>
</template>
