<script setup lang="ts">
import { ref } from "vue";
import { ScanLine, Eye, EyeOff } from "lucide-vue-next";
import { useRoute, useRouter } from "vue-router";
import { safe, useAuth } from "../auth";
import { useAction } from "../api";
const auth = useAuth(),
  route = useRoute(),
  router = useRouter(),
  { busy, error, run } = useAction();
const name = ref(""),
  password = ref(""),
  show = ref(false);
function submit() {
  run(async () => {
    try {
      await auth.login(name.value, password.value);
      await router.replace(safe(route.query.next));
    } finally {
      password.value = "";
    }
  });
}
</script>
<template>
  <div class="login">
    <form class="card" @submit.prevent="submit">
      <strong><ScanLine /> LLM Inspector</strong>
      <h1>登录控制台</h1>
      <p>LLM 协议检测平台 · 调试对话，验证模型兼容性</p>
      <label
        >用户名<input
          v-model.trim="name"
          required
          maxlength="64"
          placeholder="请输入用户名"
          autocomplete="username"
      /></label>
      <label
        >密码
        <div class="row">
          <input
            v-model="password"
            required
            :type="show ? 'text' : 'password'"
            placeholder="请输入密码"
            autocomplete="current-password"
          /><button type="button" title="显示或隐藏密码" @click="show = !show">
            <EyeOff v-if="show" /><Eye v-else />
          </button></div
      ></label>
      <p class="warn">{{ error }}</p>
      <button class="primary" :disabled="busy">
        {{ busy ? "正在登录…" : "登录" }}
      </button>
    </form>
  </div>
</template>
