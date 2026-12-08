# الإعداد

ملف الإعداد هو `laravel-pack.json`، في جذر التطبيق. تقرأه الأداة عند كل بناء. وتقرأ مكتبة التشغيل النسخة التي يضمّنها الملف المولَّد.

اضبط `$schema` على مخطط laravel-pack، فيكمل محرّرك كل حقل ويفحصه. يحمل كل إصدار المخطط في الملف `laravel-pack.schema.json`:

- آخر إصدار: `https://github.com/mohamed-rekiba/laravel-pack/releases/latest/download/laravel-pack.schema.json`
- إصدار محدد: `https://github.com/mohamed-rekiba/laravel-pack/releases/download/v0.5.1/laravel-pack.schema.json` <!-- x-release-please-version -->

استخدم عنوان الإصدار الذي يطلبه `go.mod` في تطبيقك. عندها يفحص محرّرك الحقول التي يعرفها هذا الإصدار، ولا يفحص حقلًا يضيفه إصدار أحدث.

يكتب `go tool laravel-pack init` عنوان إصدار الأداة نفسها. ويحذّر `check` و`build` حين لا يكون `$schema` مضبوطًا، أو حين يثبّت إصدارًا آخر. الأداة المبنية من المصدر تستخدم عنوان آخر إصدار.

## مثال صغير {#a-small-example}

أصغر ملف إعداد لخادم فيه خمسة حقول للتطبيق:

```json
{
  "$schema": "https://github.com/mohamed-rekiba/laravel-pack/releases/latest/download/laravel-pack.schema.json",
  "name": "Notes",
  "slug": "notes",
  "version": "1.2.0",
  "identifier": "com.example.notes"
}
```

تحوّله كتلة `window` إلى تطبيق سطح مكتب، وهو يحتاج أيضًا إلى أيقونة التطبيق:

```json
{
  "$schema": "https://github.com/mohamed-rekiba/laravel-pack/releases/latest/download/laravel-pack.schema.json",
  "name": "Notes",
  "slug": "notes",
  "version": "1.2.0",
  "identifier": "com.example.notes",
  "icon": "resources/images/app-icon.png",
  "window": {}
}
```

## مثال كامل {#a-full-example}

```json
{
  "$schema": "https://github.com/mohamed-rekiba/laravel-pack/releases/latest/download/laravel-pack.schema.json",
  "name": "Notes",
  "slug": "notes",
  "version": "1.2.0",
  "identifier": "com.example.notes",
  "description": "Notes for your team",
  "publisher": "Example Ltd <dev@example.com>",
  "homepage": "https://example.com/notes",
  "license": "MIT",
  "icon": "resources/images/app-icon.png",
  "assets": {
    "command": ["npm", "run", "build"],
    "dir": "public",
    "embed": false
  },
  "output": "dist",
  "env": {
    "APP_ENV": "production",
    "LOG_LEVEL": "info"
  },
  "window": {
    "title": "Notes",
    "width": 1280,
    "height": 800,
    "minWidth": 800,
    "minHeight": 600,
    "resizable": true,
    "port": false,
    "localSocket": true,
    "externalLinks": "browser"
  },
  "deepLink": {
    "scheme": "notes"
  },
  "linux": {
    "targets": ["binary", "tar.gz", "deb", "rpm"],
    "arch": ["amd64", "arm64"],
    "categories": ["Office"]
  },
  "windows": {
    "port": true,
    "targets": ["exe", "zip"],
    "arch": ["amd64"],
    "sign": ["scripts/sign-windows.sh", "{file}"]
  },
  "macos": {
    "targets": ["app", "zip"],
    "arch": ["arm64", "amd64"],
    "minimumSystemVersion": "11.0",
    "sign": ["scripts/sign-macos.sh", "{file}"]
  }
}
```

## التطبيق {#the-app}

