import { defineConfig, devices } from "@playwright/test";

// End-to-end tests (docs/design.md §9): Porch behind the forward-auth stand-in, on ports apart from
// `make dev`, in Chromium and WebKit. `make e2e` builds the binaries first.
export default defineConfig({
  testDir: "e2e",
  // The forward-auth stand-in has one global state (logged in or out), so tests run one at a time.
  workers: 1,
  forbidOnly: !!process.env.CI,
  reporter: process.env.CI ? "github" : "list",
  // A failed test keeps a trace (requests, navigations, console), which CI uploads (#92).
  use: { baseURL: "http://127.0.0.1:18000", trace: "retain-on-failure" },
  projects: [
    { name: "chromium", use: { ...devices["Desktop Chrome"] } },
    { name: "webkit", use: { ...devices["Desktop Safari"] } },
  ],
  webServer: [
    {
      command: "../bin/porch -listen 127.0.0.1:18080 -config e2e/porch.yaml",
      url: "http://127.0.0.1:18080/healthz",
      env: {
        ...process.env,
        E2E_IMMICH_KEY: "test-key",
        E2E_PVE_TOKEN_ID: "porch@pve!e2e",
        E2E_PVE_TOKEN_SECRET: "test-key",
      } as Record<string, string>,
    },
    {
      // The apps the widgets read (tools/fakeapps); it answers 401 without a key, which is ready.
      command:
        "../bin/fakeapps -listen 127.0.0.1:18090 -dir ../internal/widgets/testdata -key test-key",
      url: "http://127.0.0.1:18090/ok/api/server/statistics",
    },
    {
      command:
        "../bin/authproxy -listen 127.0.0.1:18000 -login-listen 127.0.0.1:18001 -upstream http://127.0.0.1:18080 -quiet",
      url: "http://127.0.0.1:18000/healthz",
    },
  ],
});
