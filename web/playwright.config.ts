import { defineConfig, devices } from "@playwright/test";
import { CONFIG_FAKEAPPS_PORT, E2E, OUTPUT_DIR, writeConfigWithFakeApps } from "./e2e/ports";

// End-to-end tests (docs/development/decisions/testing.md): Porch behind the forward-auth stand-in,
// in Chromium and WebKit. When PORCH_TEST_PORTS moves the ports (e2e/ports.ts), Porch gets a copy
// of the config that names that run's fake apps.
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
        E2E_NTFY_TOKEN: "test-key",
        // The fake apps take one key for everyone.
        E2E_FITNESS_KEY_ALICE: "test-key",
        E2E_FITNESS_KEY_BOB: "test-key",
      } as Record<string, string>,
    },
    // A page per tab count, no proxy (auth: none): the tab bar test opens them directly.
    ...Object.entries(E2E.tabPages).map(([count, port]) => ({
      command: `exec ../bin/porch -listen 127.0.0.1:${port} -config e2e/tabs/porch-${count}.yaml`,
      url: `http://127.0.0.1:${port}/healthz`,
    })),
    // A page per form of the background key, no proxy: the background test opens them directly.
    ...Object.entries(E2E.backgroundPages).map(([form, port]) => ({
      command: `exec ../bin/porch -listen 127.0.0.1:${port} -config e2e/backgrounds/porch-${form}.yaml`,
      url: `http://127.0.0.1:${port}/healthz`,
    })),
    // A page with many apps off the page, no proxy: the Other apps test opens it directly.
    {
      command: `exec ../bin/porch -listen 127.0.0.1:${E2E.otherAppsPage} -config e2e/otherapps/porch.yaml`,
      url: `http://127.0.0.1:${E2E.otherAppsPage}/healthz`,
    },
    {
      command: `exec ../bin/porch -listen 127.0.0.1:${E2E.otherAppsPlPage} -config e2e/otherapps/porch-pl.yaml`,
      url: `http://127.0.0.1:${E2E.otherAppsPlPage}/healthz`,
    },
    {
      // It answers 401 without a key, which is ready.
      command: `../bin/fakeapps -listen 127.0.0.1:${E2E.fakeApps} -dir ../internal/widgets/testdata -ntfy-dir ../internal/notifications/testdata -key test-key`,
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
