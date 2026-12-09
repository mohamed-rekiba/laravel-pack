---
title: ابنِ تطبيق Laravel for Go أو Rust ووزّعه
description: يبني laravel pack تطبيق Laravel for Go أو Laravel for Rust في ملف خادم تنفيذي مع واجهته، أو في تطبيق سطح مكتب بنافذة أصلية، لأنظمة Linux وWindows وmacOS.
hide:
  - navigation
  - toc
---

<div class="lp-home" markdown="0">
<section class="wrap hero">
	<div class="pitch">
		<h1>وزّع تطبيق <bdi class="nowrap">Laravel for Go</bdi> أو Rust على الخوادم وأجهزة سطح المكتب.</h1>
		<p class="lead">يبني laravel pack تطبيقك مع واجهته: ملفًا تنفيذيًا للخادم، أو تطبيق سطح مكتب بنافذة أصلية. ومن ملف إعداد واحد يصنع حزم Linux وWindows وmacOS.</p>
		<div class="actions">
			<a class="button" href="guide/getting-started/">ابدأ</a>
			<a class="link" href="guide/">اقرأ الدليل</a>
		</div>
	</div>

	<figure class="hero-art"><!-- machine: written by scripts/site_machine.py --><svg class="machine" viewBox="-136 -160 529 487" role="img" aria-label="يبني laravel-pack تطبيقك، وتخرج منه حزمة لكل نظام إلى dist/"><polygon class="shade" points="-5.2,-9.0 129.9,69.0 6.9,140.0 -128.2,62.0"/><polygon class="shade" points="77.9,85.0 284.0,204.0 235.6,232.0 29.4,113.0"/><g class="body"><polygon class="l" points="-103.9,-80.0 8.7,-15.0 8.7,125.0 -103.9,60.0"/><polygon class="r" points="112.6,-75.0 8.7,-15.0 8.7,125.0 112.6,65.0"/><polygon class="t" points="0.0,-140.0 112.6,-75.0 8.7,-15.0 -103.9,-80.0"/></g><g class="body lid"><polygon class="l" points="-110.8,-88.0 8.7,-19.0 8.7,-11.0 -110.8,-80.0"/><polygon class="r" points="119.5,-83.0 8.7,-19.0 8.7,-11.0 119.5,-75.0"/><polygon class="t" points="0.0,-152.0 119.5,-83.0 8.7,-19.0 -110.8,-88.0"/></g><polygon class="screen" points="-90.1,-58.0 -5.2,-9.0 -5.2,77.0 -90.1,28.0"/><circle class="dot" cx="-81.4" cy="-45.0" r="2.6"/><circle class="dot" cx="-73.6" cy="-40.5" r="2.6"/><circle class="dot" cx="-65.8" cy="-36.0" r="2.6"/><polyline class="code c0" style="--n: 0" pathLength="1" points="-79.7,-30.0 -31.2,-2.0"/><polyline class="code c1" style="--n: 1" pathLength="1" points="-71.0,-14.0 -32.9,8.0"/><polyline class="code c0" style="--n: 2" pathLength="1" points="-71.0,-3.0 -17.3,28.0"/><polyline class="code c1" style="--n: 3" pathLength="1" points="-62.4,13.0 -36.4,28.0"/><polyline class="code c0" style="--n: 4" pathLength="1" points="-71.0,19.0 -27.7,44.0"/><polyline class="code c1" style="--n: 5" pathLength="1" points="-79.7,25.0 -58.9,37.0"/><polygon class="slot" points="88.3,-23.0 32.9,9.0 32.9,61.0 88.3,29.0"/><g class="leg"><polygon class="l" points="60.6,79.0 67.5,83.0 67.5,123.0 60.6,119.0"/><polygon class="r" points="74.5,79.0 67.5,83.0 67.5,123.0 74.5,119.0"/><polygon class="t" points="67.5,75.0 74.5,79.0 67.5,83.0 60.6,79.0"/></g><g class="leg"><polygon class="l" points="221.7,172.0 228.6,176.0 228.6,216.0 221.7,212.0"/><polygon class="r" points="235.6,172.0 228.6,176.0 228.6,216.0 235.6,212.0"/><polygon class="t" points="228.6,168.0 235.6,172.0 228.6,176.0 221.7,172.0"/></g><g class="belt"><polygon class="l" points="38.1,58.0 237.3,173.0 237.3,183.0 38.1,68.0"/><polygon class="r" points="282.3,147.0 237.3,173.0 237.3,183.0 282.3,157.0"/><polygon class="t" points="83.1,32.0 282.3,147.0 237.3,173.0 38.1,58.0"/></g><clipPath id="belt-top"><polygon points="83.1,32.0 282.3,147.0 237.3,173.0 38.1,58.0"/></clipPath><g clip-path="url(#belt-top)"><g class="stripes"><polyline points="65.8,22.0 20.8,48.0"/><polyline points="83.1,32.0 38.1,58.0"/><polyline points="100.5,42.0 55.4,68.0"/><polyline points="117.8,52.0 72.7,78.0"/><polyline points="135.1,62.0 90.1,88.0"/><polyline points="152.4,72.0 107.4,98.0"/><polyline points="169.7,82.0 124.7,108.0"/><polyline points="187.1,92.0 142.0,118.0"/><polyline points="204.4,102.0 159.3,128.0"/><polyline points="221.7,112.0 176.7,138.0"/><polyline points="239.0,122.0 194.0,148.0"/><polyline points="256.3,132.0 211.3,158.0"/><polyline points="273.7,142.0 228.6,168.0"/><polyline points="291.0,152.0 245.9,178.0"/></g></g><polygon class="shade" points="294.4,212.0 384.5,264.0 327.3,297.0 237.3,245.0"/><g class="pallet"><polygon class="l" points="245.9,234.0 329.1,282.0 329.1,292.0 245.9,244.0"/><polygon class="r" points="377.6,254.0 329.1,282.0 329.1,292.0 377.6,264.0"/><polygon class="t" points="294.4,206.0 377.6,254.0 329.1,282.0 245.9,234.0"/></g><g class="pile"><g class="pkg"><polygon class="l" points="258.1,199.0 292.7,219.0 292.7,253.0 258.1,233.0"/><polygon class="r" points="327.3,199.0 292.7,219.0 292.7,253.0 327.3,233.0"/><polygon class="t" points="292.7,179.0 327.3,199.0 292.7,219.0 258.1,199.0"/></g><polyline class="tape" points="310.0,189.0 275.4,209.0"/><text class="box-label" transform="matrix(0.866 -0.5 0 1 300.5 236.5)">rpm</text></g><g class="pile"><g class="pkg"><polygon class="l" points="258.1,165.0 292.7,185.0 292.7,219.0 258.1,199.0"/><polygon class="r" points="327.3,165.0 292.7,185.0 292.7,219.0 327.3,199.0"/><polygon class="t" points="292.7,145.0 327.3,165.0 292.7,185.0 258.1,165.0"/></g><polyline class="tape" points="310.0,155.0 275.4,175.0"/><text class="box-label" transform="matrix(0.866 -0.5 0 1 300.5 202.5)">deb</text></g><g class="pile"><g class="pkg"><polygon class="l" points="296.2,221.0 330.8,241.0 330.8,275.0 296.2,255.0"/><polygon class="r" points="365.5,221.0 330.8,241.0 330.8,275.0 365.5,255.0"/><polygon class="t" points="330.8,201.0 365.5,221.0 330.8,241.0 296.2,221.0"/></g><polyline class="tape" points="348.1,211.0 313.5,231.0"/><text class="box-label" transform="matrix(0.866 -0.5 0 1 338.6 258.5)">zip</text></g><clipPath id="out-of-machine"><polygon points="43.3,55.0 43.3,21.0 77.9,1.0 77.9,-399.0 977.9,-399.0 977.9,455.0 43.3,455.0"/></clipPath><g clip-path="url(#out-of-machine)" style="--dx: 204.4px; --dy: 118.0px"><g class="ride" style="--k: 0; --rx: 61.3px; --ry: 35.4px"><g class="pkg-box"><g class="pkg"><polygon class="l" points="8.7,1.0 43.3,21.0 43.3,55.0 8.7,35.0"/><polygon class="r" points="77.9,1.0 43.3,21.0 43.3,55.0 77.9,35.0"/><polygon class="t" points="43.3,-19.0 77.9,1.0 43.3,21.0 8.7,1.0"/></g><polyline class="tape" points="60.6,-9.0 26.0,11.0"/><text class="box-label" transform="matrix(0.866 -0.5 0 1 51.1 38.5)">deb</text></g></g><g class="ride" style="--k: 1; --rx: 126.7px; --ry: 73.2px"><g class="pkg-box"><g class="pkg"><polygon class="l" points="8.7,1.0 43.3,21.0 43.3,55.0 8.7,35.0"/><polygon class="r" points="77.9,1.0 43.3,21.0 43.3,55.0 77.9,35.0"/><polygon class="t" points="43.3,-19.0 77.9,1.0 43.3,21.0 8.7,1.0"/></g><polyline class="tape" points="60.6,-9.0 26.0,11.0"/><text class="box-label" transform="matrix(0.866 -0.5 0 1 51.1 38.5)">exe</text></g></g><g class="ride" style="--k: 2; --rx: 192.1px; --ry: 110.9px"><g class="pkg-box"><g class="pkg"><polygon class="l" points="8.7,1.0 43.3,21.0 43.3,55.0 8.7,35.0"/><polygon class="r" points="77.9,1.0 43.3,21.0 43.3,55.0 77.9,35.0"/><polygon class="t" points="43.3,-19.0 77.9,1.0 43.3,21.0 8.7,1.0"/></g><polyline class="tape" points="60.6,-9.0 26.0,11.0"/><text class="box-label" transform="matrix(0.866 -0.5 0 1 51.1 38.5)">app</text></g></g></g></svg><!-- /machine --></figure>