| الحقل | مطلوب | الافتراضي | المعنى |
|---|---|---|---|
| `name` | نعم | | الاسم الذي يراه المستخدم: في عنوان النافذة، وقائمة التطبيق، وحزمة نظام التشغيل. |
| `slug` | نعم | | أحرف صغيرة وأرقام و`-`، ويبدأ بحرف. يسمّي الملف التنفيذي، ومجلد البيانات، وملفات مجلد المخرجات. |
| `version` | نعم | | الإصدار، على الشكل `1.2.0`. تعرضه حزم نظام التشغيل وحزمة التطبيق. |
| `identifier` | نعم | | اسم النطاق المعكوس، مثل `com.example.notes`. هو `CFBundleIdentifier` على macOS، ومعرّف التطبيق على Linux، واسم مدخل سطح المكتب. |
| `description` | لا | `""` | سطر واحد عن التطبيق، لحزم نظام التشغيل ومدخل سطح المكتب. |
| `publisher` | لـ `deb` و`rpm` | | من يوزّع التطبيق، على الشكل `Name <email>`. |
| `homepage` | لا | `""` | عنوان URL، لحزم نظام التشغيل. |
| `license` | لا | `""` | اسم الرخصة، لحزم نظام التشغيل. |
| `icon` | لتطبيق سطح مكتب | | أيقونة التطبيق: صورة PNG مربعة، لا يقل حجمها عن 512 في 512 بكسل. استخدم 1024 في 1024 لأيقونة حادة على macOS. |

## البناء {#the-build}

