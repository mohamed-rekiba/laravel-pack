# تطبيقات Rust

يبني laravel-pack تطبيق Laravel for Rust بالطريقة نفسها التي يبني بها تطبيق Laravel for Go: من `laravel-pack.json` نفسه، وبالأداة نفسها، إلى الأهداف نفسها. مكتبة التشغيل لـ Rust هي الحزمة (crate) `laravel-pack`، في `rust/`. راجع [القرار 0009](../../adr/0009-a-rust-runtime-library-behind-a-feature/).

## ما يضيفه تطبيق Rust {#what-a-rust-app-adds}

| الجزء | تطبيق Go | تطبيق Rust |
|---|---|---|
| مكتبة التشغيل | حزمة Go `github.com/mohamed-rekiba/laravel-pack` | الحزمة `laravel-pack`، اعتمادية اختيارية |
| الاستدعاء في `main` | `pack.Run(options)` في `main.go` | `laravel_pack::run(app::configure, laravelpack_gen::ASSETS)` في `src/main.rs` |
| الملف المولَّد | `laravelpack_gen.go`، يُرفع إلى git | `src/laravelpack_gen.rs`، في `.gitignore` |
| الأداة | `go tool laravel-pack`، مثبّتة في `go.mod` | `laravel-pack`، من [سكربت التثبيت](getting-started.md#1-add-the-cli-to-the-app) |
| تطبيق سطح مكتب | وسم البناء `production` | الميزة `desktop` في الحزمة |

تعرف الأداة اللغة من جذر التطبيق: `go.mod` لـ Go، وإلا `Cargo.toml` لـ Rust.

## البدء {#start}

1. ثبّت الأداة:

   ```sh
   curl -fsSL https://mohamed-rekiba.github.io/laravel-pack/install.sh | sh
   ```

2. أعدّ التطبيق:

   ```sh
   laravel-pack init --desktop
   ```

   يكتب `init` الملف `laravel-pack.json` وأيقونة التطبيق المؤقتة، كما في Go. ثم:

   - يشغّل `cargo add laravel-pack@<version of the CLI> --optional`. عندما لا يكون في crates.io إصدار كهذا، يضيف الحزمة من وسم الإصدار في هذا المستودع: `cargo add laravel-pack --git https://github.com/mohamed-rekiba/laravel-pack --tag v<version> --optional`؛
   - يغيّر `src/main.rs`، كما يبيّن القسم التالي؛
   - يضيف مجلد المخرجات و`src/laravelpack_gen.rs` إلى `.gitignore`.

   الأداة المبنية من المصدر ليس لها إصدار من الحزمة لتضيفه. عندها يسرد `init` الاعتمادية تحت "Left to do". أضف نسخة محلية بـ `cargo add --path <your copy>/rust --optional`. راجع [Try a change in an app](https://github.com/mohamed-rekiba/laravel-pack/blob/main/CONTRIBUTING.md#a-rust-app).

3. افحص وابنِ:

   ```sh
   laravel-pack doctor
   laravel-pack build
   ```

## التغيير في `main` {#the-change-to-main}

الحزمة اعتمادية اختيارية، فيصنع Cargo ميزة بالاسم نفسه: `laravel-pack`. يضع `init` مكتبة التشغيل خلف تلك الميزة. الأمر `cargo build` أو `cargo run` العادي يبني التطبيق كما كان، و`laravel-pack build` وحده يشغّل الميزة.

يغيّر `init` الدالة `main` فقط عندما تكون على شكل تطبيق جديد، `fn main() -> ExitCode { app::configure().run() }`. يغيّرها إلى:

```rust
#[cfg(feature = "laravel-pack")]
mod laravelpack_gen;

#[cfg(feature = "laravel-pack")]
fn main() -> ExitCode {
    laravel_pack::run(app::configure, laravelpack_gen::ASSETS)
}

#[cfg(not(feature = "laravel-pack"))]
fn main() -> ExitCode {
    app::configure().run()
}
```

عندما يكون لـ `main` شكل آخر، لا يغيّر `init` فيها شيئًا، ويسرد التغيير تحت "Left to do".

## الملف المولَّد {#the-generated-file}

يحتوي `src/laravelpack_gen.rs` على ملف الإعداد، وأيقونة التطبيق، وسطر `include_bytes!` واحد لكل ملف في `resources/views`، مع مساره. يقرأ laravel-rust القوالب وقت التشغيل، لذلك يجب أن يضمّنها الملف التنفيذي. عندما يكون `assets.embed` هو `true`، يحتوي الملف أيضًا على سطر لكل ملف في مجلد الأصول. وإلا يقرأ التطبيق مجلد الأصول بجانب الملف التنفيذي، كما يفعل تطبيق Go: راجع [مجلد الأصول](assets.md). يكتب `laravel-pack build` الملف من جديد قبل كل بناء، فيسرد الملفات التي صنعها بناء الواجهة. يتغيّر الملف مع كل بناء للواجهة، لذلك يبقى خارج git. على الثابت `#[rustfmt::skip]`، فينجح `cargo fmt --check` في التطبيق بعد البناء.

الماكرو `embed!` في laravel-rust لا يؤدي هذه المهمة: لا يعطي التطبيق طريقة لسرد ملفاته، ويجب أن تكتب مكتبة التشغيل كل ملف في مجلد البيانات.

## ما تفعله `laravel_pack::run` {#what-laravel_packrun-does}

تنفّذ خطوات [البنية: ما تفعله `pack.Run`](../../architecture/#what-packrun-does)، بالترتيب نفسه:

1. تجد مجلد البيانات: `APP_BASE_PATH` عندما يكون مضبوطًا. وإلا، في تطبيق سطح مكتب، مجلد الـ slug داخل مجلد إعداد المستخدم، وهو المجلد نفسه في تطبيق Go. في الخادم، هو مجلد العمل.
2. تكتب الملفات المضمَّنة، وملفات مجلد الأصول عندما لا يضمّنه الملف التنفيذي، في مجلد البيانات عندما تتغيّر، ويكون manifest الخاص بـ Vite آخرها. تنشئ `storage/app` و`storage/logs`، لأن مجلد البيانات الجديد ليس فيه أيٌّ منهما، ولا تنشئ SQLite مجلد ملف قاعدة بياناتها.
3. تطبّق قيم البيئة الافتراضية. في تطبيق سطح مكتب، تقرأ `APP_KEY` من سلسلة المفاتيح، أو تنشئ واحدًا للتشفير المحدد في `APP_CIPHER` وتخزّنه هناك.
4. في تطبيق سطح مكتب، تضبط `APP_BASE_PATH` على مجلد البيانات، فيقرأ laravel-rust المجلدات `public/` و`resources/` و`storage/` من هناك.
5. عندما تكون للعملية معاملات، مثل `migrate`، تشغّلها كأمر طرفية، كما تفعل `run()`.
6. في الخادم، تشغّل الخادم، كما كانت `main` تفعل من قبل.
7. في تطبيق سطح مكتب، تضيف سرّ التشغيل كأول وسيط عام، وتخدم التطبيق على منفذ حر من `127.0.0.1`. تفتح النافذة فورًا، بـ wry وtao، وتحمّل مسار الفتح الخاص بسرّ التشغيل عندما يرد الخادم على `/_laravel-pack/ready`. مسار الفتح يضبط كوكي السرّ ويعيد التوجيه إلى مسار البداية: `/`، أو مسار رابط عميق. عندما لا يرد الخادم خلال 60 ثانية، تنتهي العملية بخطأ. عندما يغلق المستخدم النافذة، تنتهي العملية.

مع `port: false`، لا منفذ للنافذة: يخدم wry مخططًا مخصصًا، ويسلّم الجسر في [بروتوكول النافذة](../../window-protocol/) كل طلب إلى موجّه التطبيق، داخل العملية. تضع المكتبة أمر `serve` الخاص بها، مع النبضات، مكان أمر Laravel، فتعمل نبضات التطبيق ما دامت النافذة مفتوحة. عندما تُغلق آخر نافذة، ينهي الجسر القنوات، ويعطي الطلبات الأخرى `SERVER_SHUTDOWN_TIMEOUT`، ويحفظ الكوكيز. الرابط العميق الذي يبدأ التطبيق يعيد تشغيله مرة واحدة بلا معامل، لأن Laravel كان سيقرأ الرابط على أنه اسم أمر. راجع [القيود](limits.md#the-rust-runtime-library).

تعمل نسخة واحدة من التطبيق في كل مرة، في كل وضع. تأخذ النسخة الأولى القفل `storage/window.lock` في مجلد البيانات، وتستمع للنسخ اللاحقة: على مقبس Unix `storage/window.sock` في Linux وmacOS، وفي Windows على أنبوب مسمّى باسم عشوائي، يحفظه `storage/window.pipe`. ترسل النسخة اللاحقة مسار بدايتها إلى النسخة الأولى وتنتهي. تُظهر النسخة الأولى نافذتها، وتحمّل فيها مسار الرابط العميق. لذلك يصل الرابط العميق إلى التطبيق المفتوح على كل نظام تشغيل. النسخة اللاحقة بلا رابط عميق تجلب النافذة المفتوحة إلى المقدمة فقط. قد يرفض compositor التركيز.

على Linux وmacOS، برامج المستخدم وحدها تصل إلى المقبس، لأن مجلد البيانات خاص بالمستخدم. على Windows، يستطيع أي مستخدم محلي سرد أسماء الأنابيب. قائمة الوصول الافتراضية للأنبوب تسمح بالكتابة فيه للمستخدم الذي أنشأه، والمسؤولين، والنظام فقط، وتنشئه النسخة الأولى باسم عشوائي، فلا يستطيع برنامج آخر أخذ الاسم أولًا. تقبل النسخة الأولى رسالة فارغة فقط، أو مسارًا من التطبيق يبدأ بـ `/` واحدة، وبحد أقصى 8 KiB.

وسيط سرّ التشغيل يرد بنفسه على `/_laravel-pack/ready` بالرمز 204، عندما يحمل الطلب السرّ. لذلك لا يحتاج فحص الجاهزية إلى مسار في التطبيق، ولا يعرف إلا أن خادم هذا التشغيل يعمل.

## البناء {#building}

لكل نظام ومعمارية، يشغّل `laravel-pack build`:

```sh
cargo build --release --target <triple> --bin <bin> --features laravel-pack[,laravel-pack/desktop]
```

ينتج الأهداف نفسها من الملف التنفيذي كما في Go. راجع [الأهداف](targets.md).

| النظام | triple الهدف لـ amd64 | لـ arm64 |
|---|---|---|
| Linux | `x86_64-unknown-linux-gnu` | `aarch64-unknown-linux-gnu` |
| Windows | `x86_64-pc-windows-msvc` | `aarch64-pc-windows-msvc` |
| macOS | `x86_64-apple-darwin` | `aarch64-apple-darwin` |

قبل أن تبني، تفحص الأداة هذه البنود. يفحصها `laravel-pack doctor` أيضًا، ولا يبني شيئًا:

- `Cargo.toml` يعتمد على `laravel-pack`، كاعتمادية اختيارية، بهذا الاسم؛
- `src/main.rs` يستدعي `laravel_pack::run`؛
- ثبّت `rustup` هدف كل نظام ومعمارية؛
- كل نظام هو نظام تشغيل هذا الحاسوب. كل نظام تشغيل يحتاج رابطه (linker) وSDK الخاصين به، ولا تعدّ الأداة بناءً متقاطعًا؛
- لتطبيق سطح مكتب على Linux، كل معمارية هي معمارية هذا الحاسوب، لأن الملف التنفيذي يربط GTK وWebKitGTK.

لتطبيق سطح مكتب على Linux، يحتاج التطبيق إلى WebKitGTK 2.40 أو أحدث، في كل وضع: تشغّل مكتبة التشغيل `linux-body` في wry، فيأخذ الجسر جسم الطلب. يحتاج البناء إلى ترويسات GTK3 وWebKitGTK 4.1: `gtk3-devel` و`webkit2gtk4.1-devel` على Fedora، و`libgtk-3-dev` و`libwebkit2gtk-4.1-dev` على Debian وUbuntu. حزمتا `.deb` و`.rpm` لتطبيق سطح مكتب Rust تعتمدان على GTK3 وWebKitGTK 4.1 وlibdbus. راجع [الأهداف](targets.md#linux).

### مسارات محلية في الملف التنفيذي {#local-paths-in-the-binary}

لا يحتوي الملف التنفيذي على أي مسار من المجلد الرئيسي للحاسوب الذي بناه. تفعل الأداة ثلاثة أشياء لذلك:

- يكتب rustc مسار كل ملف مصدر في الملف التنفيذي، لرسائل panic. تحوّل الأداة تلك المسارات إلى أسماء ثابتة بـ `--remap-path-prefix`، وتنزع الرموز.
- يضبط Cargo قيمة `CARGO_MANIFEST_DIR` لكل حزمة على مجلدها داخل cargo home، ولا يستطيع flag تحويل تلك السلسلة. يكتبها laravel-rust 0.2 في الملف التنفيذي مرتين: بـ `env!("CARGO_MANIFEST_DIR")`، لصفحة الخطأ فيه، وبـ `embed!`، لقوالبه الخاصة. لذلك تشغّل الأداة cargo مع ضبط `CARGO_HOME` على رابط رمزي (symlink) إلى cargo home الخاص بك: `/tmp/laravel-pack-<user ID>/cargo` على Linux وmacOS، و`%SystemDrive%\laravel-pack\cargo` على Windows. عندها يحتوي الملف التنفيذي على ذلك المسار، بلا اسم مستخدم. يقرأ Cargo إعداده ومصدر كل حزمة عبر الرابط، لذلك تتوقف الأداة عندما لا يكون مجلد الرابط مجلدًا حقيقيًا تملكه أنت وحدك وتستطيع تغييره. على Windows، لا تفحص الأداة المالك.
- بعد البناء، تتوقف الأداة عندما يظل الملف التنفيذي يحتوي على مجلدك الرئيسي، وتذكر المسار. يسبب هذا حزمة في مجلدك الرئيسي تكتب مجلدها في الملف التنفيذي، مثل اعتمادية بمسار. انقل تلك الحزمة خارج المجلد الرئيسي.

تمرّر الأداة rustflags الخاصة بها في `target.<triple>.rustflags` ضمن `--config`، ويضمّها Cargo إلى rustflags الهدف التي يضبطها المطوّر. لدى Cargo قاعدتان أخريان هنا:

- عندما يكون `CARGO_ENCODED_RUSTFLAGS` أو `RUSTFLAGS` مضبوطًا، لا يقرأ Cargo أي rustflags من إعداده. عندها تضيف الأداة flags الخاصة بها إليها، وتمرّرها كلها في `CARGO_ENCODED_RUSTFLAGS`، الذي يُبقي المسار الذي فيه مسافة في flag واحد.
- عندما تكون rustflags الهدف مضبوطة، لا يقرأ Cargo `build.rustflags`. تحذّر الأداة عندما يضبط ملف إعداد cargo القيمة `build.rustflags`. انقل تلك الـ flags إلى `[target.<triple>]`.

بناءان للمصدر نفسه على الحاسوب نفسه يعطيان البايتات نفسها. حاسوبان يعطيان المسارات نفسها فقط عندما يكون معرّف المستخدم هو نفسه.

### Windows {#windows}

ملف `.exe` الخاص بـ Rust ليس له أيقونة ولا معلومات إصدار، لأن الأداة تربط موارد Windows بالملف التنفيذي لـ Go فقط. لتطبيق سطح مكتب، تربط الأداة الملف `.exe` كبرنامج GUI بـ `/SUBSYSTEM:WINDOWS`، فيبدأ بلا نافذة طرفية.

يسمح Windows للمستخدم بإنشاء symlink في وضع المطوّر أو كمسؤول فقط. بلا أحدهما، تتوقف الأداة قبل البناء، عندما تنشئ الرابط إلى cargo home.

بناءات الأداة لتطبيق Rust على Windows وmacOS غير مُتحقَّق منها.

### Linux على Wayland {#linux-on-wayland}

تعمل النافذة على Wayland الأصلي، بلا `DISPLAY` ولا `GDK_BACKEND`. هذا مُتحقَّق منه على KDE Plasma. أسطح مكتب Wayland الأخرى غير مُتحقَّق منها.

يأخذ compositor أيقونة النافذة من ملف سطح المكتب (desktop entry) الذي يطابق اسم ملفه معرّف تطبيق Wayland للنافذة. ترسل GTK3 اسم البرنامج كمعرّف للتطبيق، واسم البرنامج هو اسم ملف الملف التنفيذي افتراضيًا. لذلك، قبل أن تبدأ GTK، تضبط مكتبة التشغيل اسم البرنامج على المعرّف، فترسل النافذة `<identifier>` ليطابق `<identifier>.desktop`.

## الإصدارات {#versions}

للحزمة والأداة الإصدار نفسه: release-please يغيّرهما معًا. يحذّر `laravel-pack check` عندما يطلب `Cargo.toml` إصدارًا من الحزمة غير إصدار الأداة، كما يفعل مع مكتبة التشغيل لـ Go في `go.mod`. لاعتمادية git، يقارن الوسم بإصدار الأداة، ويحذّر عند فرع أو commit. اعتمادية بمسار، مثل نسخة محلية، لا تأخذ تحذيرًا.
