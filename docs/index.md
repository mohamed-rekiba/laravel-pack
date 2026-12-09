---
title: Build, pack, and ship a Laravel for Go or Rust app
description: laravel pack builds a Laravel for Go or Laravel for Rust app into a server binary with its frontend, or into a desktop app with a native window, for Linux, Windows, and macOS.
hide:
  - navigation
  - toc
---

<div class="lp-home" markdown="0">
<section class="wrap hero">
	<div class="pitch">
		<h1>Ship a Laravel for Go or Rust app to servers and desktops.</h1>
		<p class="lead">laravel pack builds your app with its frontend: a server binary, or a desktop app with a native window. One config file makes the packages for Linux, Windows, and macOS.</p>
		<div class="actions">
			<a class="button" href="guide/getting-started/">Get started</a>
			<a class="link" href="guide/">Read the guide</a>
		</div>
	</div>

	<figure class="hero-art"><!-- machine: written by scripts/site_machine.py --><svg class="machine" viewBox="-136 -160 529 487" role="img" aria-label="laravel-pack builds your app, and the packages for each platform ride out of it to dist/"><polygon class="shade" points="-5.2,-9.0 129.9,69.0 6.9,140.0 -128.2,62.0"/><polygon class="shade" points="77.9,85.0 284.0,204.0 235.6,232.0 29.4,113.0"/><g class="body"><polygon class="l" points="-103.9,-80.0 8.7,-15.0 8.7,125.0 -103.9,60.0"/><polygon class="r" points="112.6,-75.0 8.7,-15.0 8.7,125.0 112.6,65.0"/><polygon class="t" points="0.0,-140.0 112.6,-75.0 8.7,-15.0 -103.9,-80.0"/></g><g class="body lid"><polygon class="l" points="-110.8,-88.0 8.7,-19.0 8.7,-11.0 -110.8,-80.0"/><polygon class="r" points="119.5,-83.0 8.7,-19.0 8.7,-11.0 119.5,-75.0"/><polygon class="t" points="0.0,-152.0 119.5,-83.0 8.7,-19.0 -110.8,-88.0"/></g><polygon class="screen" points="-90.1,-58.0 -5.2,-9.0 -5.2,77.0 -90.1,28.0"/><circle class="dot" cx="-81.4" cy="-45.0" r="2.6"/><circle class="dot" cx="-73.6" cy="-40.5" r="2.6"/><circle class="dot" cx="-65.8" cy="-36.0" r="2.6"/><polyline class="code c0" style="--n: 0" pathLength="1" points="-79.7,-30.0 -31.2,-2.0"/><polyline class="code c1" style="--n: 1" pathLength="1" points="-71.0,-14.0 -32.9,8.0"/><polyline class="code c0" style="--n: 2" pathLength="1" points="-71.0,-3.0 -17.3,28.0"/><polyline class="code c1" style="--n: 3" pathLength="1" points="-62.4,13.0 -36.4,28.0"/><polyline class="code c0" style="--n: 4" pathLength="1" points="-71.0,19.0 -27.7,44.0"/><polyline class="code c1" style="--n: 5" pathLength="1" points="-79.7,25.0 -58.9,37.0"/><polygon class="slot" points="88.3,-23.0 32.9,9.0 32.9,61.0 88.3,29.0"/><g class="leg"><polygon class="l" points="60.6,79.0 67.5,83.0 67.5,123.0 60.6,119.0"/><polygon class="r" points="74.5,79.0 67.5,83.0 67.5,123.0 74.5,119.0"/><polygon class="t" points="67.5,75.0 74.5,79.0 67.5,83.0 60.6,79.0"/></g><g class="leg"><polygon class="l" points="221.7,172.0 228.6,176.0 228.6,216.0 221.7,212.0"/><polygon class="r" points="235.6,172.0 228.6,176.0 228.6,216.0 235.6,212.0"/><polygon class="t" points="228.6,168.0 235.6,172.0 228.6,176.0 221.7,172.0"/></g><g class="belt"><polygon class="l" points="38.1,58.0 237.3,173.0 237.3,183.0 38.1,68.0"/><polygon class="r" points="282.3,147.0 237.3,173.0 237.3,183.0 282.3,157.0"/><polygon class="t" points="83.1,32.0 282.3,147.0 237.3,173.0 38.1,58.0"/></g><clipPath id="belt-top"><polygon points="83.1,32.0 282.3,147.0 237.3,173.0 38.1,58.0"/></clipPath><g clip-path="url(#belt-top)"><g class="stripes"><polyline points="65.8,22.0 20.8,48.0"/><polyline points="83.1,32.0 38.1,58.0"/><polyline points="100.5,42.0 55.4,68.0"/><polyline points="117.8,52.0 72.7,78.0"/><polyline points="135.1,62.0 90.1,88.0"/><polyline points="152.4,72.0 107.4,98.0"/><polyline points="169.7,82.0 124.7,108.0"/><polyline points="187.1,92.0 142.0,118.0"/><polyline points="204.4,102.0 159.3,128.0"/><polyline points="221.7,112.0 176.7,138.0"/><polyline points="239.0,122.0 194.0,148.0"/><polyline points="256.3,132.0 211.3,158.0"/><polyline points="273.7,142.0 228.6,168.0"/><polyline points="291.0,152.0 245.9,178.0"/></g></g><polygon class="shade" points="294.4,212.0 384.5,264.0 327.3,297.0 237.3,245.0"/><g class="pallet"><polygon class="l" points="245.9,234.0 329.1,282.0 329.1,292.0 245.9,244.0"/><polygon class="r" points="377.6,254.0 329.1,282.0 329.1,292.0 377.6,264.0"/><polygon class="t" points="294.4,206.0 377.6,254.0 329.1,282.0 245.9,234.0"/></g><g class="pile"><g class="pkg"><polygon class="l" points="258.1,199.0 292.7,219.0 292.7,253.0 258.1,233.0"/><polygon class="r" points="327.3,199.0 292.7,219.0 292.7,253.0 327.3,233.0"/><polygon class="t" points="292.7,179.0 327.3,199.0 292.7,219.0 258.1,199.0"/></g><polyline class="tape" points="310.0,189.0 275.4,209.0"/><text class="box-label" transform="matrix(0.866 -0.5 0 1 300.5 236.5)">rpm</text></g><g class="pile"><g class="pkg"><polygon class="l" points="258.1,165.0 292.7,185.0 292.7,219.0 258.1,199.0"/><polygon class="r" points="327.3,165.0 292.7,185.0 292.7,219.0 327.3,199.0"/><polygon class="t" points="292.7,145.0 327.3,165.0 292.7,185.0 258.1,165.0"/></g><polyline class="tape" points="310.0,155.0 275.4,175.0"/><text class="box-label" transform="matrix(0.866 -0.5 0 1 300.5 202.5)">deb</text></g><g class="pile"><g class="pkg"><polygon class="l" points="296.2,221.0 330.8,241.0 330.8,275.0 296.2,255.0"/><polygon class="r" points="365.5,221.0 330.8,241.0 330.8,275.0 365.5,255.0"/><polygon class="t" points="330.8,201.0 365.5,221.0 330.8,241.0 296.2,221.0"/></g><polyline class="tape" points="348.1,211.0 313.5,231.0"/><text class="box-label" transform="matrix(0.866 -0.5 0 1 338.6 258.5)">zip</text></g><clipPath id="out-of-machine"><polygon points="43.3,55.0 43.3,21.0 77.9,1.0 77.9,-399.0 977.9,-399.0 977.9,455.0 43.3,455.0"/></clipPath><g clip-path="url(#out-of-machine)" style="--dx: 204.4px; --dy: 118.0px"><g class="ride" style="--k: 0; --rx: 61.3px; --ry: 35.4px"><g class="pkg-box"><g class="pkg"><polygon class="l" points="8.7,1.0 43.3,21.0 43.3,55.0 8.7,35.0"/><polygon class="r" points="77.9,1.0 43.3,21.0 43.3,55.0 77.9,35.0"/><polygon class="t" points="43.3,-19.0 77.9,1.0 43.3,21.0 8.7,1.0"/></g><polyline class="tape" points="60.6,-9.0 26.0,11.0"/><text class="box-label" transform="matrix(0.866 -0.5 0 1 51.1 38.5)">deb</text></g></g><g class="ride" style="--k: 1; --rx: 126.7px; --ry: 73.2px"><g class="pkg-box"><g class="pkg"><polygon class="l" points="8.7,1.0 43.3,21.0 43.3,55.0 8.7,35.0"/><polygon class="r" points="77.9,1.0 43.3,21.0 43.3,55.0 77.9,35.0"/><polygon class="t" points="43.3,-19.0 77.9,1.0 43.3,21.0 8.7,1.0"/></g><polyline class="tape" points="60.6,-9.0 26.0,11.0"/><text class="box-label" transform="matrix(0.866 -0.5 0 1 51.1 38.5)">exe</text></g></g><g class="ride" style="--k: 2; --rx: 192.1px; --ry: 110.9px"><g class="pkg-box"><g class="pkg"><polygon class="l" points="8.7,1.0 43.3,21.0 43.3,55.0 8.7,35.0"/><polygon class="r" points="77.9,1.0 43.3,21.0 43.3,55.0 77.9,35.0"/><polygon class="t" points="43.3,-19.0 77.9,1.0 43.3,21.0 8.7,1.0"/></g><polyline class="tape" points="60.6,-9.0 26.0,11.0"/><text class="box-label" transform="matrix(0.866 -0.5 0 1 51.1 38.5)">app</text></g></g></g></svg><!-- /machine --></figure>