| الحقل | الافتراضي | المعنى |
|---|---|---|
| `assets.command` | `["npm", "run", "build"]` | الأمر الذي يبني الواجهة، قبل `go build`. اضبط `[]` لتخطيه. |
| `assets.dir` | `"public"` | مجلد الأصول: في التطبيق وقت البناء، وبجانب الملف التنفيذي وقت التشغيل. يجب أن يحوي `build/manifest.json`. |
| `assets.embed` | `false` | `true` يضع مجلد الأصول داخل الملف التنفيذي. `false` يوزّعه بجانب الملف التنفيذي. راجع [مجلد الأصول](#the-assets-folder). |
| `output` | `"dist"` | مجلد المخرجات. |
| `env` | `{}` | قيم البيئة الافتراضية: إعدادات ليست سرية، ككائن أو كمسار ملف. راجع [قيم البيئة الافتراضية](#env-defaults). |

التطبيق تطبيق سطح مكتب حين يحوي ملف الإعداد كتلة `window`، وخادم حين لا يحويها.

### مجلد الأصول {#the-assets-folder}

يحوي مجلد الأصول الواجهة المبنية وباقي ملفات `public/`. يوزّعه البناء افتراضيًا بجانب الملف التنفيذي، فيكون كل هدف من نوع الملف التنفيذي مجلدًا:

```text
dist/notes-1.2.0-linux-amd64/
  notes
  public/
```

وقت التشغيل يقرأ التطبيق المجلد الذي يسمّيه `LARAVEL_PACK_ASSETS`، وهو مسار نسبي إلى المجلد الذي يبدأ فيه التطبيق. وبدونه يقرأ التطبيق `assets.dir` بجانب الملف التنفيذي، بعد أن يتتبّع الروابط الرمزية إلى الملف التنفيذي. وفي حزمة تطبيق macOS يكون هذا المكان `Contents/Resources/<assets.dir>`.

ينسخ التطبيق المجلد إلى `public/` في مجلد بياناته، ويكتب الملفات التي تغيّرت فقط. وحين يكون المجلد هو `public/` هذا، يستخدمه التطبيق كما هو. ويتوقف التطبيق بخطأ إذا لم يجد في المجلد `build/manifest.json`. اضبط `assets.embed` على `true` لتحصل على ملف واحد يحوي المجلد. راجع [مجلد الأصول](assets.md) و[الأهداف](targets.md).

## النافذة {#the-window}

تحوّل كتلة `window` التطبيق إلى تطبيق سطح مكتب. `{}` تأخذ كل القيم الافتراضية.

| الحقل | الافتراضي | المعنى |
|---|---|---|
| `window.title` | `name` | عنوان النافذة. |
| `window.width`، `window.height` | `1280`، `800` | حجم النافذة حين تُفتح، بالبكسل. |
| `window.minWidth`، `window.minHeight` | `0`، `0` | أصغر حجم يستطيع المستخدم سحب النافذة إليه. `0` يعني لا قيد. |
| `window.resizable` | `true` | هل يستطيع المستخدم تغيير حجم النافذة. |
| `window.port` | `true` | `true` هو وضع المنفذ: تحمّل النافذة التطبيق من خادم محلي على منفذ في `127.0.0.1`. `false` هو وضع بلا منفذ: تسلّم النافذة كل طلب إلى التطبيق في العملية نفسها. قيمة `port` في كتلة النظام تسبق هذه القيمة. راجع [المنفذ](#the-port). |
| `window.localSocket` | `false` | يخدم التطبيق أيضًا على مقبس محلي، للبرامج على الجهاز نفسه: `run/app.sock` في مجلد البيانات، أو الأنبوب المسمّى `\\.\pipe\<identifier>-<SID>` على Windows، مع SID للمستخدم. المستخدم وحده يستطيع الاتصال. |
| `window.externalLinks` | `"browser"` | وجهة الرابط أو إعادة التوجيه أو `window.open` إلى موقع آخر في وضع بلا منفذ: `"browser"` يفتح متصفح المستخدم، و`"window"` يذهب إليه داخل النافذة. |
| `deepLink.scheme` | لا شيء | مخطط URL للتطبيق، مثل `notes`. يفتح نظام التشغيل التطبيق لعنوان مثل `notes://auth/callback?code=1`، وتحمّل النافذة `/auth/callback?code=1`. راجع [تسجيل الدخول عبر OAuth](oauth.md). |

### المنفذ {#the-port}

يختار `port` وضع النافذة في كل نظام: `true` هو وضع المنفذ، و`false` هو وضع بلا منفذ. تسبق كتلة النظام قيمة `window.port`. راجع [تطبيقات سطح المكتب: وضعا النافذة](desktop-apps.md#the-two-modes-of-the-window). يحذّر `check` و`build` حين يكون `port` هو `false` في نظام لم يُتحقَّق فيه من وضع بلا منفذ.

## الأنظمة {#the-platforms}

تبني الأداة كل نظام يسمّيه ملف الإعداد. اترك نظامًا خارج الملف لتتخطاه. وحين لا يسمّي الملف أي نظام، تبني الأداة الملف التنفيذي للجهاز الذي تعمل عليه، مثل `binary` لـ Linux على `amd64`.

| الحقل | الافتراضي | المعنى |
|---|---|---|
| `linux.port`، `windows.port`، `macos.port` | `window.port` | وضع النافذة في ذلك النظام. راجع [المنفذ](#the-port). |
| `linux.targets` | `["binary"]` | أي من `binary`، `tar.gz`، `deb`، `rpm`. |
| `linux.arch` | `["amd64"]` | أي من `amd64`، `arm64`. |
| `linux.categories` | `["Utility"]` | فئات القائمة لمدخل سطح المكتب، من قائمة freedesktop.org. |
| `linux.depends` | انظر أدناه | حزم إضافية تعتمد عليها حزم نظام التشغيل، على الشكل `{"deb": [...], "rpm": [...]}`. |
| `windows.targets` | `["exe"]` | أي من `exe`، `zip`. |
| `windows.arch` | `["amd64"]` | أي من `amd64`، `arm64`. |
| `windows.sign` | لا شيء | أمر التوقيع لكل `.exe`. راجع [أوامر التوقيع](#sign-commands). |
| `macos.targets` | `["app"]` لتطبيق سطح مكتب، `["binary"]` لخادم | أي من `binary`، `app`، `zip`. `app` يحتاج إلى كتلة `window`. |
| `macos.arch` | `["arm64"]` | أي من `arm64`، `amd64`. |
| `macos.minimumSystemVersion` | `"11.0"` | أقدم macOS يشغّل التطبيق. |
| `macos.sign` | لا شيء | أمر التوقيع لكل حزمة تطبيق. راجع [أوامر التوقيع](#sign-commands). |

في تطبيق سطح مكتب، تعتمد `.deb` على `libwebkitgtk-6.0-4`، وتعتمد `.rpm` على `webkitgtk6.0`. يضيف `linux.depends` حزمًا إلى هذه.

## قيم البيئة الافتراضية {#env-defaults}

يضبط `env` إعدادات ليست سرية، مثل `APP_ENV` أو `LOG_LEVEL`. وهو كائن، أو مسار ملف بصيغة `.env`، يُحسب من جذر التطبيق:

```json
{ "env": "env/desktop.env" }
```

```sh
# env/desktop.env
APP_ENV=production
LOG_LEVEL="info"
```

في الملف، السطر الذي يبدأ بـ `#` تعليق. يحمل الملف التنفيذي التعليقات أيضًا، لذلك تفحص الأداة كذلك التعليق الذي له الشكل `NAME=value`. القيمة بين علامتي اقتباس تؤخذ كما هي، والقيمة بلا علامتي اقتباس تنتهي عند ` #`. ترفض الأداة `.env` نفسه، لأنه يحوي مفتاح التطبيق والأسرار.

يضمّن الملف المولَّد قيم البيئة الافتراضية، فيستطيع كل من يملك الملف التنفيذي أن يقرأها. وبيئة العملية و`.env` في مجلد البيانات تسبقانها.

الاسم أحرف كبيرة وأرقام و`_`، ويبدأ بحرف أو `_`. ترفض الأداة ومكتبة التشغيل ما يلي، وتسمّي في الملف السطر:

- `APP_KEY`؛
- اسمًا ينتهي بـ `_KEY` أو `_SECRET` أو `_PASSWORD` أو `_PASS` أو `_TOKEN`؛
- قيمة هي عنوان URL فيه كلمة مرور، مثل `postgres://app:secret@db/app`.

أعطِ الأسرار للتطبيق في المكان الذي يعمل فيه. راجع [الأمان](security.md#settings-and-secrets).

## أوامر التوقيع {#sign-commands}

`windows.sign` و`macos.sign` أمران تشغّلهما الأداة على كل ملف توقّعه: كل `.exe` على Windows، وكل حزمة تطبيق على macOS. العنصر الأول هو البرنامج، والبقية وسائطه. تضع الأداة مسار الملف مكان `{file}`، وتشغّل الأمر بلا صدفة، من جذر التطبيق، وتوقف البناء إذا فشل الأمر. يوقّع الأمر الملف في مكانه.

لا تضع مفتاحًا ولا كلمة مرور في ملف الإعداد. يقرؤهما الأمر من البيئة، كما في هذا السكربت لـ `signtool`:

```sh
#!/bin/sh
signtool sign /fd sha256 /tr http://timestamp.digicert.com /td sha256 \
  /f "$WINDOWS_CERT_FILE" /p "$WINDOWS_CERT_PASSWORD" "$1"
```

توقّع الأداة `.deb` و`.rpm` بـ GPG حين يكون `LARAVEL_PACK_GPG_KEY` مضبوطًا. راجع [الأمان: التوقيع](security.md#signing).

## القواعد التي تفحصها الأداة {#rules-the-cli-checks}

تتوقف الأداة بخطأ وتسمّي الحقل، حين:

- ينقص حقل مطلوب، مثل `icon` في تطبيق سطح مكتب؛
- يحوي ملف الإعداد حقلًا لا يعرفه laravel-pack؛
- يسمّي `env` الملف `.env`، أو لا يكون سطر في ملف البيئة على الشكل `NAME=value`؛
- يحوي `slug` أو `identifier` حرفًا غير مسموح؛
- تخالف قيمة بيئة افتراضية قاعدة من [قيم البيئة الافتراضية](#env-defaults)؛
- يكون أمر التوقيع فارغًا، أو لا يحوي `{file}`؛
- لا تكون أيقونة التطبيق صورة PNG مربعة لا يقل حجمها عن 512 في 512 بكسل؛
- يكون `deb` أو `rpm` هدفًا وينقص `publisher`؛
- يسمّي `macos.targets` القيمة `app` ولا توجد كتلة `window` في ملف الإعداد؛
- لا تكون قيمة `window.externalLinks` إما `"browser"` أو `"window"`؛
- لا يكون `deepLink.scheme` مخططًا صالحًا، أو يكون مخططًا يملكه متصفح أو نظام التشغيل، مثل `https`، أو يُضبط بلا كتلة `window`؛
- يكون هدف أو معمارية ليس من قائمة نظامه، أو يتكرر؛
- يُبنى تطبيق سطح مكتب لـ Linux على جهاز ليس Linux، لأن هذا البناء يحتاج إلى CGO وترويسات WebKitGTK؛
- يُبنى تطبيق سطح مكتب لـ Linux على معمارية أخرى ولا يسمّي `CC` مترجم C لها؛
- لا يستدعي `main.go` الدالة `pack.Run`؛
- يوجد `public/hot`، لأن خادم Vite للتطوير يعمل.

القواعد الأربع الأخيرة تخص الجهاز وملفات التطبيق، لا ملف الإعداد، لذلك يطبّقها `build` و`doctor` فقط. ويطبّق `check` الباقي.

تحذّر الأداة وتتابع، حين:

- لا يكون `$schema` مضبوطًا، أو يثبّت إصدارًا غير إصدار الأداة نفسها؛
- يطلب `go.mod` في التطبيق إصدارًا من مكتبة التشغيل غير إصدار الأداة نفسها. الأداة المثبّتة بـ `go tool` تطابق دائمًا. والأداة المثبّتة بسكربت التثبيت قد لا تطابق. و`replace` لمكتبة التشغيل، مثل نسخة محلية، لا يعطي تحذيرًا.
