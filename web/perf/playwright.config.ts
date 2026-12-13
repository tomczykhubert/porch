import { defineConfig, devices } from "@playwright/test";

// The new-tab speed measurement (docs/design.md §9), run by `make perf`: Porch behind the
// forward-auth stand-in at 200 ms per request. Apart from the e2e tests because it needs CDP
// (Chromium only), runs one test at a time so the numbers are not disturbed, and uses its own ports
// so it can run beside `make dev` and `make e2e`.

// The measured page is the e2e one, with its widgets reading the measurement's own fake apps: Porch
// gets the e2e config with their address in place of the e2e tests' (127.0.0.1:18090), written to
// bin/perf/porch.yaml (ignored by git, rewritten on every run), with the e2e icons copied over
// bin/perf/icons, since Porch reads its icons next to its config. An icon since removed from
// web/e2e/icons stays there, harmless: nothing links it. If the e2e config no longer names that
// address, the start fails: replacing nothing would measure widgets that read no fake apps.
const FAKEAPPS = "127.0.0.1:19190";
const E2E_FAKEAPPS = "127\\.0\\.0\\.1:18090";
const DIR = "../../bin/perf";
const CONFIG = `${DIR}/porch.yaml`;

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
      command:
        `grep -q '${E2E_FAKEAPPS}' ../e2e/porch.yaml || { echo "perf: web/e2e/porch.yaml names no 127.0.0.1:18090" >&2; exit 1; }; ` +
        `mkdir -p ${DIR}/icons && cp ../e2e/icons/* ${DIR}/icons/ && ` +
        `sed 's/${E2E_FAKEAPPS}/${FAKEAPPS}/g' ../e2e/porch.yaml > ${CONFIG} && ` +
        `exec ../../bin/porch -listen 127.0.0.1:19080 -config ${CONFIG}`,
      url: "http://127.0.0.1:19080/healthz",
      env: {
        E2E_IMMICH_KEY: "test-key",
        E2E_PVE_TOKEN_ID: "porch@pve!e2e",
        E2E_PVE_TOKEN_SECRET: "test-key",
      },
    },
    {
      // It answers 401 without a key, which is ready.
      command: `../../bin/fakeapps -listen ${FAKEAPPS} -dir ../../internal/widgets/testdata -key test-key`,
      url: `http://${FAKEAPPS}/ok/api/server/statistics`,
    },
    {
      command:
        "../../bin/authproxy -listen 127.0.0.1:19000 -login-listen 127.0.0.1:19001 -upstream http://127.0.0.1:19080 -delay 200ms -quiet",
      url: "http://127.0.0.1:19000/healthz",
    },
  ],
});
