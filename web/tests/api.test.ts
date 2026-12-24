// @vitest-environment jsdom
import { it, expect } from "vitest";
import { failure, token, http, get } from "../src/api";
it.each([400, 401, 403, 404, 409, 429, 500, 502, 503, 504])(
  "HTTP %i",
  (status) => {
    token.value = "temporary";
    const e = failure(
      status,
      { code: 123, request_id: "sensitive" },
      "3",
      token.value,
    );
    expect(e.status).toBe(status);
    expect(e.message).not.toContain("sensitive");
    expect(e.retry).toBe(3);
    expect(!!token.value).toBe(status !== 401);
  },
);
it.each([0, 42])("响应 code %i", async (code) => {
  http.defaults.adapter = async (config) => ({
    config,
    status: 200,
    statusText: "",
    headers: {},
    data: { code, data: 5 },
  });
  if (code) await expect(get("/")).rejects.toMatchObject({ code });
  else expect(await get("/")).toBe(5);
});
