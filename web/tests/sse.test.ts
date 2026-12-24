// @vitest-environment jsdom
import { it, expect } from "vitest";
import { parse } from "../src/sse";
const stream = (text: string, split = false) =>
  new ReadableStream<Uint8Array>({
    start(c) {
      const bytes = new TextEncoder().encode(text);
      if (split) for (const b of bytes) c.enqueue(Uint8Array.of(b));
      else c.enqueue(bytes);
      c.close();
    },
  });
it.each(["\n", "\r\n"])("多行跨字节 %j", async (nl) => {
  const events: string[] = [];
  await parse(
    stream(
      [
        ": heartbeat",
        "",
        'data: {"content":',
        'data: "中文😀"}',
        "",
        "event: finish",
        "data: {}",
        "",
        "event: usage",
        "data: {}",
        "",
        "event: metrics",
        "data: {}",
        "",
        "data: [DONE]",
        "",
        "",
      ].join(nl),
      nl.length === 2,
    ),
    (e, d) => events.push(d.content || e),
  );
  expect(events).toEqual(["中文😀", "finish", "usage", "metrics"]);
});
it.each(["", "data: {", "event: error\ndata: {}\n\n", "data: {}\n\n"])(
  "拒绝异常 %s",
  async (s) => expect(parse(stream(s), () => {})).rejects.toThrow(),
);
it("idle", async () =>
  expect(parse(new ReadableStream(), () => {}, 5)).rejects.toThrow("超时"));
