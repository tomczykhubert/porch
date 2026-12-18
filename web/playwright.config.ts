import { defineConfig, devices } from "@playwright/test";
import { CONFIG_FAKEAPPS_PORT, E2E, OUTPUT_DIR, writeConfigWithFakeApps } from "./e2e/ports";

// End-to-end tests (docs/development/decisions/testing.md): Porch behind the forward-auth stand-in, on ports
// apart from `make dev`, in Chromium and WebKit. `make e2e` builds the binaries first.
// PORCH_TEST_PORTS moves every port (e2e/ports.ts), so two runs can go at once; Porch then gets a
// copy of the config naming that run's fake apps, written to bin/ (ignored by git).
const config = "e2e/porch.yaml";
const movedConfig = `../bin/e2e-${E2E.standIn}/porch.yaml`;
const porchStart =
  E2E.fakeApps === CONFIG_FAKEAPPS_PORT
    ? `exec ../bin/porch -listen 127.0.0.1:${E2E.porch} -config ${config}`
    : `${writeConfigWithFakeApps(config, CONFIG_FAKEAPPS_PORT, movedConfig, E2E.fakeApps)} && ` +
      `exec ../bin/porch -listen 127.0.0.1:${E2E.porch} -config ${movedConfig}`;
export default defineConfig({
  testDir: "e2e",
  outputDir: OUTPUT_DIR,
  // The forward-auth stand-in has one global state (logged in or out), so tests run one at a time.
  workers: 1,
  forbidOnly: !!process.env.CI,
  reporter: process.env.CI ? "github" : "list",
  // A failed test keeps a trace (requests, navigations, console), which CI uploads.
  use: { baseURL: `http://127.0.0.1:${E2E.standIn}`, trace: "retain-on-failure" },
  projects: [
    { name: "chromium", use: { ...devices["Desktop Chrome"] } },
    { name: "webkit", use: { ...devices["Desktop Safari"] } },
  ],
  webServer: [
    {
      command: porchStart,
      url: `http://127.0.0.1:${E2E.porch}/healthz`,
      env: {
        ...process.env,
        E2E_IMMICH_KEY: "test-key",
        E2E_PVE_TOKEN_ID: "porch@pve!e2e",
        E2E_PVE_TOKEN_SECRET: "test-key",
        E2E_SEERR_KEY: "test-key",
        // Each person's own key, by a variable of its own; the fake apps take one key for all.
        E2E_FITNESS_KEY_ALICE: "test-key",
        E2E_FITNESS_KEY_BOB: "test-key",
      } as Record<string, string>,
    },
    {
      // Many tabs, no proxy (auth: none): the tab bar test opens it directly.
      command: `exec ../bin/porch -listen 127.0.0.1:${E2E.manyTabs} -config e2e/tabs/porch-many.yaml`,
      url: `http://127.0.0.1:${E2E.manyTabs}/healthz`,
    },
    {
      // The apps the widgets read (tools/fakeapps); it answers 401 without a key, which is ready.
      command: `../bin/fakeapps -listen 127.0.0.1:${E2E.fakeApps} -dir ../internal/widgets/testdata -key test-key`,
      url: `http://127.0.0.1:${E2E.fakeApps}/ok/api/server/statistics`,
    },
    {
      command:
        `../bin/authproxy -listen 127.0.0.1:${E2E.standIn} -login-listen 127.0.0.1:${E2E.loginPage} ` +
        `-upstream http://127.0.0.1:${E2E.porch} -quiet`,
      url: `http://127.0.0.1:${E2E.standIn}/healthz`,
    },
  ],
});
