// The bridge puts this script first in a worker that the shim started, with
// a token. Each fetch and XHR of the worker to the page origin carries the
// page secret, as the page's own do.
(() => {
	const secret = "__PAGE_SECRET__";
	const header = "X-Laravel-Pack-Page";
	const sameOrigin = (input) => new URL(input, self.location.href).origin === self.location.origin;
	const nativeFetch = self.fetch;
	self.fetch = (input, init = {}) => {
		const url = input instanceof Request ? input.url : String(input);
		if (!sameOrigin(url)) return nativeFetch(input, init);
		const headers = new Headers(init.headers || (input instanceof Request ? input.headers : undefined));
		headers.set(header, secret);
		return nativeFetch(input, { ...init, headers });
	};
	if (self.XMLHttpRequest) {
		const open = XMLHttpRequest.prototype.open;
		XMLHttpRequest.prototype.open = function (method, url, ...rest) {
			open.call(this, method, url, ...rest);
			if (sameOrigin(url)) this.setRequestHeader(header, secret);
		};
	}
})();
