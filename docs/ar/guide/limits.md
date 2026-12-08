# القيود والمساعدة

## ما لا يبنيه laravel-pack {#what-laravel-pack-does-not-build}

- تطبيق جوال. يبني laravel-pack لأنظمة Linux وWindows وmacOS.
- مثبّت Windows (`.msi`، أو مثبّت مبني بـ NSIS)، أو صورة قرص macOS (`.dmg`)، أو AppImage، أو Flatpak، أو Snap. راجع [الأهداف](targets.md) لمعرفة ما يبنيه.
- صورة حاوية. ملف `Dockerfile` في تطبيق Laravel for Go يفعل ذلك أصلًا، بلا laravel-pack.

تطبيق سطح المكتب لنظام Linux يُبنى على Linux فقط، لأنه يحتاج CGO وترويسات WebKitGTK. حجم كل ملف تنفيذي لسطح المكتب نحو 40 MB.

## الأخطاء الشائعة {#common-errors}

**`the assets folder <folder> has no build/manifest.json`**
لم يجد التطبيق مجلد الأصول. شغّل الملف التنفيذي من مجلد الهدف، أو أبقِ مجلد الأصول بجانب الملف التنفيذي، أو اضبط `LARAVEL_PACK_ASSETS` على المجلد. راجع [مجلد الأصول](assets.md).

**`warning: go.mod requires github.com/mohamed-rekiba/laravel-pack <version>, but this CLI is <version>`**
الأداة ومكتبة التشغيل مختلفتان، وقد لا يعمل التطبيق المبني. شغّل أمر `go get -tool` الذي يطبعه التحذير، أو شغّل الأداة بـ `go tool laravel-pack`، فهو يطابق دائمًا.

**`the binary holds the path <path>, which shows the home folder of this computer`**
اعتمادية في مجلدك الرئيسي كتبت مجلدها في الملف التنفيذي، مثل وحدة في سطر `replace` في `go.mod`. استخدم إصدارًا منشورًا من الوحدة، أو انقلها خارج المجلد الرئيسي.

**`public/hot is there, so the Vite dev server runs`**
أوقف `npm run dev`، أو احذف `public/hot`، ثم ابنِ من جديد.

