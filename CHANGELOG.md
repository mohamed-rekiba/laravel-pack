# Changelog

## [0.3.0](https://github.com/mohamed-rekiba/laravel-pack/compare/v0.2.0...v0.3.0) (2026-12-06)


### ⚠ BREAKING CHANGES

* the module path is now github.com/mohamed-rekiba/laravel-pack. Drop the old tool, add the new one, and run go tool laravel-pack init. See docs/upgrading.md.
* the module path is now github.com/mohamed-rekiba/laravel-pack. Drop the old tool, add the new one, and run go tool laravel-pack init. See docs/upgrading.md.

### Features

* add env defaults, APP_KEY in the keychain, and the launch secret ([ba84868](https://github.com/mohamed-rekiba/laravel-pack/commit/ba8486815436e90dd1d5a85afc2e205c6a61e508))
* add env defaults, APP_KEY in the keychain, and the launch secret ([523f9fc](https://github.com/mohamed-rekiba/laravel-pack/commit/523f9fc54816ec1f70aa564e18cf9b6043489a18))
* **cli:** build the archives, the app bundle, and the OS packages ([#13](https://github.com/mohamed-rekiba/laravel-pack/issues/13)) ([74ad3a3](https://github.com/mohamed-rekiba/laravel-pack/commit/74ad3a3c23d6f03c9a520e6cc9fa3477e7f7b511))
* **rust:** add the Rust runtime library and build Rust apps ([#15](https://github.com/mohamed-rekiba/laravel-pack/issues/15)) ([6613a4d](https://github.com/mohamed-rekiba/laravel-pack/commit/6613a4dd603f5fa83ce431cdf21bdae9e306ceaa))
* ship the CLI as release binaries, and warn on another runtime release ([c3bedce](https://github.com/mohamed-rekiba/laravel-pack/commit/c3bedcefe81eea636f87653c274c5ee085e61de5))
* **site:** add the GitHub Pages site and the install scripts ([#11](https://github.com/mohamed-rekiba/laravel-pack/issues/11)) ([b848c23](https://github.com/mohamed-rekiba/laravel-pack/commit/b848c230d5db68ca907772ad2f3d2115b8afc91e))
* **site:** self-host the fonts, and fix the Arabic wording ([#17](https://github.com/mohamed-rekiba/laravel-pack/issues/17)) ([83112d4](https://github.com/mohamed-rekiba/laravel-pack/commit/83112d4980c6e966dc2393fb743dd674adefdcf0))


### Bug Fixes

* **cli:** keep the home folder out of each binary ([#16](https://github.com/mohamed-rekiba/laravel-pack/issues/16)) ([7362a60](https://github.com/mohamed-rekiba/laravel-pack/commit/7362a60b5c3f7c0bff8c5a173dc5126a9916e817))


### Code Refactoring

* move the module to github.com/mohamed-rekiba/laravel-pack ([be3473f](https://github.com/mohamed-rekiba/laravel-pack/commit/be3473f56f46e9c2426c8aad666a6b76a968c8e0))
* move the module to github.com/mohamed-rekiba/laravel-pack ([378c05b](https://github.com/mohamed-rekiba/laravel-pack/commit/378c05bae14c886b9e73c84abd3eef74f0f72915))

## [0.2.0](https://github.com/mohamed-rekiba/laravel-pack-go/compare/v0.1.0...v0.2.0) (2026-12-06)


### Features

* **cli:** add the build command for binary targets ([7b1f802](https://github.com/mohamed-rekiba/laravel-pack-go/commit/7b1f802f58bf1c7aed7c48cad97967d4378db730))

## 0.1.0 (2026-12-06)


### Features

* add the runtime library and the config schema ([6af2156](https://github.com/mohamed-rekiba/laravel-pack-go/commit/6af215698aa4375452e6d857fe29b94ba09616c4))
* **cli:** add init, check, and version ([ab60205](https://github.com/mohamed-rekiba/laravel-pack-go/commit/ab60205f4316fe04f39e7e3f98f3337f85bb97ea))
* **config:** add env defaults and sign commands ([09c743f](https://github.com/mohamed-rekiba/laravel-pack-go/commit/09c743fc24f43063600d62d2671b97c970ddf010))
