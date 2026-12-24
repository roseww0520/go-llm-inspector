<script setup lang="ts">
import { entries } from "./format";
defineProps<{ data: object }>();
</script>
<template>
  <dl>
    <template v-for="[k, v] in entries(data)" :key="k"
      ><dt>{{ k }}</dt>
      <dd>{{ v }}</dd></template
    >
  </dl>
</template>