</section>

<section class="wrap band convert" id="convert">
	<h2>من موقع إلى تطبيق سطح مكتب</h2>
	<p class="intro">أضف نافذة إلى تطبيق Laravel for Go أو Rust، فيبنيه laravel pack تطبيقَ سطح مكتب أصليًا. ويبقى الكود كما هو.</p>
	<figure class="convert-scene" aria-label="التطبيق نفسه، أولًا موقعًا في المتصفح، ثم تطبيق سطح مكتب في نافذته">
		<div class="pane browser">
			<img src="../assets/shots/dashboard-browser-light.webp#gh-light-mode-only" alt="تطبيق مثال موقعًا: لوحة لياقة بدنية في المتصفح" width="1672" height="941" loading="lazy">
			<img src="../assets/shots/dashboard-browser-dark.webp#gh-dark-mode-only" alt="تطبيق مثال موقعًا: لوحة لياقة بدنية في المتصفح" width="1672" height="941" loading="lazy">
		</div>
		<div class="hub" aria-hidden="true">
			<svg class="cycle" viewBox="0 0 140 140"><path d="M28 52 A 46 46 0 0 1 112 52"/><path d="M112 34 L 113 53 L 95 49"/><path d="M112 88 A 46 46 0 0 1 28 88"/><path d="M28 106 L 27 87 L 45 91"/></svg>
			<span class="badge"><img src="../assets/favicon.svg" alt="" width="44" height="44"></span>
		</div>
		<div class="pane app">
			<img src="../assets/shots/dashboard-app-light.webp#gh-light-mode-only" alt="تطبيق المثال نفسه تطبيقَ سطح مكتب، في نافذته" width="1672" height="941" loading="lazy">
			<img src="../assets/shots/dashboard-app-dark.webp#gh-dark-mode-only" alt="تطبيق المثال نفسه تطبيقَ سطح مكتب، في نافذته" width="1672" height="941" loading="lazy">
		</div>
		<ol class="convert-steps">
			<li><b>تطبيقك</b><span>Laravel for Go أو Rust</span></li>
			<li><b>أضف نافذة</b><span>كتلة واحدة في الإعدادات</span></li>
			<li><b>ابنِ</b><span><code dir="ltr">laravel-pack build</code></span></li>
			<li><b>وزّع</b><span><span dir="ltr">.deb, .rpm, .exe, .app</span></span></li>
		</ol>
	</figure>
