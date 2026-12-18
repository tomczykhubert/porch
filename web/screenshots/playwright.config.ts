import { defineConfig, devices } from "@playwright/test";
import { OUTPUT_DIR, SHOTS, writeConfigWithFakeApps } from "../e2e/ports";

// The README's screenshots (docs/screenshots, docs/development/decisions/examples.md), taken by
// `make screenshots`: the sample config as alice, behind the forward-auth stand-in, in Chromium.
// Not run in CI: it writes the images, and comparing pixels across Chromium versions would be
// noise. It uses its own ports, so it can run beside `make dev`, `make e2e` and `make perf`.

// Porch gets the sample config with its widgets and status checks reading these fake apps instead
// of `make dev`'s on 8090 (writeConfigWithFakeApps), written to bin/ on every run with the sample's
// icons linked beside it. HTTPS_PROXY names a port where nothing listens, so the weather (the only
// address the sample's server reaches over HTTPS) never leaves the machine; the fake apps, over
// plain HTTP on loopback, still answer.
const SAMPLE = "../../examples/porch.yaml";
const SAMPLE_FAKEAPPS_PORT = 8090;
const CONFIG = `../../bin/shots-porch-${SHOTS.standIn}/porch.yaml`;
const KEY = "screenshot-key";

export default defineConfig({
  testDir: ".",
  outputDir: OUTPUT_DIR,
  testMatch: "*.shot.ts",
  workers: 1,
  retries: 0,
  reporter: "list",
  use: { baseURL: `http://127.0.0.1:${SHOTS.standIn}` },
  projects: [
    {
      name: "chromium",
      // The full Chromium in its new headless mode, not the headless shell Playwright uses by
      // default: the shell draws the glass (backdrop-filter) of the phone's search field and the
      // palette without its blur, so the page underneath shows through sharp, unlike in a browser.
      use: { ...devices["Desktop Chrome"], channel: "chromium" },
    },
  ],
  webServer: [
    {
      command:
        `${writeConfigWithFakeApps(SAMPLE, SAMPLE_FAKEAPPS_PORT, CONFIG, SHOTS.fakeApps)} && ` +
        `exec ../../bin/porch -listen 127.0.0.1:${SHOTS.porch} -config ${CONFIG}`,
      url: `http://127.0.0.1:${SHOTS.porch}/healthz`,
      env: {
        HTTPS_PROXY: "http://127.0.0.1:9",
        IMMICH_API_KEY: KEY,
        PROXMOX_TOKEN_ID: "porch@pve!screenshots",
        PROXMOX_TOKEN_SECRET: KEY,
        PBS_TOKEN_ID: "porch@pbs!screenshots",
        PBS_TOKEN_SECRET: KEY,
        SEERR_API_KEY: KEY,
        SONARR_API_KEY: KEY,
        RADARR_API_KEY: KEY,
        BAZARR_API_KEY: KEY,
        CLEANUPARR_API_KEY: KEY,
        PAPERLESS_API_KEY: KEY,
        JELLYFIN_API_KEY: KEY,
        SPARKYFITNESS_KEY_ALICE: KEY,
        SPARKYFITNESS_KEY_BOB: KEY,
      },
    },
    {
      // It answers 401 without a key, which is ready.
      command: `../../bin/fakeapps -listen 127.0.0.1:${SHOTS.fakeApps} -dir ../../internal/widgets/testdata -key ${KEY}`,
      url: `http://127.0.0.1:${SHOTS.fakeApps}/ok/api/server/statistics`,
    },
    {
      // Logged in as the first user, alice (group admins), with no delay: speed is not measured.
      command:
        `../../bin/authproxy -listen 127.0.0.1:${SHOTS.standIn} -login-listen 127.0.0.1:${SHOTS.loginPage} ` +
        `-upstream http://127.0.0.1:${SHOTS.porch} -delay 0 -quiet`,
      url: `http://127.0.0.1:${SHOTS.standIn}/healthz`,
    },
  ],
});
