import { BOOT_ELEMENT_ID, parseBootData } from "./boot";
import { mountClock } from "./clock";
import { mountNotifications } from "./notifications";
import { mountOtherApps } from "./otherapps";
import { mountPalette } from "./palette";
import { mountServiceWorker } from "./serviceworker";
import { mountSessionCheck } from "./sessioncheck";
import { mountStatus } from "./status";
import { mountTabBar } from "./tabbar";
import { mountThemeSwitch } from "./theme";
import { mountWeather, showWeather } from "./weather";
import { mountWidgets } from "./widgets";

// The page is rendered on the server; the client wires it and keeps it current.
const boot = parseBootData(document.getElementById(BOOT_ELEMENT_ID)?.textContent);
mountTabBar();
mountThemeSwitch();
mountClock(boot.locale);
if (boot.weather) showWeather(boot.weather, boot.locale);
mountWeather(boot.locale);
mountStatus(boot.labels ?? {}, boot.search ?? []);
mountWidgets(boot.labels ?? {});
mountNotifications(boot.user, boot.labels ?? {}, boot.locale);
const palette = mountPalette(boot.search ?? [], boot.webSearch, boot.labels ?? {});
mountOtherApps((query) => palette.open(query));
mountServiceWorker(boot.serviceWorker);
mountSessionCheck(boot.user);
