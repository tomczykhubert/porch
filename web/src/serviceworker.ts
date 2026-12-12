// Registers the Service Worker (sw.ts) that serves the page from the browser's own cache, unless
// the config switched it off. It is registered after the page has loaded, so installing it never
// competes with the first visit.
export function mountServiceWorker(enabled: boolean): void {
  if (!enabled || !("serviceWorker" in navigator)) return;
  // Rejected in an insecure context (plain HTTP away from localhost) or when blocked: the page
  // works without it, only not instantly.
  const register = () => navigator.serviceWorker.register("/sw.js").catch(() => undefined);
  // main.js is a module script, so it always runs before the load event.
  window.addEventListener("load", register, { once: true });
}
