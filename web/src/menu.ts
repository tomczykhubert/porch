import { element } from "./elements";
import type { SearchItem, WidgetField } from "./generated/api";
import { widgetRounds } from "./widgets";
import { askDue, menuRows, type WidgetView } from "./widgetstate";

// The rest of a widget's menu in the preview pane (docs/development/decisions/widgets.md): the
// figures its tile doesn't show, listed below the tile's. They are asked for with
// /api/widgets?key=K&menu=1 only while the pane shows the app, and a figure the app can't answer is
// not in the answer.

export interface Menus {
  /**
   * The list of an app's further figures, made the first time the pane shows the app and kept for
   * the next time; undefined for an app without.
   */
  listOf(item: SearchItem): HTMLElement | undefined;
  /** Asks for them: unless `always`, only when the last ask is REFRESH_MS old. */
  ask(item: SearchItem, always: boolean): void;
}

interface Menu {
  list: HTMLElement;
  refresh: () => Promise<void>;
  asked: number;
}

export function menus(): Menus {
  const made = new Map<string, Menu>();
  return {
    listOf(item) {
      const key = item.widgetMore ? item.widgetKey : undefined;
      if (!key) return undefined;
      let menu = made.get(key);
      if (!menu) {
        const list = element("dl", "preview-menu-list");
        list.setAttribute("aria-labelledby", "preview-menu-title"); // its heading in page.html
        const url = `/api/widgets?key=${encodeURIComponent(key)}&menu=1`;
        const refresh = widgetRounds([{ key, draw: (view) => drawMenu(list, view) }], url);
        menu = { list, refresh, asked: -Infinity };
        made.set(key, menu);
      }
      return menu.list;
    },
    ask(item, always) {
      const menu = made.get(item.widgetKey ?? "");
      const now = Date.now();
      if (!menu || !askDue(menu.asked, now, always)) return;
      menu.asked = now;
      void menu.refresh();
    },
  };
}

function drawMenu(list: HTMLElement, view: WidgetView): void {
  if (view.state === "pending") list.setAttribute("aria-busy", "true");
  else list.removeAttribute("aria-busy");
  list.replaceChildren(...menuRows(view).map(row));
}

/** A label and its figure, with the words a warning has for screen readers. */
function row(f: WidgetField): HTMLElement {
  const el = element("div", f.warn ? "preview-menu-row widget-warn" : "preview-menu-row");
  const value = element("dd", "preview-menu-value", f.value);
  value.append(element("span", "widget-unit", f.unit));
  if (f.warn) value.append(element("span", "visually-hidden", f.warnText ?? ""));
  el.append(element("dt", "preview-menu-label", f.label), value);
  return el;
}
