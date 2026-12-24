<script setup lang="ts">
import { ref, onMounted, onUnmounted, watch } from "vue";
import { init, use, type ECharts } from "echarts/core";
import { BarChart } from "echarts/charts";
import {
  GridComponent,
  TooltipComponent,
  LegendComponent,
} from "echarts/components";
import { CanvasRenderer } from "echarts/renderers";
use([
  BarChart,
  GridComponent,
  TooltipComponent,
  LegendComponent,
  CanvasRenderer,
]);
const props = defineProps<{
  names: string[];
  series: { name: string; data: (number | null)[]; stack?: string }[];
  categoryColors?: string[];
}>();
const el = ref<HTMLElement>();
let chart: ECharts | undefined, resize: ResizeObserver, theme: MutationObserver;
function draw() {
  const color = getComputedStyle(document.body).color;
  chart?.setOption(
    {
      animation: false,
      color: props.categoryColors || ["#7067ef", "#19b99a", "#efa347"],
      textStyle: { color },
      legend: { show: !props.categoryColors, bottom: 0, textStyle: { color } },
      grid: { top: 12, left: 10, right: 12, bottom: 42, containLabel: true },
      tooltip: { trigger: "axis", renderMode: "richText" },
      xAxis: {
        type: "category",
        data: props.names,
        axisLabel: {
          color,
          interval: 0,
          rotate: props.names.length > 4 ? 22 : 0,
          width: 105,
          overflow: "truncate",
        },
      },
      yAxis: {
        type: "value",
        axisLabel: { color },
        splitLine: { lineStyle: { color: "#8899bb33" } },
      },
      series: props.series.map((s) => ({
        ...s,
        type: "bar",
        colorBy: props.categoryColors ? "data" : "series",
        barMaxWidth: 32,
        itemStyle: { borderRadius: s.stack ? 0 : [5, 5, 0, 0] },
      })),
    },
    true,
  );
}
onMounted(() => {
  chart = init(el.value!);
  draw();
  resize = new ResizeObserver(() => chart?.resize());
  resize.observe(el.value!);
  theme = new MutationObserver(draw);
  theme.observe(document.documentElement, {
    attributes: true,
    attributeFilter: ["class"],
  });
});
watch(props, draw);
onUnmounted(() => {
  resize.disconnect();
  theme.disconnect();
  chart?.dispose();
});
</script>
<template><div ref="el" style="height: 240px"></div></template>
