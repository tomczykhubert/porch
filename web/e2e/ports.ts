// The ports of everything the end-to-end tests, the speed measurement and the screenshots start,
// derived from one base so several runs can go at once on one machine (docs/architecture.md §5).
// Without PORCH_TEST_PORTS the base is 18000: `make e2e` uses 18000/18001/18080/18090, `make perf`
// 19000/19001/19080/19190 (and 19500/19501/19580 with `PERF_BASE=…`) and `make screenshots`
// 20000/20001/20080/20190. Two runs on one machine need bases at least 3000 apart.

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

// Named by what listens there: the forward-auth stand-in (the address the tests open), its login
// page, Porch behind it, and the apps the widgets read (tools/fakeapps).
export const E2E = {
  standIn: BASE,
  loginPage: BASE + 1,
  porch: BASE + 80,
  fakeApps: BASE + 90,
};

// The speed measurement's own set, a thousand above, so it can run beside the e2e tests.
export const PERF = {
  standIn: BASE + 1000,
  loginPage: BASE + 1001,
  porch: BASE + 1080,
  fakeApps: BASE + 1190,
};

// The commit `make perf PERF_BASE=…` compares with, measured beside this checkout: its own stand-in,
// login page and Porch, half a thousand above the speed measurement's. It reads the same fake apps.
export const PERF_BASE_SIDE = {
  standIn: BASE + 1500,
  loginPage: BASE + 1501,
  porch: BASE + 1580,
};

// The README screenshots' own set (`make screenshots`), two thousand above, so they can be taken
// beside the e2e tests and the speed measurement.
export const SHOTS = {
  standIn: BASE + 2000,
  loginPage: BASE + 2001,
  porch: BASE + 2080,
  fakeApps: BASE + 2190,
};

// The port web/e2e/porch.yaml names for the fake apps; any other run gets a rewritten copy.
export const CONFIG_FAKEAPPS_PORT = 18090;

// A shell command that writes `dest` (a path under bin/) as `source`, a config naming the fake apps
// at port `sourceFakeApps`, with that address changed to `fakeApps`, and stops with a message if the
// source no longer names that address: replacing nothing would leave widgets that read no fake apps.
// The icons next to the source are linked beside the copy, where Porch looks for them.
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

// Where Playwright keeps a run's traces and screenshots: runs from one checkout must not share it,
// since each one clears it at the start and writes into it.
export const OUTPUT_DIR = BASE === DEFAULT_BASE ? "test-results" : `test-results-${BASE}`;
