import { ApiError, base, failure, token } from "./api";
import type { ChatRequest, ChatResponse, Usage, Timing } from "./types";
type Frame = Partial<
  Usage & Timing & Pick<ChatResponse, "content" | "finish_reason">
>;
export async function parse(
  stream: ReadableStream<Uint8Array>,
  emit: (event: string, data: Frame) => void,
  idle = 35000,
) {
  const reader = stream.getReader(),
    decoder = new TextDecoder("utf-8", { fatal: true });
  let buffer = "",
    timer: ReturnType<typeof setTimeout> | undefined;
  try {
    for (;;) {
      // 字节、文本行、完整事件的边界彼此独立。
      const next = await Promise.race([
        reader.read(),
        new Promise<never>((_, reject) => {
          timer = setTimeout(
            () => reject(new ApiError(504, 0, 0, "", "流读取超时")),
            idle,
          );
        }),
      ]);
      clearTimeout(timer);
      if (next.done) throw new ApiError(502, 0, 0, "", "流提前结束，缺少 DONE");
      buffer += decoder.decode(next.value, { stream: true });
      const frames = buffer.split(/\r?\n\r?\n/);
      buffer = frames.pop()!;
      for (const frame of frames) {
        let event = "message";
        const lines: string[] = [];
        for (const line of frame.split(/\r?\n/)) {
          if (line.startsWith("event:")) event = line.slice(6).trim();
          if (line.startsWith("data:"))
            lines.push(line.slice(5).replace(/^ /, ""));
        }
        const data = lines.join("\n");
        if (!data.trim()) continue;
        if (event === "error")
          throw failure(502, JSON.parse(data), null, undefined);
        if (data.trim() === "[DONE]") return;
        if (["message", "finish", "metrics", "usage"].includes(event))
          emit(event, JSON.parse(data));
      }
    }
  } finally {
    clearTimeout(timer);
    await reader.cancel().catch(() => {});
    reader.releaseLock();
  }
}
export async function streamChat(
  body: ChatRequest,
  signal: AbortSignal,
  emit: (event: string, data: Frame) => void,
  onId: (id: string) => void,
) {
  const sent = token.value;
  const r = await fetch(base + "/chat", {
    method: "POST",
    body: JSON.stringify(body),
    headers: {
      Authorization: "Bearer " + sent,
      "Content-Type": "application/json",
    },
    signal,
  });
  onId(r.headers.get("x-request-id") || "");
  if (!r.ok || !r.body)
    throw failure(
      r.status,
      await r.json().catch(() => null),
      r.headers.get("retry-after"),
      sent,
    );
  await parse(r.body, emit, Math.min(35000, body.timeout_ms + 3000));
}
