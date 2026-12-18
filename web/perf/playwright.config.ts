import { defineConfig, devices } from "@playwright/test";
import {
  CONFIG_FAKEAPPS_PORT,
  OUTPUT_DIR,
  PERF,
  PERF_BASE_SIDE,
  writeConfigWithFakeApps,
} from "../e2e/ports";

// The new-tab speed measurement (docs/development/decisions/testing.md), run by `make perf`: Porch behind the
// forward-auth stand-in at 200 ms per request. Apart from the e2e tests because it needs CDP
// (Chromium only), runs one test at a time so the numbers are not disturbed, and uses its own ports
// so it can run beside `make dev` and `make e2e`.

// The measured page is the e2e one, with its widgets reading the measurement's own fake apps: Porch
// gets the e2e config with their address in place of the e2e tests' (writeConfigWithFakeApps),
// written to bin/ and rewritten on every run, with the e2e icons linked beside it, since Porch reads
// its icons next to its config. PORCH_TEST_PORTS moves the ports (e2e/ports.ts).
const CONFIG = `../../bin/perf-porch-${PERF.standIn}/porch.yaml`;

// `make perf PERF_BASE=<commit>` builds that commit into bin/perf-base, sets PERF_BASE_NAME, and
// measures it beside this checkout. Only its Porch, with its own e2e config and icons (an older
// Porch may not read a newer config), comes from there: the stand-in, the fake apps and this
// measurement are this checkout's, so both sides are measured by the same instrument and the base
// needs nothing but `make build`. Relative, like the other paths here: a checkout's path may have
// spaces.
const BASE_DIR = process.env.PERF_BASE_NAME ? "../../bin/perf-base" : undefined;
const BASE_CONFIG = `../../bin/perf-base-porch-${PERF_BASE_SIDE.standIn}/porch.yaml`;

const WIDGET_CREDENTIALS = {
  E2E_IMMICH_KEY: "test-key",
  E2E_PVE_TOKEN_ID: "porch@pve!e2e",
  E2E_PVE_TOKEN_SECRET: "test-key",
  E2E_SEERR_KEY: "test-key",
  E2E_FITNESS_KEY_ALICE: "test-key",
  E2E_FITNESS_KEY_BOB: "test-key",
};

const baseSideServers = (baseDir: string) => [
  {
    command:
      `${writeConfigWithFakeApps(`${baseDir}/web/e2e/porch.yaml`, CONFIG_FAKEAPPS_PORT, BASE_CONFIG, PERF.fakeApps)} && ` +
      `exec ${baseDir}/bin/porch -listen 127.0.0.1:${PERF_BASE_SIDE.porch} -config ${BASE_CONFIG}`,
    url: `http://127.0.0.1:${PERF_BASE_SIDE.porch}/healthz`,
    env: WIDGET_CREDENTIALS,
  },
  {
    command:
      `../../bin/authproxy -listen 127.0.0.1:${PERF_BASE_SIDE.standIn} -login-listen 127.0.0.1:${PERF_BASE_SIDE.loginPage} ` +
      `-upstream http://127.0.0.1:${PERF_BASE_SIDE.porch} -delay 200ms -quiet`,
    url: `http://127.0.0.1:${PERF_BASE_SIDE.standIn}/healthz`,
  },
];

export default defineConfig({
  testDir: ".",
  outputDir: OUTPUT_DIR,
  testMatch: "*.perf.ts",
  workers: 1,
  retries: 0,
  // Side by side, 30 pairs of tabs instead of 10 tabs: about two seconds a tab on a CI runner.
  timeout: BASE_DIR ? 600_000 : 120_000,
  reporter: "list",
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
  webServer: [
    {
      command:
        `${writeConfigWithFakeApps("../e2e/porch.yaml", CONFIG_FAKEAPPS_PORT, CONFIG, PERF.fakeApps)} && ` +
        `exec ../../bin/porch -listen 127.0.0.1:${PERF.porch} -config ${CONFIG}`,
      url: `http://127.0.0.1:${PERF.porch}/healthz`,
      env: WIDGET_CREDENTIALS,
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
    ...(BASE_DIR ? baseSideServers(BASE_DIR) : []),
  ],
});
