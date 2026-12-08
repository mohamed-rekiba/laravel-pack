// cookieStore for a port-mode window on WebKitGTK. WebKitGTK's own
// cookieStore resolves set() and stores nothing (2.54), and an older WebKitGTK
// has none. document.cookie works, so this cookieStore reads and writes
// document.cookie. It runs at the start of each document, before the page's
// scripts.
(() => {
	if (!/^https?:$/.test(location.protocol)) return;
	const parse = () =>
		document.cookie
			.split("; ")
			.filter(Boolean)
			.map((pair) => {
				const at = pair.indexOf("=");
				return at < 0 ? { name: "", value: pair } : { name: pair.slice(0, at), value: pair.slice(at + 1) };
			});
	class CookieStore extends EventTarget {
		constructor() {
			super();
			this.onchange = null;
		}
		_find(arg) {
			const name = typeof arg === "string" ? arg : arg?.name;
			const list = parse();
			return name === undefined ? list : list.filter((c) => c.name === name);
		}
		async get(arg) {
			return this._find(arg)[0] ?? null;
		}
		async getAll(arg) {
			return this._find(arg);
		}
		// A cookie set here has the path "/" and SameSite=Strict by default,
		// as the Cookie Store API says.
		async set(arg, value) {
			const c = typeof arg === "string" ? { name: arg, value } : arg;
			let line = c.name + "=" + c.value + "; path=" + (c.path || "/") + "; samesite=" + (c.sameSite || "strict");
			if (c.expires != null) line += "; expires=" + new Date(c.expires).toUTCString();
			if (c.domain) line += "; domain=" + c.domain;
			document.cookie = line;
			this._changed([{ name: c.name, value: c.value }], []);
		}
		async delete(arg) {
			const c = typeof arg === "string" ? { name: arg } : arg;
			let line = c.name + "=; max-age=0; path=" + (c.path || "/");
			if (c.domain) line += "; domain=" + c.domain;
			document.cookie = line;
			this._changed([], [{ name: c.name }]);
		}
		_changed(changed, deleted) {
			const event = new Event("change");
			event.changed = changed;
			event.deleted = deleted;
			this.dispatchEvent(event);
			if (typeof this.onchange === "function") this.onchange(event);
		}
	}
	Object.defineProperty(window, "cookieStore", { configurable: true, value: new CookieStore() });
})();
