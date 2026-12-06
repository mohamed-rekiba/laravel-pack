// The pages work without this script. It adds the theme switch, the install
// tabs, the copy button, the Go and Rust switch, and the typed terminal.

const root = document.documentElement;

// Theme

function setTheme(theme) {
	root.dataset.theme = theme;
	for (const picture of document.querySelectorAll("picture[data-diagram]")) {
		const img = picture.querySelector("img");
		const source = picture.querySelector("source");
		if (source) source.remove();
		img.src = theme === "dark" ? picture.dataset.dark : picture.dataset.light;
	}
}

const savedTheme = localStorage.getItem("theme");
if (savedTheme) setTheme(savedTheme);

document.querySelector("[data-theme-toggle]")?.addEventListener("click", () => {
	const dark =
		root.dataset.theme === "dark" ||
		(!root.dataset.theme && matchMedia("(prefers-color-scheme: dark)").matches);
	const theme = dark ? "light" : "dark";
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

// Terminal: replays the transcript in the page. A line that starts with "$ "
// is typed; the other lines appear at once.

const terminal = document.querySelector("[data-terminal]");
const still = matchMedia("(prefers-reduced-motion: reduce)").matches;

function line(text) {
	const span = document.createElement("span");
	if (text.startsWith("$ ")) {
		const prompt = document.createElement("span");
		prompt.className = "prompt";
		prompt.textContent = "$ ";
		span.append(prompt, text.slice(2));
	} else {
		span.className = /^(build|write)\s/.test(text) ? "ok" : "dim";
		span.textContent = text;
	}
	return span;
}

const pause = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

async function replay(pre, lines) {
	const cursor = document.createElement("span");
	cursor.className = "cursor";
	for (;;) {
		pre.replaceChildren(cursor);
		for (const text of lines) {
			if (text.startsWith("$ ")) {
				const prompt = line("$ ");
				pre.insertBefore(prompt, cursor);
				const typed = document.createTextNode("");
				prompt.append(typed);
				for (const char of text.slice(2)) {
					typed.data += char;
					await pause(28 + Math.random() * 40);
				}
				await pause(350);
			} else {
				pre.insertBefore(line(text), cursor);
				await pause(110);
			}
			pre.insertBefore(document.createTextNode("\n"), cursor);
		}
		await pause(5000);
	}
}

if (terminal) {
	const lines = terminal.textContent.replace(/\n+$/, "").split("\n");
	if (still) {
		terminal.replaceChildren(...lines.flatMap((text) => [line(text), "\n"]));
	} else {
		replay(terminal, lines);
	}
}
