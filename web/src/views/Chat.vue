<script setup lang="ts">
import { ref, reactive, computed, nextTick, onUnmounted, watch } from "vue";
import { useRoute } from "vue-router";
import MarkdownIt from "markdown-it";
import { ElMessage } from "element-plus";
import { Send, Square, Copy } from "lucide-vue-next";
import { request, useAction, explain } from "../api";
import { useAuth } from "../auth";
import { catalog } from "../catalog";
import { fmt, fields } from "../format";
import { streamChat } from "../sse";
import type { Model, Provider, ChatResponse, ChatRequest } from "../types";
const md = new MarkdownIt({ html: false, breaks: true }).disable([
  "image",
  "link",
  "autolink",
]);
const auth = useAuth(),
  { run, busy, error } = useAction(),
  route = useRoute();
const providers = ref<Provider[]>([]),
  models = ref<Model[]>([]),
  provider = ref(0),
  model = ref(0),
  available = computed(() =>
    models.value.filter(
      (m) => !provider.value || provider.value === m.provider_id,
    ),
  );
function load() {
  run(async (signal) => {
    const data = await catalog(auth.admin, signal);
    providers.value = data.providers;
    models.value = data.models.filter((m) => !m.external || m.can_chat);
    model.value =
      data.models.find((m) => m.id === Number(route.query.model))?.id || 0;
  });
}
load();
const selected = computed(() =>
  available.value.find((m) => m.id === model.value),
);
const settings = reactive({
  temperature: 0.7,
  max_tokens: 512,
  timeout_ms: 30000,
  stream: true,
});
const consent = ref(false);
watch(selected, (m, old) => {
  consent.value = false;
  if (m?.external) {
    settings.max_tokens = m.max_output_tokens;
  }
  if (m?.external || old?.external) {
    clear();
    prompt.value = "";
  }
  if (m && !m.support_stream) settings.stream = false;
});
type Message = {
  role: string;
  content: string;
  name: string;
  time: string;
  state?: string;
};
const history = ref<Message[]>([]),
  prompt = ref(""),
  input = ref(""),
  box = ref<HTMLElement>(),
  sending = ref(false);
const metrics = ref<Record<string, string | number | null>>({});
let current: AbortController | undefined,
  follow = true,
  frame = 0;
