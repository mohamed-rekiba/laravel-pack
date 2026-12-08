// The bridge of laravel-pack loads this script first in each page of the
// app. A page of a custom scheme lacks parts of a browser. This script gives
// them back, through the bridge. See docs/window-protocol.md.
//
//   - document.cookie and cookieStore read and write the bridge's jar.
//   - fetch and XHR of the page origin carry the page secret.
//   - A URL of the app origin becomes a URL of the page origin.
//   - Links, window.open, and downloads follow the link policy.
//   - A worker of the page origin gets worker.js first.
//   - WebSocket, and EventSource on the message binding, run as channels.
(() => {
	const hook = "__PAGE_HOOK__";
	if (window[hook]) return;

	const secret = "__PAGE_SECRET__";
	const pageID = "__PAGE_ID__";
	const appOrigin = "__APP_ORIGIN__";
	const externalLinks = "__EXTERNAL_LINKS__";
	const secretHeader = "X-Laravel-Pack-Page";
	const cookiesHeader = "X-Laravel-Pack-Cookies";
	const streamHeader = "X-Laravel-Pack-Stream";
	const bodyHeader = "X-Laravel-Pack-Body";
	const bridge = "/_laravel-pack/";

	const nativeFetch = window.fetch.bind(window);
	const nativeOpen = XMLHttpRequest.prototype.open;
	const nativeWindowOpen = window.open.bind(window);

	// A custom scheme has an opaque origin, so compare scheme and host.
	const originOf = (url) => url.protocol + "//" + url.host;
	const pageOrigin = originOf(location);

	// pageURL resolves input, and moves a URL of the app origin to the page
	// origin.
	const pageURL = (input) => {
		const url = new URL(input instanceof Request ? input.url : String(input), location.href);
		if (originOf(url) === appOrigin && appOrigin !== pageOrigin) {
			return new URL(url.pathname + url.search + url.hash, pageOrigin + "/");
		}
		return url;
	};
	const ours = (url) => originOf(url) === pageOrigin;
	const web = (url) => url.protocol === "http:" || url.protocol === "https:";
	const pathOf = (url) => url.pathname + url.search;

	// call sends a request to the bridge, with the page secret.
	const call = (route, params, init = {}) =>
		nativeFetch(bridge + route + "?" + new URLSearchParams(params), {
			method: "POST",
			...init,
			headers: { [secretHeader]: secret, ...init.headers },
		});

	// Cookies: a copy of those that a script may read, with their paths. The
	// bridge sends the copy with each response, and the host sends it when
	// another window changes a cookie.
	let cookies = [];
	const takeCookies = (value) => {
		if (value) cookies = JSON.parse(decodeURIComponent(value.replace(/\+/g, " ")));
	};
	takeCookies("__PAGE_COOKIES__");
	// The path match of RFC 6265, section 5.1.4.
	const pathMatch = (request, path) =>
		request.startsWith(path) && (request.length === path.length || path.endsWith("/") || request[path.length] === "/");
	const visible = () => cookies.filter((c) => pathMatch(location.pathname, c.path));
	const cookieParams = () => ({ path: location.pathname });

	Object.defineProperty(document, "cookie", {
		configurable: true,
		get: () => visible().map((c) => c.name + "=" + c.value).join("; "),
		set: (line) => {
			// Synchronous, so the next request carries the cookie, even a page
			// load that a script starts at once.
			const xhr = new XMLHttpRequest();
			nativeOpen.call(xhr, "POST", bridge + "cookie?" + new URLSearchParams(cookieParams()), false);
			xhr.setRequestHeader(secretHeader, secret);
			xhr.send(String(line));
			takeCookies(xhr.getResponseHeader(cookiesHeader));
		},
	});

	// cookieStore: the same jar, through promises. A cookie set here has the
	// path "/" by default, as the Cookie Store API says.
	class CookieStore extends EventTarget {
		constructor() {
			super();
			this.onchange = null;
		}
		_find(arg) {
			const name = typeof arg === "string" ? arg : arg?.name;
			const list = visible().map((c) => ({ name: c.name, value: c.value, path: c.path, domain: null, expires: null, secure: true, sameSite: "strict", partitioned: false }));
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
			const res = await call("cookie", cookieParams(), { body: line });
			takeCookies(res.headers.get(cookiesHeader));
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

	// fetch and XHR: a request of the page origin carries the page secret, so
	// the bridge knows that a page of the window sent it.
	// On the message binding, a fetch can take the rest of a body that the
	// app flushes in lines: see inLines below.
	window.fetch = async (input, init = {}) => {
		const url = pageURL(input);
		if (!ours(url)) return nativeFetch(input, init);
		const request = new Request(url.href, input instanceof Request ? input : undefined);
		const headers = new Headers(init.headers || request.headers);
		headers.set(secretHeader, secret);
		if (!binding.nativeEvents) headers.set(streamHeader, pageID);
		const res = await nativeFetch(request, { ...init, headers });
		takeCookies(res.headers.get(cookiesHeader));
		const id = res.headers.get(bodyHeader);
		return id ? inLines(res, id, init.signal || request.signal) : res;
	};
	XMLHttpRequest.prototype.open = function (method, input, ...rest) {
		const url = pageURL(input);
		nativeOpen.call(this, method, url.href, ...rest);
		if (!ours(url)) return;
		this.setRequestHeader(secretHeader, secret);
		this.addEventListener("readystatechange", () => {
			if (this.readyState === 2) takeCookies(this.getResponseHeader(cookiesHeader));
		});
	};

	// Workers: a worker of the page origin loads with a token that works
	// once, and the bridge puts worker.js first in its script.
	const workerURL = (input) => {
		const url = pageURL(input);
		if (!ours(url)) return input;
		const xhr = new XMLHttpRequest();
		nativeOpen.call(xhr, "POST", bridge + "worker", false);
		xhr.setRequestHeader(secretHeader, secret);
		xhr.send();
		if (xhr.status === 200) url.searchParams.set("_laravel_pack_worker", xhr.responseText);
		return url.href;
	};
	for (const name of ["Worker", "SharedWorker"]) {
		const Native = window[name];
		if (!Native) continue;
		window[name] = class extends Native {
			constructor(url, options) {
				super(workerURL(url), options);
			}
		};
	}

	if (navigator.serviceWorker) {
		navigator.serviceWorker.register = () =>
			Promise.reject(new DOMException("Service workers can't run in this app's window.", "NotSupportedError"));
	}

	// Links that leave the app follow the link policy. A link of the page
	// origin with target _blank opens a new window of the app.
	const leave = (url) => {
		if (externalLinks !== "browser" || !web(url)) return false;
		call("window/external", { url: url.href }).catch(() => {});
		return true;
	};
	const openWindow = (url) => {
		call("window/open", { path: pathOf(url) + url.hash }).catch(() => {});
	};
	document.addEventListener("click", (event) => {
		if (event.defaultPrevented || event.button !== 0) return;
		const link = event.target instanceof Element && event.target.closest("a[href], area[href]");
		if (!link) return;
		const url = pageURL(link.href);
		if (!ours(url)) {
			if (leave(url)) event.preventDefault();
			return;
		}
		if (link.hasAttribute("download")) {
			event.preventDefault();
			call("download", { path: pathOf(url), name: link.getAttribute("download") }).catch(() => {});
			return;
		}
		const target = (link.getAttribute("target") || "").toLowerCase();
		if (target === "_blank" || event.ctrlKey || event.metaKey || event.shiftKey) {
			event.preventDefault();
			openWindow(url);
			return;
		}
		if (url.href !== link.href) {
			event.preventDefault();
			location.assign(url.href);
		}
	});
	document.addEventListener(
		"submit",
		(event) => {
			const form = event.target;
			if (!(form instanceof HTMLFormElement)) return;
			const button = event.submitter?.hasAttribute("formaction") ? event.submitter : null;
			const action = button ? button.getAttribute("formaction") : form.getAttribute("action");
			if (action === null) return;
			const url = pageURL(action);
			if (url.href !== new URL(action, location.href).href) {
				(button || form).setAttribute(button ? "formaction" : "action", url.href);
			}
		},
		true,
	);
	window.open = (input, target, features) => {
		if (input === undefined || input === "") return nativeWindowOpen(input, target, features);
		const url = pageURL(input);
		if (!ours(url)) {
			if (!web(url)) return nativeWindowOpen(url.href, target, features);
			// By the window policy, the window goes there: a webview has no
			// popups of another site.
			if (!leave(url)) location.assign(url.href);
			return null;
		}
		if (target === "_self" || target === "_parent" || target === "_top") {
			return nativeWindowOpen(url.href, target, features);
		}
		openWindow(url);
		return null;
	};

	// Channels: each WebSocket, and each EventSource on the message binding,
	// runs through the bridge. On the message binding, the host calls
	// deliver with each line after the open line. A line can come before
	// the page has the open line, so it waits.
	const channels = new Map();
	const waiting = new Map();
	const listen = (id, take) => {
		channels.set(id, take);
		for (const line of waiting.get(id) || []) take(line);
		waiting.delete(id);
	};
	const deliver = (id, line) => {
		const take = channels.get(id);
		if (take) take(line);
		else waiting.set(id, [...(waiting.get(id) || []), line]);
	};
	const forget = (id) => channels.delete(id);

	// The binding, picked once: how the lines of a channel reach the page.
	// See binding.go.
	const bindings = {
		// The answer to the open request streams the lines. The webview
		// streams any answer, so the native EventSource works.
		stream: {
			nativeEvents: true,
			receive(res, take) {
				const reader = res.body.getReader();
				const decoder = new TextDecoder();
				let buffer = "";
				(async () => {
					try {
						for (;;) {
							const { value, done } = await reader.read();
							if (done) break;
							buffer += decoder.decode(value, { stream: true });
							let end;
							while ((end = buffer.indexOf("\n")) >= 0) {
								const line = JSON.parse(buffer.slice(0, end));
								buffer = buffer.slice(end + 1);
								take(line);
								if (line.t === "close") return;
							}
						}
					} catch {
						// The stream broke: the page gets 1006.
					}
					take({ t: "close", code: 1006, reason: "" });
				})();
			},
		},
		// The answer is the open line, and the host calls deliver with each
		// line after it. The webview gives an answer only when it ends, so an
		// EventSource runs as a channel.
		message: {
			nativeEvents: false,
			async receive(res, take) {
				const open = await res.json();
				take(open);
				listen(open.id, take);
			},
		},
	};
	const binding = bindings["__BINDING__"];

	// openChannel opens a channel, and gives each line to take, the open
	// line first. It rejects when the bridge refuses the channel.
	const openChannel = async (route, params, take) => {
		const res = await call(route, { ...params, page: pageID });
		if (!res.ok) throw new Error(route + ": " + res.status);
		await binding.receive(res, take);
	};

	// inLines gives the page a Response whose body is the bridge's answer,
	// then each line of the channel id, until its close line.
	const inLines = async (res, id, signal) => {
		const first = new Uint8Array(await res.arrayBuffer());
		let done = false;
		const end = (controller, error) => {
			if (done) return;
			done = true;
			forget(id);
			error ? controller.error(error) : controller.close();
		};
		const body = new ReadableStream({
			start(controller) {
				if (first.length) controller.enqueue(first);
				listen(id, (line) => {
					if (done) return;
					if (line.t === "data") controller.enqueue(Uint8Array.from(atob(line.b), (c) => c.charCodeAt(0)));
					else if (line.t === "close") end(controller, line.code === 1000 ? null : new TypeError("the response broke off"));
				});
				signal?.addEventListener("abort", () => {
					call("body/close", { id, code: 1000 }).catch(() => {});
					end(controller, signal.reason);
				});
			},
			cancel() {
				done = true;
				forget(id);
				call("body/close", { id, code: 1000 }).catch(() => {});
			},
		});
		const headers = new Headers(res.headers);
		headers.delete(bodyHeader);
		headers.delete("Content-Length");
		const nullBody = [101, 204, 205, 304].includes(res.status);
		const out = new Response(nullBody ? null : body, { status: res.status, statusText: res.statusText, headers });
		Object.defineProperty(out, "url", { value: res.url });
		Object.defineProperty(out, "redirected", { value: res.redirected });
		return out;
	};

	// A socket of the page origin or the app origin runs through the bridge.
	// A URL with a port, such as a local Reverb, is another server.
	const socketURL = (input) => {
		const url = new URL(String(input), location.href);
		const host = url.port === "" && (url.hostname === location.hostname || url.hostname === new URL(appOrigin).hostname);
		const scheme = ["ws:", "wss:", "http:", "https:", location.protocol].includes(url.protocol);
		return host && scheme ? url : null;
	};
	const utf8 = new TextEncoder();
	const base64 = (bytes) => {
		let text = "";
		for (let i = 0; i < bytes.length; i += 0x8000) text += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
		return btoa(text);
	};
	const bytesOf = async (data) => {
		if (data instanceof Blob) return new Uint8Array(await data.arrayBuffer());
		if (data instanceof ArrayBuffer) return new Uint8Array(data);
		return new Uint8Array(data.buffer, data.byteOffset, data.byteLength);
	};

	const NativeWebSocket = window.WebSocket;
	class BridgeSocket extends EventTarget {
		constructor(input, protocols = []) {
			const url = socketURL(input);
			if (!url) return new NativeWebSocket(input, protocols);
			super();
			const list = typeof protocols === "string" ? [protocols] : [...protocols];
			if (new Set(list).size !== list.length) throw new DOMException("The subprotocols repeat.", "SyntaxError");
			url.protocol = url.protocol === "https:" || url.protocol === "wss:" ? "wss:" : "ws:";
			this.url = url.href;
			this.readyState = 0;
			this.protocol = "";
			this.extensions = "";
			this.bufferedAmount = 0;
			this.binaryType = "blob";
			this.onopen = this.onmessage = this.onerror = this.onclose = null;
			this._queue = [];
			this._sending = false;
			this._closing = null;
			openChannel("ws/open", { path: pathOf(url), protocols: list.join(",") }, (line) => this._take(line)).catch(() => this._fail());
		}

		_emit(event) {
			this.dispatchEvent(event);
			const handler = this["on" + event.type];
			if (typeof handler === "function") handler.call(this, event);
		}

		_take(line) {
			if (this.readyState === 3) return;
			const origin = originOf(new URL(this.url));
			switch (line.t) {
				case "open":
					this._id = line.id;
					if (this._closing) {
						this._sendClose();
						return;
					}
					this.protocol = line.protocol || "";
					this.readyState = 1;
					this._emit(new Event("open"));
					return;
				case "close":
					if (line.code === 1006) this._emit(new Event("error"));
					this._closed(line.code, line.reason || "");
					return;
				case "text":
					this._emit(new MessageEvent("message", { data: line.d, origin }));
					return;
				case "binary": {
					const bytes = Uint8Array.from(atob(line.d), (c) => c.charCodeAt(0));
					const data = this.binaryType === "arraybuffer" ? bytes.buffer : new Blob([bytes]);
					this._emit(new MessageEvent("message", { data, origin }));
				}
			}
		}

		_fail() {
			if (this.readyState === 3) return;
			this._emit(new Event("error"));
			this._closed(1006, "");
		}

		_closed(code, reason) {
			if (this.readyState === 3) return;
			this.readyState = 3;
			if (this._id) forget(this._id);
			this._emit(new CloseEvent("close", { code, reason, wasClean: code !== 1006 }));
		}

		send(data) {
			if (this.readyState === 0) throw new DOMException("The socket is not open yet.", "InvalidStateError");
			if (this.readyState !== 1) return;
			const text = typeof data === "string";
			const size = text ? utf8.encode(data).length : (data.size ?? data.byteLength);
			this.bufferedAmount += size;
			this._queue.push({ t: text ? "text" : "binary", data, size });
			this._flush();
		}

		// _flush sends the messages that wait as one request, one request at
		// a time, so the app gets them in order.
		async _flush() {
			if (this._sending || this._queue.length === 0) return;
			this._sending = true;
			const batch = this._queue.splice(0);
			try {
				const lines = await Promise.all(
					batch.map(async (m) => JSON.stringify({ t: m.t, d: m.t === "text" ? m.data : base64(await bytesOf(m.data)) })),
				);
				const res = await call("ws/send", { id: this._id }, { body: lines.join("\n") + "\n" });
				if (!res.ok) throw new Error("send: " + res.status);
				this.bufferedAmount -= batch.reduce((sum, m) => sum + m.size, 0);
			} catch {
				this._sending = false;
				this._fail();
				return;
			}
			this._sending = false;
			if (this._closing && this._queue.length === 0) this._sendClose();
			else this._flush();
		}

		close(code, reason = "") {
			if (code !== undefined && code !== 1000 && (code < 3000 || code > 4999)) {
				throw new DOMException("The close code must be 1000, or from 3000 to 4999.", "InvalidAccessError");
			}
			if (utf8.encode(reason).length > 123) throw new DOMException("The close reason is longer than 123 bytes.", "SyntaxError");
			if (this.readyState >= 2) return;
			this.readyState = 2;
			this._closing = { code: code ?? 1000, reason };
			if (this._id && !this._sending && this._queue.length === 0) this._sendClose();
		}

		// _sendClose asks the bridge to close the socket. The close line of
		// the app's answer ends it. With no answer, the socket ends anyway.
		_sendClose() {
			const { code, reason } = this._closing;
			call("ws/close", { id: this._id, code, reason }).catch(() => {});
			setTimeout(() => this._closed(code, reason), 5000);
		}
	}
	for (const [name, value] of Object.entries({ CONNECTING: 0, OPEN: 1, CLOSING: 2, CLOSED: 3 })) {
		Object.defineProperty(BridgeSocket, name, { value });
		Object.defineProperty(BridgeSocket.prototype, name, { value });
	}
	window.WebSocket = BridgeSocket;

	// EventSource: on the stream binding the webview streams the answer, so
	// the native EventSource works, with the URL moved to the page origin. On
	// the message binding, the webview gives the answer only when it ends, so
	// the stream runs as a channel.
	const NativeEventSource = window.EventSource;
	class BridgeEventSource extends EventTarget {
		constructor(input, options = {}) {
			const url = pageURL(input);
			if (!ours(url)) return new NativeEventSource(input, options);
			if (binding.nativeEvents) return new NativeEventSource(url.href, options);
			super();
			this.url = url.href;
			this.withCredentials = Boolean(options.withCredentials);
			this.readyState = 0;
			this.onopen = this.onmessage = this.onerror = null;
			this._lastId = "";
			this._retry = 3000;
			this._connect();
		}

		_emit(event) {
			this.dispatchEvent(event);
			const handler = this["on" + event.type];
			if (typeof handler === "function") handler.call(this, event);
		}

		_connect() {
			const params = { path: pathOf(new URL(this.url)) };
			if (this._lastId) params.lastId = this._lastId;
			openChannel("events/open", params, (line) => this._take(line)).catch(() => {
				// The app answered with no event stream: EventSource fails, and
				// does not try again.
				this.readyState = 2;
				this._emit(new Event("error"));
			});
		}

		_take(line) {
			if (this.readyState === 2) return;
			switch (line.t) {
				case "open":
					this._id = line.id;
					this.readyState = 1;
					this._emit(new Event("open"));
					return;
				case "retry":
					this._retry = Number(line.d);
					return;
				case "event":
					this._lastId = line.lastId || this._lastId;
					this._emit(new MessageEvent(line.event || "message", { data: line.d, lastEventId: this._lastId, origin: pageOrigin }));
					return;
				case "close":
					forget(this._id);
					// The stream ended: try again after the retry time.
					this.readyState = 0;
					this._emit(new Event("error"));
					setTimeout(() => {
						if (this.readyState === 0) this._connect();
					}, this._retry);
			}
		}

		close() {
			if (this.readyState === 2) return;
			this.readyState = 2;
			if (this._id) {
				forget(this._id);
				call("events/close", { id: this._id }).catch(() => {});
			}
		}
	}
	for (const [name, value] of Object.entries({ CONNECTING: 0, OPEN: 1, CLOSED: 2 })) {
		Object.defineProperty(BridgeEventSource, name, { value });
		Object.defineProperty(BridgeEventSource.prototype, name, { value });
	}
	if (NativeEventSource) window.EventSource = BridgeEventSource;

	// The page leaves: the bridge closes its channels with 1001.
	addEventListener("pagehide", () => {
		call("page/leave", { page: pageID }, { keepalive: true }).catch(() => {});
	});

	// The host calls the page through hook, a name for each start, so a page
	// of another site in the window can't take the calls.
	Object.defineProperty(window, hook, {
		value: Object.freeze({ deliver, cookies: takeCookies }),
	});

	// Wails runs a script in the page only after the page says that it is
	// ready. The app's pages don't load the Wails runtime, so the shim says it.
	if (window === window.top) {
		window.chrome?.webview?.postMessage("wails:runtime:ready");
		window.webkit?.messageHandlers?.external?.postMessage("wails:runtime:ready");
	}
})();
