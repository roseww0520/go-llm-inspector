import { createApp, watch } from "vue";
import { createPinia } from "pinia";
import { createRouter, createWebHistory } from "vue-router";
import { ElMessage } from "element-plus";
import "element-plus/dist/index.css";
import "element-plus/theme-chalk/dark/css-vars.css";
import "./style.css";
import App from "./App.vue";
import { useAuth, guard } from "./auth";
import { token, expire, explain } from "./api";
const app = createApp(App).use(createPinia()),
  auth = useAuth();
const views = import.meta.glob("./views/*.vue");
const pages = [
  ["/login", "登录", "Login"],
  ["/", "系统概览", "Home"],
  ["/users", "用户管理", "Records"],
  ["/budget", "额度与授权", "Budget"],
  ["/audit", "审计日志", "Audit"],
  ["/providers", "Provider 管理", "Records"],
  ["/models", "模型管理", "Records"],
  ["/logs", "调用记录", "Records"],
  ["/chat", "模型对话", "Chat"],
  ["/cases", "检测用例", "Create"],
  ["/create", "创建任务", "Create"],
  ["/tasks", "检测任务", "Records"],
  ["/tasks/:id(\\d+)", "任务详情", "Task"],
  ["/reports", "检测报告", "Records"],
  ["/reports/:id(\\d+)", "检测报告", "Report"],
  ["/profile", "个人中心", "System"],
  ["/status", "系统状态", "System"],
  ["/403", "403 · 权限不足", "System"],
  ["/:pathMatch(.*)*", "404 · 页面不存在", "System"],
];
const router = createRouter({
  sensitive: true,
  strict: true,
  history: createWebHistory(),
  routes: pages.map(([path, title, name]) => ({
    path,
    meta: { title },
    component: views["./views/" + name + ".vue"],
  })),
});
router.beforeEach(async (to) => {
  if (token.value && !auth.user)
    try {
      await auth.restore();
    } catch (e) {
      expire();
      ElMessage.error(explain(e));
    }
  return guard(
    to.path === "/login" ? "/login" : to.fullPath,
    auth.user?.role,
    ["/users", "/models", "/providers", "/audit"].includes(to.path) ||
      to.query.all === "1",
  );
});
watch(token, (v) => {
  if (!v) void router.replace("/login");
});
app.use(router).mount("#app");