**خادم يرد بـ `400 Bad Request`**
في الإنتاج، لا يرد الإطار إلا على مضيف `APP_URL`. اضبط `APP_URL` على العنوان الذي يستخدمه العملاء. راجع [الخوادم](servers.md#the-host-of-the-app).

**مشكلة ليست في هذه القائمة**
شغّل `laravel-pack doctor`. يفحص التطبيق والحاسوب، ويطبع حل كل مشكلة يجدها.

## وضع بلا منفذ {#the-no-port-mode}

يعرض وضع بلا منفذ التطبيق في النافذة بلا منفذ TCP. راجع [تطبيقات سطح المكتب: وضعا النافذة](desktop-apps.md#the-two-modes-of-the-window). يسرد هذا القسم ما لا يستطيعه الوضع، وما تفعله بدلًا منه. اضبط `port: true` للتطبيق الذي يحتاج إلى واحد من هذه الأمور.

مكتبتا التشغيل كلتاهما فيهما وضع بلا منفذ. في مكتبة التشغيل لـ Rust بضعة قيود أخرى، في [مكتبة التشغيل لـ Rust](#the-rust-runtime-library).

### لا شيء خارج الحاسوب يصل إلى التطبيق {#nothing-outside-the-computer-reaches-the-app}

ليس للتطبيق منفذ، فلا يستطيع حاسوب آخر ولا متصفح أن يستدعيه.

- **Webhooks** من خدمة دفع، أو مضيف Git، أو أي خدمة أخرى لا تصل إلى التطبيق. استعلم عن الخدمة دوريًا، أو استقبل الـ webhook على خادم ودع التطبيق يجلبه.
- **رابط في بريد إلكتروني** يفتح متصفح المستخدم، لا التطبيق. استخدم رابطًا عميقًا: راجع [تسجيل الدخول عبر OAuth](oauth.md).
- **برنامج على الحاسوب نفسه** يصل إلى التطبيق عبر المقبس المحلي فقط، الذي يشغّله `localSocket`.

### Reverb يحتاج إلى منفذ {#reverb-needs-a-port}

Reverb، خادم WebSocket في Laravel for Go، يستمع على TCP فقط. التطبيق الذي يبثّ عبر Reverb يُبقي منفذًا لـ Reverb. مسار WebSocket خاص بالتطبيق، يخدمه معالجه، يعمل بلا منفذ.

### Service workers {#service-workers}

لا يستطيع service worker أن يعمل على مخطط مخصص في WebKit، ويرفض الجسر طلباته على كل نظام. الدالة `navigator.serviceWorker.register` تفشل بـ `NotSupportedError`. يحفظ التطبيق بياناته في مجلد البيانات، ويعرض الإشعارات عبر شيفرته الخاصة.

### مزوّدو OAuth الذين يحتاجون إلى عنوان loopback {#oauth-providers-that-need-a-loopback-address}

تقبل Google وMicrosoft Entra، لتطبيق سطح المكتب، إعادة توجيه إلى `http://127.0.0.1:<port>` لا إلى مخطط URL مخصص. من أجلهما، تفتح `pack.Loopback` عنوان loopback لتسجيل دخول واحد، وتغلقه بعد الطلب الواحد. راجع [تسجيل الدخول عبر OAuth](oauth.md).

### مدى وصول الـ shim {#the-shims-reach}

يضع الجسر الـ shim في كل صفحة HTML من التطبيق. هذه الصفحات لا تأخذ shim، فليس لها كوكيز الوعاء، ولا سرّ الصفحة، ولا WebSocket:

- إطار فيه `srcdoc`، أو إطار أو worker من عنوان `blob:`؛
- نافذة منبثقة بعنوان `about:blank` يكتب فيها سكربت.

سكربت يضبط `location` على عنوان مطلق من `http://localhost` يخرج من التطبيق. استخدم مسارًا، مثل `location.assign("/notes")`. مضيف Rust يفحص كل تنقّل، فهناك يعمل.

### الـ shared worker مشترك داخل صفحة واحدة {#a-shared-worker-is-shared-within-one-page}

كل worker يُحمَّل برمز يعمل مرة واحدة، لذلك يختلف عنوان `SharedWorker` لكل صفحة. صفحتان، أو نافذتان، تأخذان نسختين من الـ worker. استخدم `BroadcastChannel` لمشاركة الحالة بين الصفحات.

### ضبط `document.cookie` ينتظر {#setting-documentcookie-waits}

ضبط `document.cookie` يرسل طلبًا متزامنًا إلى الجسر، فيحمل الطلب التالي الكوكي. تنتظر الصفحة ذلك الطلب، وهو يأخذ أقل من مللي ثانية. أما `cookieStore.set` فلا ينتظر.

### أخطاء من الجسر {#errors-from-the-bridge}

خطأ الجسر نفسه نص عادي، لا صفحة خطأ التطبيق. مثال: في Go، جسم أكبر من 1 MiB يجب أن يعيد `307` أو `308` إرساله يأخذ `502` مع النص "the request body is too large to send again after a redirect".

### التدفقات على Linux وعلى Windows وفي Rust {#streams-on-linux-on-windows-and-in-rust}

يعطي WebView2 وwry الصفحةَ استجابةً من مخطط مخصص فقط عندما تكتمل. WebKitGTK يبثّها تدفقًا، لكن التدفق المفتوح قد يتوقف بعد كتابة كبيرة، حتى تنتهي الاستجابة. لذلك تستخدم هذه الأنظمة ربط الرسائل.

- يعمل WebSocket وEventSource عبر ربط الرسائل.
- استجابة مبثوثة لـ `fetch` في الصفحة تصل إلى الصفحة على أجزاء، في أسطر: راجع [جسم في أسطر](../../window-protocol/#a-body-in-lines). كل جزء يمر عبر استدعاء إلى الصفحة، بترميز base64، لذلك تنزيل مبثوث كبير أبطأ من تنزيل كامل.
- صفحة HTML، وXHR، و`fetch` من worker لا تأخذ أسطرًا: عارض الويب يحمّل الصفحة بنفسه، ولا يستطيع الـ shim أن يبني جسم XHR أو جسم `fetch` من worker من الأسطر. على Windows وفي Rust تصل كاملة، عندما ينهيها التطبيق. على Linux في Go، يبثّها WebKitGTK، لكن جزءًا كبيرًا قد ينتظر حتى تنتهي الاستجابة.

### مكتبة التشغيل لـ Rust {#the-rust-runtime-library}

- **نبضات للخادم فقط.** تشغّل النافذة نبضات التطبيق مع المضيف `Host::Command("serve")`، لا `Host::Server`. النبضة ذات `.when(|host| host.is_server())` لا تعمل في النافذة. استخدم `.when(|host| !host.is_worker())` لنبضة تعمل في النافذة وعلى الخادم.
- **لا مقبس محلي.** الإعداد `window.localSocket` يوقف بناء تطبيق Rust بلا منفذ.
- **لا تسجيل دخول عبر loopback.** الدالة `pack.Loopback` موجودة في مكتبة التشغيل لـ Go فقط. استخدم رابطًا عميقًا أو تدفق الجهاز. راجع [تسجيل الدخول عبر OAuth](oauth.md).
- **لا فحص لصفحات المصادقة.** أمر `serve` في Laravel يتوقف عندما يكون في معالج `#[laravel::auth::page(..)]` مشكلة. أمر `serve` الخاص بالنافذة لا يفحصها، فاختبر صفحات المصادقة بـ `serve` في متصفح.
- **مجلد بيانات طويل على Linux وmacOS.** نسخة لاحقة تصل إلى الأولى عبر مقبس Unix `storage/window.sock` في مجلد البيانات. لمسار المقبس حد: 108 بايت على Linux، و104 على macOS. مع مسار أطول، تسجّل النسخة الأولى أن نسخة لاحقة لا تستطيع الوصول إليها، وتنتهي النسخة اللاحقة بخطأ، فيضيع الرابط العميق إلى التطبيق المفتوح.
- **كل جسم في الذاكرة.** يقرأ الجسر كل استجابة كاملة قبل أن تصل إلى الصفحة، وكذلك التنزيل قبل أن يُحفظ. الجسم في أسطر هو الحالة الوحيدة التي لا يحدث فيها ذلك: راجع [التدفقات](#streams-on-linux-on-windows-and-in-rust).

### تقدّم الرفع {#upload-progress}

يعطي عارض الويب المخطط المخصص جسم الطلب كاملًا دفعة واحدة، فقد ينتقل `xhr.upload.onprogress` من 0 إلى 100 في حدث واحد.

### خادم Vite للتطوير {#the-vite-dev-server}

الأمر `npm run dev` يخدم الواجهة من منفذ Vite الخاص، مع إعادة تحميل فورية. وضع بلا منفذ لا يشغّله. طوّر بـ `go run .` ومتصفح، وابنِ النافذة بـ `laravel-pack build`.
