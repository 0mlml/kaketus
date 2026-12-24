import { mount } from "svelte";
import "../app.css";
import App from "./App.svelte";

mount(App, { target: document.getElementById("app")! });

// The service worker (and thus PWA install) only works in a secure context:
// HTTPS, or localhost. On plain-HTTP LAN setups this is silently skipped.
if ("serviceWorker" in navigator && window.isSecureContext) {
  navigator.serviceWorker.register("/sw.js").catch(() => {});
}
