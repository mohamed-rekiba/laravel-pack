// PROTOTYPE: the bridge of laravel-pack puts this script first in each page.
// The webview treats a page of a custom scheme as less than a web page: it
// keeps no cookies and has no WebSocket. This script gives the page those
// parts of a browser, through the bridge:
//
//   - document.cookie and cookieStore read and write the bridge's jar.
//   - fetch and XHR to the window's origin carry the page secret.
//   - A worker of the window's origin gets the same, through worker.js.
//   - A WebSocket to the window's origin runs through the bridge.
//   - A service worker can't run on a custom scheme, so registering one fails
//     with a clear error.
(() => {
	const Native = window.WebSocket;
	const secret = "__PAGE_SECRET__";
	const header = "X-Laravel-Pack-Page";
	const bridge = "/_laravel-pack/";
	const sameOrigin = (input) => new URL(input, location.href).origin === location.origin;

	// Cookies: a copy of those that JS may read, with their paths. The bridge
	// puts the copy in the page, and sends it again with each response.
	let cookies = [];
	const takeCookies = (value) => {
		if (value) cookies = JSON.parse(decodeURIComponent(value.replace(/\+/g, " ")));
	};
	takeCookies("__PAGE_COOKIES__");
	// The path match of RFC 6265, section 5.1.4.
	const pathMatch = (request, path) =>
		request.startsWith(path) && (request.length === path.length || path.endsWith("/") || request[path.length] === "/");
	const ours = () => cookies.filter((c) => pathMatch(location.pathname, c.path));

	const open = XMLHttpRequest.prototype.open;
	const nativeFetch = window.fetch;
	const cookieURL = () => bridge + "cookie?path=" + encodeURIComponent(location.pathname);
	Object.defineProperty(document, "cookie", {
		configurable: true,
		get: () => ours().map((c) => c.name + "=" + c.value).join("; "),
		set: (line) => {
			// Synchronous, so the next request carries the cookie, even a
			// navigation that a script starts right after.
			const xhr = new XMLHttpRequest();
			open.call(xhr, "POST", cookieURL(), false);
			xhr.setRequestHeader(header, secret);
			xhr.send(String(line));
			takeCookies(xhr.getResponseHeader("X-Laravel-Pack-Cookies"));
		},
	});

	// cookieStore: the same jar, through promises. Cookies set here default to
	// the path "/", as the Cookie Store API says.
	class CookieStore extends EventTarget {
		constructor() {
			super();
			this.onchange = null;
		}
		_find(arg) {
			const name = typeof arg === "string" ? arg : arg?.name;
			const list = ours().map((c) => ({ name: c.name, value: c.value, path: c.path, domain: null, expires: null, secure: true, sameSite: "strict", partitioned: false }));
			return name === undefined ? list : list.filter((c) => c.name === name);
		}
		async get(arg) {
			return this._find(arg)[0] ?? null;
		}
		async getAll(arg) {
			return this._find(arg);
		}
		async set(arg, value) {
			const c = typeof arg === "string" ? { name: arg, value } : arg;
			let line = c.name + "=" + c.value + "; path=" + (c.path || "/");
			if (c.expires != null) line += "; expires=" + new Date(c.expires).toUTCString();
			if (c.domain) line += "; domain=" + c.domain;
			await this._send(line);
			this._changed([{ name: c.name, value: c.value }], []);
		}
		async delete(arg) {
			const c = typeof arg === "string" ? { name: arg } : arg;
			await this._send(c.name + "=; max-age=0; path=" + (c.path || "/"));
			this._changed([], [{ name: c.name }]);
		}
		async _send(line) {
			const res = await nativeFetch(cookieURL(), { method: "POST", headers: { [header]: secret }, body: line });
			takeCookies(res.headers.get("X-Laravel-Pack-Cookies"));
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

	// Each fetch and XHR to the window's origin carries the page secret, so
	// the bridge knows a page of the window sent it.
	window.fetch = async (input, init = {}) => {
		const url = input instanceof Request ? input.url : String(input);
		if (!sameOrigin(url)) return nativeFetch(input, init);
		const headers = new Headers(init.headers || (input instanceof Request ? input.headers : undefined));
		headers.set(header, secret);
		const res = await nativeFetch(input, { ...init, headers });
		takeCookies(res.headers.get("X-Laravel-Pack-Cookies"));
		return res;
	};
	XMLHttpRequest.prototype.open = function (method, url, ...rest) {
		open.call(this, method, url, ...rest);
		if (sameOrigin(url)) {
			this.setRequestHeader(header, secret);
			this.addEventListener("readystatechange", () => {
				if (this.readyState >= 2) takeCookies(this.getResponseHeader("X-Laravel-Pack-Cookies"));
			});
		}
	};

	// A worker of the window's origin loads with a mark, and the bridge puts
	// worker.js first in its script.
	const workerURL = (input) => {
		if (!sameOrigin(input)) return input;
		const url = new URL(input, location.href);
		url.searchParams.set("_laravel_pack_worker", "1");
		return url.href;
	};
	for (const name of ["Worker", "SharedWorker"]) {
		const NativeWorker = window[name];
		if (!NativeWorker) continue;
		window[name] = class extends NativeWorker {
			constructor(url, options) {
				super(workerURL(url), options);
			}
		};
	}

	if (navigator.serviceWorker) {
		navigator.serviceWorker.register = () =>
			Promise.reject(new DOMException("Service workers can't run in this app's window. Use the app's own notifications and storage.", "NotSupportedError"));
	}

	// WebSocket: a socket to the window's origin runs through the bridge.
	const socketBase = bridge + "ws/";
	const local = (input) => {
		const url = new URL(input, location.href);
		// A URL with a port, such as a local Reverb, is another server.
		const here = (url.hostname === "localhost" || url.hostname === location.hostname) && url.port === "";
		return (url.protocol === "ws:" || url.protocol === "wss:" || url.protocol === location.protocol) && here ? url : null;
	};

	class BridgeSocket extends EventTarget {
		static CONNECTING = 0;
		static OPEN = 1;
		static CLOSING = 2;
		static CLOSED = 3;

		constructor(input, protocols) {
			const url = local(input);
			if (!url) {
				return new Native(input, protocols);
			}
			super();
			this.url = url.href.replace(/^[a-z]+:/, "ws:");
			this.readyState = 0;
			this.protocol = "";
			this.extensions = "";
			this.bufferedAmount = 0;
			this.binaryType = "blob";
			this.onopen = this.onmessage = this.onerror = this.onclose = null;
			this._queue = Promise.resolve();
			this._open(url.pathname + url.search);
		}

		_emit(event) {
			this.dispatchEvent(event);
			const handler = this["on" + event.type];
			if (typeof handler === "function") handler.call(this, event);
		}

		async _open(path) {
			try {
				const res = await fetch(socketBase + "open?path=" + encodeURIComponent(path), { method: "POST" });
				if (!res.ok) throw new Error("open: " + res.status);
				const reader = res.body.getReader();
				const decoder = new TextDecoder();
				let buffer = "";
				for (;;) {
					const { value, done } = await reader.read();
					if (done) break;
					buffer += decoder.decode(value, { stream: true });
					let end;
					while ((end = buffer.indexOf("\n")) >= 0) {
						const line = JSON.parse(buffer.slice(0, end));
						buffer = buffer.slice(end + 1);
						if (line.t === "open") {
							this._id = line.id;
							this.readyState = 1;
							this._emit(new Event("open"));
							continue;
						}
						if (line.t === "close") {
							this._closed(line.code || 1005, line.reason || "");
							return;
						}
						this._emit(new MessageEvent("message", { data: this._data(line) }));
					}
				}
				this._closed(1006, "");
			} catch (error) {
				if (this.readyState < 3) {
					this._emit(new Event("error"));
					this._closed(1006, String(error));
				}
			}
		}

		_data(line) {
			if (line.t === "text") return line.d;
			const bytes = Uint8Array.from(atob(line.d), (c) => c.charCodeAt(0));
			return this.binaryType === "arraybuffer" ? bytes.buffer : new Blob([bytes]);
		}

		_closed(code, reason) {
			if (this.readyState === 3) return;
			this.readyState = 3;
			this._emit(new CloseEvent("close", { code, reason, wasClean: code !== 1006 }));
		}

		send(data) {
			if (this.readyState !== 1) throw new DOMException("The socket is not open.", "InvalidStateError");
			const type = typeof data === "string" ? "text" : "binary";
			const id = this._id;
			this._queue = this._queue.then(() =>
				fetch(socketBase + "send?id=" + id + "&type=" + type, { method: "POST", body: data }).then((res) => {
					if (!res.ok) this._closed(1006, "send: " + res.status);
				}),
			);
		}

		close(code = 1000, reason = "") {
			if (code !== 1000 && (code < 3000 || code > 4999)) throw new DOMException("The close code must be 1000, or from 3000 to 4999.", "InvalidAccessError");
			if (this.readyState >= 2) return;
			this.readyState = 2;
			const id = this._id;
			const query = "close?id=" + id + "&code=" + code + "&reason=" + encodeURIComponent(reason);
			this._queue.then(() => fetch(socketBase + query, { method: "POST" })).finally(() => this._closed(code, reason));
		}
	}

	window.WebSocket = BridgeSocket;
})();