</section>

<section class="wrap band convert" id="convert">
	<h2>From website to desktop app</h2>
	<p class="intro">Add a window to your Laravel for Go or Rust app, and laravel pack builds it as a native desktop app. The code stays the same.</p>
	<figure class="convert-scene" aria-label="The same app, first as a website in a browser, then as a desktop app in its own window">
		<div class="pane browser">
			<img src="assets/shots/dashboard-browser-light.webp#gh-light-mode-only" alt="An example app as a website: a fitness dashboard in a browser" width="1672" height="941" loading="lazy">
			<img src="assets/shots/dashboard-browser-dark.webp#gh-dark-mode-only" alt="An example app as a website: a fitness dashboard in a browser" width="1672" height="941" loading="lazy">
		</div>
		<div class="hub" aria-hidden="true">
			<svg class="cycle" viewBox="0 0 140 140"><path d="M28 52 A 46 46 0 0 1 112 52"/><path d="M112 34 L 113 53 L 95 49"/><path d="M112 88 A 46 46 0 0 1 28 88"/><path d="M28 106 L 27 87 L 45 91"/></svg>
			<span class="badge"><img src="assets/favicon.svg" alt="" width="44" height="44"></span>
		</div>
		<div class="pane app">
			<img src="assets/shots/dashboard-app-light.webp#gh-light-mode-only" alt="The same example app as a desktop app, in its own window" width="1672" height="941" loading="lazy">
			<img src="assets/shots/dashboard-app-dark.webp#gh-dark-mode-only" alt="The same example app as a desktop app, in its own window" width="1672" height="941" loading="lazy">
		</div>
		<ol class="convert-steps">
			<li><b>Your app</b><span>Laravel for Go or Rust</span></li>
			<li><b>Add a window</b><span>one block in the config</span></li>
			<li><b>Build</b><span><code>laravel-pack build</code></span></li>
			<li><b>Ship</b><span>.deb, .rpm, .exe, .app</span></li>
		</ol>
	</figure>
