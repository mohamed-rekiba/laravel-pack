# Changelog

## [0.5.1](https://github.com/mohamed-rekiba/laravel-pack/compare/v0.5.0...v0.5.1) (2026-12-07)


### Bug Fixes

* **deps:** bump the go group with 2 updates ([259282e](https://github.com/mohamed-rekiba/laravel-pack/commit/259282ef5ffd68eb537e89aab384082d6f3729e5))
* make storage/app and storage/logs at start ([ae6a08f](https://github.com/mohamed-rekiba/laravel-pack/commit/ae6a08ffc4fa161ea86bae5b2679913eea5a6941))
* **rust:** keep the generated file out of cargo fmt ([9aa9b66](https://github.com/mohamed-rekiba/laravel-pack/commit/9aa9b66b1fae63d130f7345abf6f8ffcb55c0b0e))

## [0.5.0](https://github.com/mohamed-rekiba/laravel-pack/compare/v0.4.1...v0.5.0) (2026-12-06)


### Features

* **cli:** add doctor, to check the app and this computer before a build ([#28](https://github.com/mohamed-rekiba/laravel-pack/issues/28)) ([5f5f7a7](https://github.com/mohamed-rekiba/laravel-pack/commit/5f5f7a78c810750a83ed91be21aa974069615ff4))
* **site:** redesign the page around the config and the build, with a design system ([#25](https://github.com/mohamed-rekiba/laravel-pack/issues/25)) ([822c93d](https://github.com/mohamed-rekiba/laravel-pack/commit/822c93de77c87e669752f28e9b7740399942b2b6))


### Bug Fixes

* **ci:** publish the crate to crates.io on each release ([#24](https://github.com/mohamed-rekiba/laravel-pack/issues/24)) ([b3d6bcd](https://github.com/mohamed-rekiba/laravel-pack/commit/b3d6bcd736406744e8b9ce64847250a97b9d4c07))
* **init:** add the Rust crate from its git tag when crates.io has no release ([#26](https://github.com/mohamed-rekiba/laravel-pack/issues/26)) ([0b84fec](https://github.com/mohamed-rekiba/laravel-pack/commit/0b84fec55e65aaa9a47c08fcb2703c3c7750bf58))
* **rust:** end a second start cleanly, and show the app icon on Wayland ([#27](https://github.com/mohamed-rekiba/laravel-pack/issues/27)) ([7fdb79d](https://github.com/mohamed-rekiba/laravel-pack/commit/7fdb79da6195c97ba640af604616928d7a6bad33))

## [0.4.1](https://github.com/mohamed-rekiba/laravel-pack/compare/v0.4.0...v0.4.1) (2026-12-06)


### Bug Fixes

* **ci:** keep Cargo.lock on the crate version, and fetch each release into the Go proxy ([faf6494](https://github.com/mohamed-rekiba/laravel-pack/commit/faf64949792f67220a0c935729c9584a482376d2))

## [0.4.0](https://github.com/mohamed-rekiba/laravel-pack/compare/v0.3.0...v0.4.0) (2026-12-06)


### Features

* add env defaults, APP_KEY in the keychain, and the launch secret ([14021e0](https://github.com/mohamed-rekiba/laravel-pack/commit/14021e09a427bb685a4005d51d827557c86a2d7f))
* add the runtime library and the config schema ([1be62c7](https://github.com/mohamed-rekiba/laravel-pack/commit/1be62c77d3fd03d74bb2a906a94e69d426740c43))
* **cli:** add init, check, and version ([efda8e0](https://github.com/mohamed-rekiba/laravel-pack/commit/efda8e02f9912b8f6149e7e41370b5e649ef0a34))
* **cli:** add the build command for binary targets ([246d02d](https://github.com/mohamed-rekiba/laravel-pack/commit/246d02d89b7613f3a16dddc48713c6baba871273))
* **cli:** build the archives, the app bundle, and the OS packages ([c62d58b](https://github.com/mohamed-rekiba/laravel-pack/commit/c62d58b011c2a867d1fc39e7739b74a167c45532))
* **config:** add env defaults and sign commands ([8352df2](https://github.com/mohamed-rekiba/laravel-pack/commit/8352df24a71df6917da9fc5e6f352b2af7fec6d7))
* **rust:** add the Rust runtime library and build Rust apps ([dbc77ad](https://github.com/mohamed-rekiba/laravel-pack/commit/dbc77ad4cec9de89286ef96d30839eeb4da5e0ce))
* ship the CLI as release binaries, and warn on another runtime release ([43e49f1](https://github.com/mohamed-rekiba/laravel-pack/commit/43e49f18c19d9f88eb44f4017580ab489f0ab17a))
* **site:** add the GitHub Pages site and the install scripts ([8b5e311](https://github.com/mohamed-rekiba/laravel-pack/commit/8b5e31162b2ca4b7eb57a9b66163a4cc3860c235))
* **site:** give the site its design, and serve its own fonts ([a23ab6b](https://github.com/mohamed-rekiba/laravel-pack/commit/a23ab6b0f632d55532a4837d3629237e37b7109f))
