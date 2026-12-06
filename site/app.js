// The pages work without this script. It adds the theme switch, the install
// tabs, the Go and Rust tabs, and the copy buttons.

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
}

function showTheme() {
	if (toggle) toggle.textContent = isDark() ? "☾" : "☀";
}

const savedTheme = localStorage.getItem("theme");
if (savedTheme) setTheme(savedTheme);
showTheme();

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
for (const link of document.querySelectorAll(".diagrams a")) {
	link.addEventListener("click", () => {
		link.href = link.querySelector("img").currentSrc;
	});
}