</section>

<section class="wrap band" id="modes">
	<h2>Two kinds of app</h2>
	<div class="modes">
		<div>
			<h3>A server</h3>
			<p>The server binary, with the assets folder next to it. Set <code>assets.embed</code>, and the binary holds the folder: copy one file to a server and run it.</p>
		</div>
		<div>
			<h3>A desktop app</h3>
			<p>Add a <code>window</code> block, and the app opens a native window. The end user needs no browser and no terminal. The app keeps its <code>APP_KEY</code> in the keychain.</p>
		</div>
	</div>
</section>

<section class="wrap band" id="targets">
	<div class="band-head">
		<h2>What it makes</h2>
		<p class="intro">One config file, and one command.</p>
	</div>
	<figure class="artifact" dir="ltr" aria-label="A config file, the build command, and the files it makes">
		<div class="card">
			<div class="file-name">laravel-pack.json</div>
<pre class="config">{
  <b>"name"</b>: "Notes",
  <b>"slug"</b>: "notes",
  <b>"version"</b>: "1.2.0",
  <b>"icon"</b>: "app-icon.png",
  <b>"window"</b>: {},
  <b>"linux"</b>:   { <b>"targets"</b>: ["tar.gz", "deb", "rpm"] },
  <b>"windows"</b>: { <b>"targets"</b>: ["exe", "zip"] },
  <b>"macos"</b>:   { <b>"targets"</b>: ["app", "zip"] }
}</pre>
		</div>
		<div class="card">
			<div class="run"><span class="prompt" aria-hidden="true">$</span> laravel-pack build</div>
			<div class="file-name">dist/</div>
			<ul class="files">
				<li>notes-1.2.0-linux-amd64.tar.gz <span>Linux</span></li>
				<li>notes_1.2.0_amd64.deb <span>Linux</span></li>
				<li>notes-1.2.0-1.x86_64.rpm <span>Linux</span></li>
				<li>notes-1.2.0-windows-amd64/ <span>Windows</span></li>
				<li>notes-1.2.0-windows-amd64.zip <span>Windows</span></li>
				<li>Notes-1.2.0-macos-arm64.app <span>macOS</span></li>
				<li>notes-1.2.0-macos-arm64.zip <span>macOS</span></li>
				<li>SHA256SUMS <span>checksums</span></li>
			</ul>
		</div>
	</figure>
