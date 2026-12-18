// Registers the Service Worker (sw.ts), unless the config switched it off.
export function mountServiceWorker(enabled: boolean): void {
  if (!enabled || !("serviceWorker" in navigator)) return;
  // Rejected in an insecure context (plain HTTP away from localhost) or when blocked: the page
  // works without it.
  const register = () => navigator.serviceWorker.register("/sw.js").catch(() => undefined);
  // After the load event, so installing never competes with the first visit. main.js is a module
  // script, so it always runs before that event.
  window.addEventListener("load", register, { once: true });
}
