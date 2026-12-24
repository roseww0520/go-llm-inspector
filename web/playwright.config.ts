import { defineConfig } from "@playwright/test";
export default defineConfig({
  workers: 1,
  timeout: 90000,
  use: {
    channel: process.env.CI ? undefined : "chrome",
    viewport: { width: 1440, height: 900 },
    trace: "off",
    video: "off",
    screenshot: "off",
  },
});
