<script setup lang="ts">
import { ref } from "vue";
import { get, useAction } from "../api";
import type { PageResult } from "../types";
type Event = {
  ID: number;
  UserID: number;
  Action: string;
  ResourceType: string;
  ResourceID: number;
  Result: string;
  RequestID: string;
  CreatedAt: string;
};
const { busy, error, run } = useAction(),
  q = ref(""),
  page = ref(1),
  data = ref<PageResult<Event>>();
function load(n: number) {
  run(async (signal) => {
    data.value = await get<PageResult<Event>>(
      "/admin/audit-logs",
      { page: n, page_size: 20, q: q.value.trim() },
      signal,
    );
    page.value = n;
  });
}
load(1);
</script>
<template>
  <div class="card">
    <form class="row" @submit.prevent="load(1)">
      <input
        v-model="q"
        placeholder="操作、资源类型或请求 ID"
        maxlength="128"
      /><button class="primary" :disabled="busy">精确查询</button><i />共
      {{ data?.total ?? 0 }} 条
    </form>
    <p class="warn">{{ error }}</p>
    <div class="scroll">
      <table>
        <thead>
          <tr>
            <th>时间</th>
            <th>用户</th>
            <th>操作</th>
            <th>资源</th>
            <th>结果</th>
            <th>请求 ID</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="e in data?.items" :key="e.ID">
            <td>{{ new Date(e.CreatedAt).toLocaleString() }}</td>
            <td>#{{ e.UserID }}</td>
            <td>{{ e.Action }}</td>
            <td>{{ e.ResourceType }} #{{ e.ResourceID }}</td>
            <td>{{ e.Result }}</td>
            <td>
              <code>{{ e.RequestID }}</code>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-if="!busy && !data?.items.length">暂无匹配记录</p>
    <div class="row">
      <button :disabled="busy || page === 1" @click="load(page - 1)">
        上一页</button
      >第 {{ page }} 页<button
        :disabled="busy || page * 20 >= (data?.total ?? 0)"
        @click="load(page + 1)"
      >
        下一页
      </button>
    </div>
  </div>
</template>
