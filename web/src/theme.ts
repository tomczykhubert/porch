/** The themes the switch goes through, in order. */
const THEMES = ["system", "light", "dark"] as const;
export type Theme = (typeof THEMES)[number];

/** Where the viewer's choice is kept; the inline script in the page's head reads the same key. */
const STORAGE_KEY = "porch-theme";

export function nextTheme(t: string): Theme {
  const i = THEMES.indexOf(t as Theme);
  return THEMES[(i + 1) % THEMES.length] ?? "system";
}

/**
 * Each press sets the next theme on <html data-theme>, which page.css reads. The server rendered
 * the button's label for each theme.
 */
export function mountThemeSwitch(): void {
  const button = document.querySelector<HTMLButtonElement>(".theme-switch");
  if (!button) return;
  const root = document.documentElement;
  const labels: Record<Theme, string | undefined> = {
    system: button.dataset.labelSystem,
    light: button.dataset.labelLight,
    dark: button.dataset.labelDark,
  };
  const showLabel = () => {
    const label = labels[root.dataset.theme as Theme] ?? "";
    button.setAttribute("aria-label", label);
    button.title = label;
  };
  showLabel(); // the head script may have restored a saved choice
  button.addEventListener("click", () => {
    const theme = nextTheme(root.dataset.theme ?? "system");
    root.dataset.theme = theme;
    try {
      localStorage.setItem(STORAGE_KEY, theme);
    } catch {
      // Storage blocked (private mode): the choice lasts for this page only.
    }
    showLabel();
  });
}
