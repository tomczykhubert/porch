import { defineConfig, devices } from "@playwright/test";
import { OUTPUT_DIR, PERF, writeConfigWithFakeApps } from "../e2e/ports";

// The new-tab speed measurement (docs/design.md §9), run by `make perf`: Porch behind the
// forward-auth stand-in at 200 ms per request. Apart from the e2e tests because it needs CDP
// (Chromium only), runs one test at a time so the numbers are not disturbed, and uses its own ports
// so it can run beside `make dev` and `make e2e`.

// The measured page is the e2e one, with its widgets reading the measurement's own fake apps: Porch
// gets the e2e config with their address in place of the e2e tests' (writeConfigWithFakeApps),
// written to bin/ and rewritten on every run, with the e2e icons linked beside it, since Porch reads
// its icons next to its config. PORCH_TEST_PORTS moves the ports (e2e/ports.ts).
const CONFIG = `../../bin/perf-porch-${PERF.standIn}/porch.yaml`;

export default defineConfig({
  testDir: ".",
  outputDir: OUTPUT_DIR,
  testMatch: "*.perf.ts",
  workers: 1,
  retries: 0,
  timeout: 120_000,
  reporter: "list",
  use: { baseURL: `http://127.0.0.1:${PERF.standIn}` },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
  webServer: [
    {
      command:
        `${writeConfigWithFakeApps("../e2e/porch.yaml", CONFIG, PERF.fakeApps)} && ` +
        `exec ../../bin/porch -listen 127.0.0.1:${PERF.porch} -config ${CONFIG}`,
      url: `http://127.0.0.1:${PERF.porch}/healthz`,
      env: {
        E2E_IMMICH_KEY: "test-key",
        E2E_PVE_TOKEN_ID: "porch@pve!e2e",
        E2E_PVE_TOKEN_SECRET: "test-key",
      },
    },
    {
      // It answers 401 without a key, which is ready.
      command: `../../bin/fakeapps -listen 127.0.0.1:${PERF.fakeApps} -dir ../../internal/widgets/testdata -key test-key`,
      url: `http://127.0.0.1:${PERF.fakeApps}/ok/api/server/statistics`,
    },
    {
      command:
        `../../bin/authproxy -listen 127.0.0.1:${PERF.standIn} -login-listen 127.0.0.1:${PERF.loginPage} ` +
        `-upstream http://127.0.0.1:${PERF.porch} -delay 200ms -quiet`,
      url: `http://127.0.0.1:${PERF.standIn}/healthz`,
    },
  ],
});
