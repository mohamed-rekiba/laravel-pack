// The pages work without this script. It adds the theme switch, the install
// tabs, the diagram tabs, the copy buttons, and the specks in the background.

const root = document.documentElement;

// Theme

const toggle = document.querySelector("[data-theme-toggle]");

// The page is dark unless the system or the visitor picks light.
function isDark() {
	if (root.dataset.theme) return root.dataset.theme === "dark";
	return !matchMedia("(prefers-color-scheme: light)").matches;
}

function setTheme(theme) {
	root.dataset.theme = theme;
	for (const picture of document.querySelectorAll("picture[data-diagram]")) {
		const img = picture.querySelector("img");
		const source = picture.querySelector("source");
		if (source) source.remove();
		img.src = theme === "dark" ? picture.dataset.dark : picture.dataset.light;
	}
	showTheme();
	specks.recolor();
}

function showTheme() {
	if (toggle) toggle.textContent = isDark() ? "☾" : "☀";
}

// Specks: small bits of the three inks that drift behind the page, to the
// right and up, as the boxes ride the belt out of the machine. They move at
// a quarter of the scroll, so they seem far away. A visitor who asks for
// reduced motion gets none.

const specks = (() => {
	const motion = matchMedia("(prefers-reduced-motion: no-preference)");
	const canvas = document.createElement("canvas");
	canvas.className = "specks";
	canvas.setAttribute("aria-hidden", "true");
	const ctx = canvas.getContext("2d");
	let inks = [];
	let bits = [];
	let frame = 0;
	let last = 0;

	function recolor() {
		const style = getComputedStyle(root);
		inks = ["--tool", "--dev", "--out", "--muted"].map((name) => style.getPropertyValue(name).trim());
	}

	function size() {
		const ratio = Math.min(devicePixelRatio || 1, 2);
		canvas.width = innerWidth * ratio;
		canvas.height = innerHeight * ratio;
		ctx.setTransform(ratio, 0, 0, ratio, 0, 0);
		const count = Math.min(90, Math.round((innerWidth * innerHeight) / 16000));
		while (bits.length < count) bits.push(bit());
		bits.length = count;
	}

	function bit() {
		const ink = Math.random();
		return {
			x: Math.random() * innerWidth,
			y: Math.random() * innerHeight,
			r: 1 + Math.random() * 2.2,
			square: Math.random() < 0.35,
			turn: Math.random() * Math.PI,
			spin: (Math.random() - 0.5) * 0.6,
			vx: 6 + Math.random() * 14,
			vy: -(2 + Math.random() * 6),
			sway: Math.random() * Math.PI * 2,
			alpha: 0.2 + Math.random() * 0.45,
			// Most bits are laravel-pack's ink; the others are less often seen.
			ink: ink < 0.4 ? 0 : ink < 0.6 ? 1 : ink < 0.8 ? 2 : 3,
		};
	}

	function draw(now) {
		const dt = Math.min((now - last) / 1000, 0.05);
		last = now;
		const w = innerWidth;
		const h = innerHeight;
		const shift = scrollY * 0.25;
		ctx.clearRect(0, 0, w, h);
		for (const b of bits) {
			b.x += b.vx * dt;
			b.y += b.vy * dt;
			b.sway += dt;
			b.turn += b.spin * dt;
			if (b.x > w + 10) b.x = -10;
			if (b.y < -h) b.y += h;
			const y = (((b.y - shift + Math.sin(b.sway) * 4) % h) + h) % h;
			ctx.globalAlpha = b.alpha;
			ctx.fillStyle = inks[b.ink];
			if (b.square) {
				ctx.save();
				ctx.translate(b.x, y);
				ctx.rotate(b.turn);
				ctx.fillRect(-b.r, -b.r, b.r * 2, b.r * 2);
				ctx.restore();
			} else {
				ctx.beginPath();
				ctx.arc(b.x, y, b.r, 0, Math.PI * 2);
				ctx.fill();
			}
		}
		frame = requestAnimationFrame(draw);
	}

	function start() {
		if (!ctx || !motion.matches) return stop();
		if (!canvas.isConnected) document.body.prepend(canvas);
		recolor();
		size();
		last = performance.now();
		cancelAnimationFrame(frame);
		frame = requestAnimationFrame(draw);
	}

	function stop() {
		cancelAnimationFrame(frame);
		canvas.remove();
	}

	addEventListener("resize", () => canvas.isConnected && size());
	motion.addEventListener("change", start);
	matchMedia("(prefers-color-scheme: light)").addEventListener("change", recolor);
	return { start, recolor };
})();

const savedTheme = localStorage.getItem("theme");
if (savedTheme) setTheme(savedTheme);
showTheme();

specks.start();

toggle?.addEventListener("click", () => {
	const theme = isDark() ? "light" : "dark";
	localStorage.setItem("theme", theme);
	setTheme(theme);
});

// Tabs: a group of buttons with data-tab, each naming the panel it shows.

function selectTab(group, name) {
	for (const button of group.querySelectorAll("[data-tab]")) {
		const on = button.dataset.tab === name;
		button.setAttribute("aria-selected", String(on));
		document.getElementById(button.getAttribute("aria-controls")).hidden = !on;
	}
}

for (const group of document.querySelectorAll("[role=tablist]")) {
	group.addEventListener("click", (event) => {
		const button = event.target.closest("[data-tab]");
		if (button) selectTab(group, button.dataset.tab);
	});
}

const installTabs = document.querySelector("[data-install-tabs]");
if (installTabs && /Windows/.test(navigator.userAgent)) selectTab(installTabs, "windows");

// Copy

for (const button of document.querySelectorAll("[data-copy]")) {
	const label = button.textContent;
	button.addEventListener("click", async () => {
		const text = document.getElementById(button.dataset.copy).textContent.trim();
		try {
			await navigator.clipboard.writeText(text);
			button.textContent = button.dataset.copied;
		} catch {
			button.textContent = button.dataset.failed;
		}
		setTimeout(() => {
			button.textContent = label;
		}, 1600);
	});
}

// A click on a diagram opens the SVG of the theme on screen.
for (const link of document.querySelectorAll(".diagram a")) {
	link.addEventListener("click", () => {
		link.href = link.querySelector("img").currentSrc;
	});
}

// The year of the copyright line is the year now. The HTML holds one for a
// visitor without JavaScript.
for (const year of document.querySelectorAll("[data-year]")) {
	year.textContent = String(new Date().getFullYear());
}
