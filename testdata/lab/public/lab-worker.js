// A dedicated worker that posts to the app, as a page would.
self.onmessage = async () => {
	try {
		const res = await fetch("/lab/post", { method: "POST", headers: { "Content-Type": "application/json" }, body: '{"from":"worker"}' });
		self.postMessage("status " + res.status);
	} catch (error) {
		self.postMessage("error " + error);
	}
};
