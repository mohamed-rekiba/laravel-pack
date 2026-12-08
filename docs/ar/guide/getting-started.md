# البدء

تعدّ هذه الصفحة تطبيق Laravel for Go وتبنيه. لتطبيق Laravel for Rust، راجع [تطبيقات Rust](rust.md).

## 1. أضف الأداة إلى التطبيق {#1-add-the-cli-to-the-app}

شغّل هذا الأمر في جذر التطبيق:

```sh
go get -tool github.com/mohamed-rekiba/laravel-pack/cmd/laravel-pack
```

يضيف الأمر الأداة كأداة من أدوات التطبيق، ويضيف مكتبة التشغيل كاعتمادية. يثبّت `go.mod` الاثنتين، فيشغّل كل مطوّر للتطبيق الإصدار نفسه. شغّل الأداة بالأمر `go tool laravel-pack`.

لتشغيل الأداة خارج التطبيق، ثبّت الملف التنفيذي الجاهز من الإصدار. على Linux وmacOS:

```sh
curl -fsSL https://mohamed-rekiba.github.io/laravel-pack/install.sh | sh
```

على Windows:

```powershell
powershell -ExecutionPolicy Bypass -c "irm https://mohamed-rekiba.github.io/laravel-pack/install.ps1 | iex"
```

يفحص السكربت الملف التنفيذي بالمجموع الاختباري `SHA256SUMS` الخاص بالإصدار، ولا يثبّت شيئًا إن لم يتطابقا. اضبط `LARAVEL_PACK_VERSION` لتثبيت إصدار واحد، مثل `v0.6.0`، واضبط `LARAVEL_PACK_INSTALL_DIR` لاختيار المجلد. بعدها شغّل `laravel-pack` بدل `go tool laravel-pack`.

## 2. أعدّ التطبيق {#2-set-up-the-app}

لتطبيق سطح مكتب:

```sh
go tool laravel-pack init --desktop
```

لخادم، احذف `--desktop`. ينفّذ `init` كل تغيير يحتاجه التطبيق، ويطبع كل تغيير:

- يكتب `laravel-pack.json`، مع تثبيت `$schema` على إصدار الأداة.
- في تطبيق سطح المكتب، يكتب أيقونة تطبيق مؤقتة إن لم توجد أيقونة.
- يغيّر `laravel.Run` في `main.go` إلى `pack.Run`.
- يكتب الملف المولَّد `laravelpack_gen.go`. أضفه إلى المستودع مع التطبيق.
- يضيف مجلد المخرجات إلى `.gitignore`، ويشغّل `go mod tidy`.

لا يستبدل `init` ملفًا موجودًا، فيمكنك تشغيله مرة أخرى. يطبع `--dry-run` التغييرات ولا ينفّذ أيًّا منها.

بعد `init`، يحتوي `main.go` على استدعاء واحد:

```go
func main() {
	pack.Run(bootstrap.Options())
}
```

يعمل `go run .` و`go test ./...` كما كانا. الأمر `laravel-pack build` وحده يشغّل laravel-pack.

## 3. املأ ملف الإعداد {#3-fill-in-the-config}

افتح `laravel-pack.json`. اضبط الاسم والمعرّف وأيقونة التطبيق، وأضف الأنظمة التي تنشر لها:

```json
{
  "$schema": "https://github.com/mohamed-rekiba/laravel-pack/releases/latest/download/laravel-pack.schema.json",
  "name": "Notes",
  "slug": "notes",
  "version": "1.0.0",
  "identifier": "com.example.notes",
  "icon": "resources/images/app-icon.png",
  "window": {},
  "linux": { "targets": ["binary", "deb"] },
  "windows": { "targets": ["exe"] },
  "macos": { "targets": ["app"] }
}
```

مع `$schema`، يكمل محررك كل حقل ويفحصه. يسرد [الإعداد](configuration.md) كل حقل.

## 4. افحص وابنِ {#4-check-and-build}

```sh
go tool laravel-pack doctor
go tool laravel-pack build
```

يفحص `doctor` التطبيق وهذا الجهاز، ويطبع حل كل مشكلة. يبني `build` الواجهة، ثم كل هدف لكل نظام، في `dist/`. لبناء نظام واحد، أضف `--platform linux` أو `--platform windows` أو `--platform macos`.

## 5. شغّله {#5-run-it}

كل هدف من نوع الملف التنفيذي هو مجلد يحتوي الملف التنفيذي ومجلد الأصول:

```text
dist/notes-1.0.0-linux-amd64/
  notes
  public/
```

شغّل الملف التنفيذي في ذلك المجلد:

```sh
./dist/notes-1.0.0-linux-amd64/notes
```

يفتح تطبيق سطح المكتب نافذته. ويستمع الخادم على `127.0.0.1:8000`. لنشر ملف واحد تكون الأصول داخله، راجع [مجلد الأصول](assets.md).

## التالي {#next}

- [الخوادم](servers.md) أو [تطبيقات سطح المكتب](desktop-apps.md)، بحسب نوع التطبيق الذي تنشره.
- [الأهداف](targets.md)، لمعرفة ما يثبّته المستخدم.
- [الأمان](security.md)، قبل أن تنشر إصدارًا.
