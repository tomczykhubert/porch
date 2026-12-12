import { BOOT_ELEMENT_ID, parseBootData } from "./boot";
import { mountClock } from "./clock";
import { mountStatus } from "./status";
import { markCurrentTab } from "./tabs";
import { mountThemeSwitch } from "./theme";
import { mountWeather, showWeather } from "./weather";

// The page itself is rendered on the server. The client marks the current tab, wires the theme
// switch, keeps the clock and the weather current; the search palette (#22) will mount from here too.
const boot = parseBootData(document.getElementById(BOOT_ELEMENT_ID)?.textContent);
markCurrentTab();
mountThemeSwitch();
mountClock(boot.locale);
if (boot.weather) showWeather(boot.weather, boot.locale);
mountWeather(boot.locale);
mountStatus(boot.labels ?? {});
