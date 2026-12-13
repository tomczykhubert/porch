import { BOOT_ELEMENT_ID, parseBootData } from "./boot";
import { mountClock } from "./clock";
import { mountPalette } from "./palette";
import { mountServiceWorker } from "./serviceworker";
import { mountSessionCheck } from "./sessioncheck";
import { mountStatus } from "./status";
import { markCurrentTab } from "./tabs";
import { mountThemeSwitch } from "./theme";
import { mountWeather, showWeather } from "./weather";
import { mountWidgets } from "./widgets";

// The page itself is rendered on the server. The client marks the current tab, wires the theme
// switch and the search palette, keeps the clock, the weather, the tile statuses and the widgets
// current, and
// registers the Service Worker and checks the session.
const boot = parseBootData(document.getElementById(BOOT_ELEMENT_ID)?.textContent);
markCurrentTab();
mountThemeSwitch();
mountClock(boot.locale);
if (boot.weather) showWeather(boot.weather, boot.locale);
mountWeather(boot.locale);
mountStatus(boot.labels ?? {});
mountWidgets(boot.labels ?? {});
// DELIBERATE SLOWDOWN, throwaway (#145): the palette waits as long as one proxy round trip.
setTimeout(() => mountPalette(boot.search ?? [], boot.webSearch, boot.labels ?? {}), 200);
mountServiceWorker(boot.serviceWorker);
mountSessionCheck(boot.user);