</section>

<section class="wrap band" id="modes">
	<h2>نوعان من التطبيقات</h2>
	<div class="modes">
		<div>
			<h3>خادم</h3>
			<p>ملف الخادم التنفيذي، وبجانبه مجلد الأصول. فعّل <code>assets.embed</code> ليحمل الملف المجلد بداخله: انسخ ملفًا واحدًا إلى الخادم وشغّله.</p>
		</div>
		<div>
			<h3>تطبيق سطح مكتب</h3>
			<p>أضف كتلة <code>window</code>، فيفتح التطبيق نافذة أصلية. لا يحتاج المستخدم إلى متصفح ولا إلى طرفية. ويحفظ التطبيق <code>APP_KEY</code> في سلسلة المفاتيح.</p>
		</div>
	</div>
</section>

<section class="wrap band" id="targets">
	<div class="band-head">
		<h2>ما الذي يصنعه</h2>
		<p class="intro">ملف إعداد واحد، وأمر واحد.</p>
	</div>
	<figure class="artifact" dir="ltr" aria-label="ملف الإعداد، وأمر البناء، والملفات التي يصنعها">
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
		<h2>كيف يعمل</h2>
		<div class="tabs" role="tablist" aria-label="الرسم">
			<button type="button" role="tab" data-tab="build" aria-controls="diagram-build" aria-selected="true">البناء</button>
			<button type="button" role="tab" data-tab="run" aria-controls="diagram-run" aria-selected="false">التشغيل</button>
		</div>
	</div>
	<p class="intro">تبني الأداة الواجهة أولًا، ثم تبني التطبيق، وتضع مجلد الأصول بجانبه أو بداخله. وعند التشغيل، يقدّم التطبيق الواجهة، ويعرضها في نافذة في تطبيق سطح المكتب.</p>
	<figure class="diagram" id="diagram-build" role="tabpanel">
		<a href="../diagrams/how-it-builds.svg">
			<img src="../diagrams/how-it-builds.svg#gh-light-mode-only" alt="كيف يبني laravel pack التطبيق" width="1300" height="700">
			<img src="../diagrams/how-it-builds-dark.svg#gh-dark-mode-only" alt="كيف يبني laravel pack التطبيق" width="1300" height="700">
		</a>
		<figcaption>كيف تبني الأداة التطبيق. نصوص الرسم بالإنجليزية. انقر على الرسم لفتحه بالحجم الكامل.</figcaption>
	</figure>
	<figure class="diagram" id="diagram-run" role="tabpanel" hidden>
		<a href="../diagrams/how-it-runs.svg">
			<img src="../diagrams/how-it-runs.svg#gh-light-mode-only" alt="كيف يعمل التطبيق المبني" width="1150" height="680" loading="lazy">
			<img src="../diagrams/how-it-runs-dark.svg#gh-dark-mode-only" alt="كيف يعمل التطبيق المبني" width="1150" height="680" loading="lazy">
		</a>
		<figcaption>ما يحدث عندما يفتح المستخدم التطبيق. نصوص الرسم بالإنجليزية. انقر على الرسم لفتحه بالحجم الكامل.</figcaption>
	</figure>
