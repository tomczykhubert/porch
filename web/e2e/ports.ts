// The ports of everything the end-to-end tests, the speed measurement and the screenshots start,
// derived from one base (PORCH_TEST_PORTS) so several runs can go at once on one machine. Two runs
// need bases more than LARGEST_OFFSET apart.

const DEFAULT_BASE = 18000;
const LARGEST_OFFSET = 2190; // the highest port a run uses (the screenshots' fake apps), above the base

function readBase(value: string | undefined): number {
  if (value === undefined || value === "") return DEFAULT_BASE;
  const base = Number(value);
  if (!Number.isInteger(base) || base < 1024 || base + LARGEST_OFFSET > 65535) {
    throw new Error(
      `PORCH_TEST_PORTS must be a whole number from 1024 to ${65535 - LARGEST_OFFSET}, got "${value}"`,
    );
  }
  return base;
}

export const BASE = readBase(process.env.PORCH_TEST_PORTS);

// tabPages are one Porch per tab count, without a proxy (e2e/tabs.spec.ts, configs
// e2e/tabs/porch-<count>.yaml), and backgroundPages one per form of the background key
// (e2e/background.spec.ts, configs e2e/backgrounds/porch-<form>.yaml), otherAppsPage one with
// apps off the page (e2e/otherapps.spec.ts, config e2e/otherapps/porch.yaml), otherAppsPlPage its
// Polish twin with a hundred of them; fakeApps are
// the apps the widgets read (tools/fakeapps).
export const E2E = {
  standIn: BASE,
  loginPage: BASE + 1,
  porch: BASE + 80,
  tabPages: { 3: BASE + 81, 8: BASE + 82, 50: BASE + 83 },
  backgroundPages: { plain: BASE + 84, image: BASE + 85, pair: BASE + 86 },
  otherAppsPage: BASE + 87,
  otherAppsPlPage: BASE + 88,
  fakeApps: BASE + 90,
};

// The speed measurement's own set, so it can run beside the e2e tests.
export const PERF = {
  standIn: BASE + 1000,
  loginPage: BASE + 1001,
  porch: BASE + 1080,
  fakeApps: BASE + 1190,
};

// The commit `make perf PERF_BASE=…` compares with, measured beside this checkout. It reads the
// same fake apps.
export const PERF_BASE_SIDE = {
  standIn: BASE + 1500,
  loginPage: BASE + 1501,
  porch: BASE + 1580,
};

// The README screenshots' own set (`make screenshots`).
export const SHOTS = {
  standIn: BASE + 2000,
  loginPage: BASE + 2001,
  porch: BASE + 2080,
  fakeApps: BASE + 2190,
};

// The port web/e2e/porch.yaml names for the fake apps; any other run gets a rewritten copy.
export const CONFIG_FAKEAPPS_PORT = 18090;

// A shell command that writes `dest` as a copy of `source` with the fake apps' port changed from
// `sourceFakeApps` to `fakeApps`. It stops if the source does not name that port: replacing nothing
// would leave widgets that read no fake apps. The icons next to the source are linked beside the
// copy, where Porch looks for them.
export function writeConfigWithFakeApps(
  source: string,
  sourceFakeApps: number,
  dest: string,
  fakeApps: number,
): string {
  const from = `127\\.0\\.0\\.1:${sourceFakeApps}`;
  const sourceDir = `$(cd "$(dirname ${source})" && pwd)`;
  return (
    `grep -q '${from}' ${source} || { echo "${source} names no 127.0.0.1:${sourceFakeApps}" >&2; exit 1; }; ` +
    `mkdir -p "$(dirname ${dest})" && ` +
    `sed 's/${from}/127.0.0.1:${fakeApps}/g' ${source} > ${dest} && ` +
    `ln -sfn "${sourceDir}/icons" "$(dirname ${dest})/icons"`
  );
}

// Runs from one checkout must not share Playwright's output directory: each clears it at the
// start.
export const OUTPUT_DIR = BASE === DEFAULT_BASE ? "test-results" : `test-results-${BASE}`;
