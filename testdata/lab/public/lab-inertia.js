// A small client of the Inertia protocol, in place of the React adapter, so
// the lab needs no npm. On the wire it does what the adapter does: a visit
// sends X-Inertia and gets the page as JSON, the address moves with
// pushState, and popstate shows the page of that history entry.
(() => {
	let page = JSON.parse(document.querySelector("script[data-page]").textContent);
	history.replaceState({ page }, "", page.url);

	const results = () => JSON.parse(sessionStorage.getItem("lab-results") || "[]");
	async function report(name, pass, detail) {
		sessionStorage.setItem("lab-results", JSON.stringify([...results(), { name, pass, detail }]));
		await fetch("/lab/report", { method: "POST", body: JSON.stringify({ name, pass, detail }) });
	}

	async function visit(method, url, data) {
		const headers = {
			"X-Inertia": "true",
			"X-Inertia-Version": page.version || "",
			"X-Requested-With": "XMLHttpRequest",
			Accept: "text/html, application/xhtml+xml",
		};
		if (data) headers["Content-Type"] = "application/json";
		const res = await fetch(url, { method, headers, body: data ? JSON.stringify(data) : undefined });
		const away = res.headers.get("X-Inertia-Location");
		if (res.status === 409 && away) {
			location.href = away;
			return;
		}
		page = await res.json();
		history.pushState({ page }, "", page.url);
		show();
	}

	addEventListener("popstate", (event) => {
		if (!event.state?.page) return;
		page = event.state.page;
		show();
	});

	async function show() {
		const { n, status } = page.props;
		const where = location.pathname + location.search;
		const step = sessionStorage.getItem("lab-inertia") || "start";
		const next = (name, then) => {
			sessionStorage.setItem("lab-inertia", name);
			setTimeout(then, 1000);
		};
		if (step === "start") {
			await report("page-load GET redirect", location.pathname === "/lab/inertia", "landed on " + where);
			next("visit", () => visit("GET", "/lab/inertia?n=2"));
		} else if (step === "visit") {
			await report("Inertia link visit", n === "2" && location.search === "?n=2", "prop n=" + n + ", address " + where);
			next("post", () => visit("POST", "/lab/inertia", { name: "lab" }));
		} else if (step === "post") {
			await report("Inertia form post, redirect, flash", status === "saved" && location.pathname === "/lab/inertia", "status " + status + ", address " + where);
			next("back", () => history.back());
		} else if (step === "back") {
			await report("Inertia back", n === "2" && location.search === "?n=2", "prop n=" + n + ", address " + where);
			next("forward", () => history.forward());
		} else if (step === "forward") {
			await report("Inertia forward", location.pathname === "/lab/inertia" && location.search === "", "prop n=" + n + ", address " + where);
			sessionStorage.setItem("lab-inertia", "done");
			const failed = results().filter((r) => !r.pass).length;
			await report("suite done", failed === 0, results().length + " checks, " + failed + " failed");
		}
		const list = document.getElementById("app");
		list.innerHTML = "<h1>No-port lab: all checks</h1><ul></ul>";
		for (const r of results()) {
			const li = document.createElement("li");
			li.style.color = r.pass ? "#0a7d32" : "#b00020";
			li.textContent = (r.pass ? "PASS " : "FAIL ") + r.name + ": " + r.detail;
			list.lastChild.appendChild(li);
		}
	}
	show();
})();