</section>

<section class="wrap band" id="start">
	<h2>البداية</h2>
	<ol class="steps">
		<li>
			<h3>ثبّت الأداة</h3>
			<div class="tabs" role="tablist" aria-label="نظام جهازك" data-install-tabs>
				<button type="button" role="tab" data-tab="unix" aria-controls="install-unix" aria-selected="true">Linux وmacOS</button>
				<button type="button" role="tab" data-tab="windows" aria-controls="install-windows" aria-selected="false">Windows</button>
			</div>
			<div class="command" id="install-unix" role="tabpanel" dir="ltr">
				<code id="cmd-unix">curl -fsSL https://mohamed-rekiba.github.io/laravel-pack/install.sh | sh</code>
				<button class="copy" type="button" data-copy="cmd-unix" data-copied="تم النسخ" data-failed="حدّد النص وانسخه">نسخ</button>
			</div>
			<div class="command" id="install-windows" role="tabpanel" dir="ltr" hidden>
				<code id="cmd-windows">powershell -ExecutionPolicy Bypass -c "irm https://mohamed-rekiba.github.io/laravel-pack/install.ps1 | iex"</code>
				<button class="copy" type="button" data-copy="cmd-windows" data-copied="تم النسخ" data-failed="حدّد النص وانسخه">نسخ</button>
			</div>
			<p>يطابق السكربت الملف الذي نزّله مع ملف <code>SHA256SUMS</code> للإصدار، ولا يثبّت شيئًا إذا اختلفا. اقرأه أولًا: <a href="../install.sh">install.sh</a>، <a href="../install.ps1">install.ps1</a>.</p>
		</li>
		<li>
			<h3>جهّز التطبيق</h3>
			<div class="command" dir="ltr">
				<code id="cmd-init">laravel-pack init --desktop</code>
				<button class="copy" type="button" data-copy="cmd-init" data-copied="تم النسخ" data-failed="حدّد النص وانسخه">نسخ</button>
			</div>
			<p>في تطبيق Go، يضيف <code>init</code> مكتبة التشغيل إلى <code>go.mod</code>، ويغيّر <code>laravel.Run</code> في <code>main.go</code> إلى <code>pack.Run</code>. وفي تطبيق Rust، يضيف الحزمة <code>laravel-pack</code> اعتماديةً اختيارية، ويضع <code>laravel_pack::run</code> في <code>src/main.rs</code> خلف ميزتها. ويطبع <code>init</code> كل تغيير.</p>
		</li>
		<li>
			<h3>سمِّ التطبيق</h3>
			<p>اضبط الاسم والمعرّف والأيقونة في <code>laravel-pack.json</code>.</p>
		</li>
		<li>
			<h3>افحص وابنِ</h3>
			<div class="command" dir="ltr">
				<code id="cmd-build">laravel-pack doctor &amp;&amp; laravel-pack build</code>
				<button class="copy" type="button" data-copy="cmd-build" data-copied="تم النسخ" data-failed="حدّد النص وانسخه">نسخ</button>
			</div>
			<p>الملفات في <code>dist/</code>. <a href="guide/">الدليل</a> يشرح كل إعداد وكل هدف.</p>
		</li>
	</ol>
</section>

</div>
