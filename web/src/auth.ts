import { defineStore } from "pinia";
import { ref, computed, watch } from "vue";
import { token, expire, get, request } from "./api";
import type { User } from "./types";
export const useAuth = defineStore("auth", () => {
  const user = ref<User>(),
    admin = computed(() => user.value?.role === "admin");
  watch(
    token,
    (v) => {
      if (!v) user.value = undefined;
    },
    { flush: "sync" },
  );
  async function restore() {
    const previous = token.value;
    const me = await get<User>("/auth/me");
    if (previous === token.value) user.value = me;
  }
  async function login(username: string, password: string) {
    const { data } = await request<{
      access_token: string;
      expires_in: number;
    }>("/auth/login", { method: "post", data: { username, password } });
    sessionStorage.setItem("jwt", data.access_token);
    token.value = data.access_token;
    await restore();
  }
  async function logout() {
    try {
      await request("/auth/logout", { method: "post" });
    } finally {
      expire();
    }
  }
  return { user, admin, restore, login, logout };
});
export function safe(path: unknown) {
  return typeof path === "string" &&
    /^\/(?:[a-z]+(?:\/\d+)?(?:\?all=1)?)?$/.test(path) &&
    path != "/login"
    ? path
    : "/";
}
export function guard(path: string, role?: string, restricted = false) {
  if (!role && path != "/login")
    return { path: "/login", query: { next: safe(path) } };
  if (role && path === "/login") return "/";
  if (restricted && role !== "admin") return "/403";
  return true;
}