</section>

<section class="wrap band how" id="how">
	<div class="how-head">
		<h2>How it works</h2>
		<div class="tabs" role="tablist" aria-label="Diagram">
			<button type="button" role="tab" data-tab="build" aria-controls="diagram-build" aria-selected="true">Build</button>
			<button type="button" role="tab" data-tab="run" aria-controls="diagram-run" aria-selected="false">Run</button>
		</div>
	</div>
	<p class="intro">The CLI builds the frontend, then builds the app, and ships the assets folder next to it or inside it. At run time, the app serves the frontend and, for a desktop app, opens a window on it.</p>
	<figure class="diagram" id="diagram-build" role="tabpanel">
		<a href="diagrams/how-it-builds.svg">
			<img src="diagrams/how-it-builds.svg#gh-light-mode-only" alt="How laravel pack builds an app" width="1300" height="700">
			<img src="diagrams/how-it-builds-dark.svg#gh-dark-mode-only" alt="How laravel pack builds an app" width="1300" height="700">
		</a>
		<figcaption>How the CLI builds the app. Select the diagram to open it full size.</figcaption>
	</figure>
	<figure class="diagram" id="diagram-run" role="tabpanel" hidden>
		<a href="diagrams/how-it-runs.svg">
			<img src="diagrams/how-it-runs.svg#gh-light-mode-only" alt="How a packed app runs" width="1150" height="680" loading="lazy">
			<img src="diagrams/how-it-runs-dark.svg#gh-dark-mode-only" alt="How a packed app runs" width="1150" height="680" loading="lazy">
		</a>
		<figcaption>What happens when the end user opens the app. Select the diagram to open it full size.</figcaption>
	</figure>
</section>

<section class="wrap band" id="start">
	<h2>Start</h2>
	<ol class="steps">
		<li>
			<h3>Install the CLI</h3>
			<div class="tabs" role="tablist" aria-label="Your computer" data-install-tabs>
				<button type="button" role="tab" data-tab="unix" aria-controls="install-unix" aria-selected="true">Linux and macOS</button>
				<button type="button" role="tab" data-tab="windows" aria-controls="install-windows" aria-selected="false">Windows</button>
			</div>
			<div class="command" id="install-unix" role="tabpanel">
				<code id="cmd-unix" dir="ltr">curl -fsSL https://mohamed-rekiba.github.io/laravel-pack/install.sh | sh</code>
				<button class="copy" type="button" data-copy="cmd-unix" data-copied="Copied" data-failed="Select and copy">Copy</button>
			</div>
			<div class="command" id="install-windows" role="tabpanel" hidden>
				<code id="cmd-windows" dir="ltr">powershell -ExecutionPolicy Bypass -c "irm https://mohamed-rekiba.github.io/laravel-pack/install.ps1 | iex"</code>
				<button class="copy" type="button" data-copy="cmd-windows" data-copied="Copied" data-failed="Select and copy">Copy</button>
			</div>
			<p>The script checks the download against the release's <code>SHA256SUMS</code>, and installs nothing when they do not match. Read it first: <a href="install.sh">install.sh</a>, <a href="install.ps1">install.ps1</a>.</p>
		</li>
		<li>
			<h3>Set up the app</h3>
			<div class="command">
				<code id="cmd-init" dir="ltr">laravel-pack init --desktop</code>
				<button class="copy" type="button" data-copy="cmd-init" data-copied="Copied" data-failed="Select and copy">Copy</button>
			</div>
			<p>In a Go app, <code>init</code> adds the runtime library to <code>go.mod</code>, and changes <code>laravel.Run</code> in <code>main.go</code> to <code>pack.Run</code>. In a Rust app, it adds the crate <code>laravel-pack</code> as an optional dependency, and puts <code>laravel_pack::run</code> in <code>src/main.rs</code> behind its feature. <code>init</code> prints each change.</p>
		</li>
		<li>
			<h3>Name the app</h3>
			<p>Set the name, the identifier, and the icon in <code>laravel-pack.json</code>.</p>
		</li>
		<li>
			<h3>Check and build</h3>
			<div class="command">
				<code id="cmd-build" dir="ltr">laravel-pack doctor &amp;&amp; laravel-pack build</code>
				<button class="copy" type="button" data-copy="cmd-build" data-copied="Copied" data-failed="Select and copy">Copy</button>
			</div>
			<p>The files are in <code>dist/</code>. <a href="guide/">The guide</a> explains each setting and target.</p>
		</li>
	</ol>
</section>

</div>
