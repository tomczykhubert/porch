import { defineConfig, devices } from "@playwright/test";

// The new-tab speed measurement (docs/design.md §9), run by `make perf`: Porch behind the
// forward-auth stand-in at 200 ms per request. Apart from the e2e tests because it needs CDP
// (Chromium only), runs one test at a time so the numbers are not disturbed, and uses its own ports
// so it can run beside `make dev` and `make e2e`.
export default defineConfig({
  testDir: ".",
  testMatch: "*.perf.ts",
  workers: 1,
  retries: 0,
  timeout: 120_000,
  reporter: "list",
  use: { baseURL: "http://127.0.0.1:19000" },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
  webServer: [
    {
      command: "../../bin/porch -listen 127.0.0.1:19080 -config ../e2e/porch.yaml",
      url: "http://127.0.0.1:19080/healthz",
    },
    {
      command:
        "../../bin/authproxy -listen 127.0.0.1:19000 -login-listen 127.0.0.1:19001 -upstream http://127.0.0.1:19080 -delay 200ms -quiet",
      url: "http://127.0.0.1:19000/healthz",
    },
  ],
});
