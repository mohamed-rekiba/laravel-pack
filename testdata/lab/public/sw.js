// A service worker with no fetch handler. A port-mode window registers it;
// the no-port shim refuses it.
self.addEventListener("install", () => self.skipWaiting());
