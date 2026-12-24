<script setup lang="ts">
import { ref, computed, watchEffect } from "vue";
import { useRoute } from "vue-router";
import {
  ScanLine,
  LayoutGrid,
  Wallet,
  ShieldCheck,
  Boxes,
  Server,
  MessagesSquare,
  History,
  ListChecks,
  PlusSquare,
  Layers,
  ChartColumn,
  Users,
  Activity,
  UserRound,
  PanelLeft,
  Moon,
  Sun,
  LogOut,
} from "lucide-vue-next";
import { useAuth } from "./auth";
import { useAction } from "./api";
const auth = useAuth(),
  route = useRoute(),
  { run, busy } = useAction();
const dark = ref(localStorage.theme === "dark"),
  compact = window.matchMedia("(max-width: 900px)"),
  mini = ref(compact.matches),
  online = ref(navigator.onLine);
compact.addEventListener("change", (event) => (mini.value = event.matches));
for (const event of ["online", "offline"])
  window.addEventListener(event, () => (online.value = navigator.onLine));
watchEffect(() => {
  localStorage.theme = dark.value ? "dark" : "light";
  document.documentElement.classList.toggle("dark", dark.value);
});
const groups = computed(() => [
  { label: "工作台", items: [["/", "系统概览", LayoutGrid] as const] },
  {
    label: "模型服务",
    items: auth.admin
      ? [
          ["/providers", "Provider 管理", Server] as const,
          ["/models", "模型管理", Boxes] as const,
        ]
      : [],
  },
  {
    label: "聊天调试",
    items: [
      ["/chat", "模型对话", MessagesSquare] as const,
      ["/logs", "调用记录", History] as const,
    ],
  },
  {
    label: "协议检测",
    items: [
      ["/cases", "检测用例", ListChecks] as const,
      ["/create", "创建任务", PlusSquare] as const,
      ["/tasks", "检测任务", Layers] as const,
      ["/reports", "检测报告", ChartColumn] as const,
    ],
  },
  {
    label: "系统",
    items: [
      ...(auth.admin
        ? [
            ["/users", "用户管理", Users] as const,
            ["/audit", "审计日志", ShieldCheck] as const,
          ]
        : []),
      ["/budget", "额度与授权", Wallet] as const,
      ["/status", "系统状态", Activity] as const,
      ["/profile", "个人中心", UserRound] as const,
    ],
  },
]);
</script>
<template>
  <div :class="{ mini, layout: auth.user }">
    <aside v-if="auth.user">
      <strong><ScanLine /><span>LLM Inspector</span></strong>
      <template v-for="g in groups" :key="g.label"
        ><section v-if="g.items.length">
          <small>{{ g.label }}</small><router-link
            v-for="[url, title, icon] in g.items"
            :key="url"
            :to="url"
            :title="title"
            @click="mini = compact.matches || mini"
            ><component :is="icon" /><span>{{ title }}</span></router-link
          >
        </section></template
      >
    </aside>
    <div class="workspace">
      <header :class="{ floating: !auth.user }">
        <template v-if="auth.user"
          ><button title="折叠菜单" @click="mini = !mini"><PanelLeft /></button
          ><span class="wide">LLM 协议检测平台　 / </span>{{ route.meta.title
          }}<i
        /></template>
        <button title="切换主题" @click="dark = !dark">
          <Sun v-if="dark" /><Moon v-else />
        </button>
        <template v-if="auth.user"
          ><router-link to="/profile"
            >{{ auth.user.nickname || auth.user.username }} ·
            {{ auth.admin ? "管理员" : "用户" }}</router-link
          ><button title="退出登录" :disabled="busy" @click="run(auth.logout)">
            <LogOut /></button
        ></template>
      </header>
      <div v-if="!online" class="warn">网络已断开，请检查连接</div>
      <main v-if="auth.user || route.path === '/login'">
        <h1 v-if="auth.user">{{ route.meta.title }}</h1>
        <router-view :key="route.fullPath" />
      </main>
    </div>
  </div>
</template>