function scroll() {
  if (follow && !frame)
    frame = requestAnimationFrame(() => {
      frame = 0;
      if (box.value && follow) box.value.scrollTop = box.value.scrollHeight;
    });
}
onUnmounted(() => {
  current?.abort();
  current = undefined;
  cancelAnimationFrame(frame);
});
function clear() {
  history.value = [];
  metrics.value = {};
}
async function copy(text: string) {
  try {
    await navigator.clipboard.writeText(text);
    ElMessage.success("已复制");
  } catch {
    ElMessage.error("复制失败，请手动复制");
  }
}
async function send(again = false) {
  if (sending.value || !selected.value) return;
  if (selected.value.external && !consent.value) {
    ElMessage.warning("请先确认发送至百炼");
    return;
  }
  if (
    !Number.isInteger(settings.timeout_ms) ||
    settings.timeout_ms < 1 ||
    settings.timeout_ms > 120000 ||
    !Number.isInteger(settings.max_tokens) ||
    settings.max_tokens < 1 ||
    settings.max_tokens > 131072
  ) {
    ElMessage.warning("请填写有效的超时和最大 Token 数");
    return;
  }
  if (again) {
    input.value = history.value.at(-2)?.content || "";
    history.value.splice(-2);
  }
  const content = input.value.trim();
  if (!content) return;
  const now = () => new Date().toLocaleTimeString();
  history.value.push({ role: "user", name: "你", content, time: now() });
  const body: ChatRequest = {
    ...settings,
    temperature: selected.value.fixed_temperature ?? settings.temperature,
    model_id: model.value,
    allow_external: !!selected.value.external && consent.value,
    messages: [
      ...(prompt.value ? [{ role: "system", content: prompt.value }] : []),
      ...history.value
        .filter((m, i, a) =>
          m.role === "user"
            ? i === a.length - 1 || a[i + 1]?.state === "完成"
            : m.state === "完成",
        )
        .map(({ role, content }) => ({ role, content })),
    ],
  };
  const reply = reactive<Message>({
    role: "assistant",
    content: "",
    name: selected.value.code,
    time: now(),
    state: "生成中",
  });
  history.value.push(reply);
  consent.value = false;
  input.value = "";
  sending.value = true;
  follow = true;
  scroll();
  metrics.value = {
    stream: settings.stream ? "SSE" : "JSON",
    ttft_ms: null,
    duration_ms: null,
    prompt_tokens: null,
    completion_tokens: null,
    total_tokens: null,
    finish_reason: null,
    request_id: null,
  };
  const ctl = (current = new AbortController()),
    timeout = AbortSignal.timeout(body.timeout_ms + 5000),
    signal = AbortSignal.any([ctl.signal, timeout]);
  try {
    if (body.stream)
      await streamChat(
        body,
        signal,
        (event, data) => {
          if (current !== ctl || signal.aborted) return;
          if (event === "message") {
            reply.content += data.content || "";
            scroll();
          } else Object.assign(metrics.value, data);
        },
        (id) => {
          if (current === ctl) metrics.value.request_id = id;
        },
      );
    else {
      const { data, request_id } = await request<ChatResponse>("/chat", {
        method: "post",
        data: body,
        signal,
        timeout: 0,
      });
      if (current !== ctl) return;
      reply.content = data.content;
      Object.assign(metrics.value, data.usage, data.metrics, {
        request_id,
        finish_reason: data.finish_reason,
      });
    }
    reply.state = "完成";
  } catch (e) {
    reply.state = ctl.signal.aborted
      ? "已停止"
      : timeout.aborted
        ? "请求超时"
        : "失败 · " + explain(e);
  } finally {
    if (current === ctl) {
      sending.value = false;
      current = undefined;
      await nextTick();
      scroll();
    }
  }
}
</script>
<template>
  <div class="play">
    <div>
      <div class="card">
        <h2>模型与参数</h2>
        <button v-if="error" @click="load">重新加载</button>
        <fieldset :disabled="sending || busy">
          <label v-if="providers.length"
            >Provider<select v-model="provider" @change="model = 0">
              <option :value="0">全部服务</option>
              <option v-for="p in providers" :key="p.id" :value="p.id">
                {{ p.name }}
              </option>
            </select></label
          >
          <label
            >模型<select v-model="model" data-testid="model">
              <option :value="0">选择模型</option>
              <option v-for="m in available" :key="m.id" :value="m.id">
                {{ m.code }}{{ m.external ? " · 百炼" : "" }}
              </option>
            </select></label
          >
          <label v-if="selected?.external" class="warn"
            ><input
              type="checkbox"
              v-model="consent"
            />确认本次将提示词、历史和消息发送至北京百炼，可能计费。最多 16
            条、4096 字节，输出上限 64 Token。</label
          >
          <label
            ><input
              v-model="settings.stream"
              type="checkbox"
              :disabled="!selected?.support_stream"
            />
            SSE 流式输出</label
          >
          <label
            >System Prompt<textarea
              v-model="prompt"
              placeholder="可选 · 设置回答风格"
            />
          </label>
          <label
            >Temperature<span v-if="selected?.fixed_temperature != null">
              · 模型固定为 {{ selected.fixed_temperature.toFixed(1) }}</span
            ><template v-else
              ><input
                v-model.number="settings.temperature"
                type="range"
                min="0"
                max="2"
                step=".1"
              />{{ settings.temperature }}</template
            ></label
          >
          <label
            >最大 Token<input
              v-model.number="settings.max_tokens"
              type="number"
              min="1"
              max="131072"
          /></label>
          <label
            >超时 ms<input
              v-model.number="settings.timeout_ms"
              type="number"
              min="1"
              max="120000"
          /></label>
        </fieldset>
      </div>
    </div>
    <div class="card conversation">
      <div class="row">
        <b>{{ selected?.display_name || "对话工作区" }}</b><i /><button
          :disabled="sending || !history.length"
          @click="clear"
        >
          清空对话
        </button>
      </div>
      <div
        ref="box"
        class="messages"
        @scroll="
          follow =
            !!box && box.scrollHeight - box.scrollTop - box.clientHeight < 48
        "
      >
        <p v-if="!history.length">
          选择模型，发送第一条消息。对话仅保留在当前页面。
        </p>
        <article v-for="(m, j) in history" :key="j">
          <small>{{ m.name }} · {{ m.time }}　{{ m.state }}</small>
          <div v-if="m.role === 'user' || m.state === '生成中'" class="plain">
            {{ m.content }}
          </div>
          <template v-else>
            <!-- Markdown 关闭 HTML、链接、自动链接及远程图片。 -->
            <div class="answer" v-html="md.render(m.content)"></div>
            <button @click="copy(m.content)"><Copy />复制</button>
            <button
              v-for="(code, n) in Array.from(
                m.content.matchAll(/```[^\n]*\n([\s\S]*?)```/g),
              )"
              :key="n"
              @click="copy(code[1])"
            >
              复制代码 {{ n + 1 }}
            </button>
            <button
              v-if="j === history.length - 1"
              :disabled="sending || !selected"
              @click="send(true)"
            >
              重新生成
            </button></template
          >
        </article>
      </div>
      <textarea
        v-model="input"
        rows="3"
        placeholder="输入消息，Shift + Enter 换行"
        @keydown.enter.exact="
          !$event.isComposing && ($event.preventDefault(), send())
        "
      />
      <div class="row">
        <i /><button v-if="sending" @click="current?.abort()">
          <Square />停止生成</button
        ><button
          v-else
          class="primary"
          :disabled="
            !selected || !input.trim() || (selected.external && !consent)
          "
          @click="send()"
        >
          <Send />发送
        </button>
      </div>
    </div>
    <div class="card metrics">
      <h2>响应指标</h2>
      <p v-if="!history.length">等待请求</p>
      <div v-for="(v, k) in metrics" :key="k">
        <small>{{ fields[k] || k }}</small>
        <div>{{ fmt(v) }}</div>
      </div>
    </div>
  </div>
</template>
<style scoped>
.play {
  display: grid;
  grid-template-columns: 230px minmax(0, 1fr) 210px;
  gap: 16px;
  align-items: start;
}
fieldset {
  border: 0;
  padding: 0;
  min-width: 0;
}
.conversation {
  height: max(560px, calc(100dvh - 170px));
  display: flex;
  flex-direction: column;
}
.messages {
  flex: 1;
  overflow: auto;
}
.plain {
  white-space: pre-wrap;
  background: var(--bg);
  padding: 14px;
  border-radius: 10px;
}
article,
.metrics {
  overflow-wrap: anywhere;
}
article,
.metrics > div {
  margin: 14px 0;
}
.answer :deep(p) {
  color: var(--ink);
}
article button {
  font-size: 12px;
  margin-right: 6px;
}
@media (max-width: 1150px) {
  .play {
    grid-template-columns: 200px minmax(0, 1fr);
  }
  .metrics {
    grid-column: 1/-1;
  }
}
@media (max-width: 700px) {
  .play {
    display: block;
  }
}
</style>
