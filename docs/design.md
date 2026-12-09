# Design system of the site

Zensical builds the site from `docs/`. The site takes all its colors, fonts, and sizes from [`docs/assets/tokens.css`](assets/tokens.css). No other file names a color. This page says what each token is for, and how the theme uses it.

## The files

| File | What it does |
|---|---|
| `docs/assets/tokens.css` | The tokens, for each scheme. |
| `docs/assets/theme.css` | Gives Zensical the tokens: it sets the `--md-*` variables of the theme, the fonts, and the rules for Arabic text. Every page loads it. |
| `docs/assets/home.css` | The home page: the hero, the machine, the scene from website to desktop app, the sections, and the steps. Each rule is under `.lp-home`, so it changes no other page. |
| `docs/assets/home.js` | The tabs, the copy buttons, and the specks of the home page. |
| `docs/assets/favicon.svg` | The logo of laravel-pack: the header and the tab icon of each page, and the badge in the scene from website to desktop app. |
| `docs/assets/shots/` | The four images of the example app in that scene: in a browser and in its own window, each in a light and a dark version. |
| `docs/index.md`, `docs/ar/index.md` | The home page, in English and in Arabic. Each is HTML in a markdown file, with the side bars hidden. |
| `zensical.toml`, `zensical.ar.toml` | The English site, and the Arabic site that `make site` builds into `/ar/`. The Arabic site loads the same assets, one folder up. |

## The idea

The palette is a risograph print. A riso printer prints one ink at a time, and the layers make one sheet. laravel-pack does the same with an app: many parts go in, one app comes out. So the site has no black. Text is navy ink, and each other ink has one job: blue is laravel-pack and what the build makes, and cyan is the developer.

- **Light theme:** inks on paper. Zensical calls this scheme `default`.
- **Dark theme:** the paper colors on a navy sheet. Zensical calls this scheme `slate`.

The site opens in the theme of the visitor's system. The switch in the header changes it.

## Colors

| Token | Light | Dark | Use it for |
|---|---|---|---|
| `--bg` | `#f6f7fb` | `#0a0e26` | The page: the paper, or the navy sheet. |
| `--panel` | `#eceef6` | `#121838` | Blocks on the page: code, steps, inline code. |
| `--line` | `#c7cce2` | `#28305c` | Borders and rules. |
| `--fg` | `#0f1433` | `#f2f3f8` | Text. |
| `--muted` | `#4a5280` | `#a3aad0` | Text of less weight: notes, captions, nav. |
| `--dev` | `#00727d` | `#26c6da` | The developer and what they act on: the prompt, the keys of the config, the focus ring, an error to fix, and the arrows and steps of the scene from website to desktop app. |
| `--tool` | `#1565c0` | `#2196f3` | laravel-pack itself: the logo, the main button, the CLI on the machine screen. |
| `--out` | `#2196f3` | `#2196f3` | What the build makes, as a fill: the boxes. |
| `--out-ink` | `#3f51b5` | `#7986cb` | What the build makes, as a line or text. `--out` is too light for text on paper. |
| `--on-tool` | `#ffffff` | `#0a0e26` | Text on a `--tool` fill. |

Rules:

- Each ink has one role. Do not use `--tool` or `--out` for decoration: they mean laravel-pack and what it makes.
- `--tool` and `--out` share one blue: what laravel-pack makes carries its color. `--out-ink`, in indigo, tells them apart in lines and text.
- Each text color has a contrast of 4.5:1 or more on `--bg` and on `--panel`, in both themes. Check a new value before you add it.
- Use `color-mix()` with a token for a tint. Do not add a hex value to `theme.css` or `home.css`.

## Shading of the isometric drawings

A drawing gets its colors by mixing an ink into `--bg`. Each face of a block takes its own amount, so the light seems to come from one side.

| Tokens | For |
|---|---|
| `--mix-top`, `--mix-left`, `--mix-right` | Objects drawn as outlines, as in the diagrams. |
| `--flat-t`, `--flat-l`, `--flat-r` | The gray parts of a flat drawing: `--fg` mixed into `--bg`. |
| `--tint-t`, `--tint-l`, `--tint-r` | The inked parts of a flat drawing, such as the boxes. |
| `--screen` | The screen of the machine. |
| `--shadow` | The shadow under a drawing. |
| `--on-tint` | Text on an inked face. |

The machine in the hero comes from `scripts/site_machine.py`. Run it after you change the drawing.

## The diagrams

A page shows a diagram as two images, one for each theme. The suffixes `#gh-light-mode-only` and `#gh-dark-mode-only` hide the image of the other theme, on GitHub and on the site:

```markdown
![How laravel-pack builds your app](diagrams/how-it-builds.svg#gh-light-mode-only)
![How laravel-pack builds your app](diagrams/how-it-builds-dark.svg#gh-dark-mode-only)
```

The diagram tool draws in GitHub's Primer colors, and `docs/` keeps them for the README. `make site` runs `scripts/site_diagrams.py`, which writes each diagram into the site in the inks above:

| Primer hue | Its role in the diagrams | Site token |
|---|---|---|
| blue | The developer and the end user | `--dev` |
| red | An error for the developer to fix | `--dev` |
| purple | laravel-pack | `--tool` |
| green, yellow, orange | The targets. In the overview, green is the parts of laravel-pack, so there it is `--tool`. | `--out` and `--out-ink` |
| grays | Lines and text | Mixes of `--fg` into `--bg` |

A floor, the ground of a system (a shape of the class `zone`), is neutral: `--fg` mixed into `--bg`, with `--line` edges. The inks stay on the things that act.

The script finds the hue and the amount of each mix, and makes the same mix from the site token. It stops the build when a color fits no hue, so no Primer color gets into the site.

## The scene from website to desktop app

The second section of the home page shows the same example app twice: as a website in a browser, then as a desktop app in its own window. The heading and a line of text sit in the middle, over the scene. Between the windows, the laravel-pack logo sits on a badge inside a cycle of two arrows. Four steps run under it: write the app, add a window, build, and ship.

- Each image has a light and a dark version, with `#gh-light-mode-only` and `#gh-dark-mode-only`, as the diagrams have. The theme switch shows one of each pair. The images are in the blues of the site.
- The windows stand flat. A soft glow sits behind them, with no box: `--tool` behind the browser, `--dev` behind the app.
- The arrows and the steps are `--dev`.
- On the Arabic page the scene runs right to left, and the arrows mirror.
- On a phone the windows stand one above the other, the arrows turn to point down, and the steps form a grid of two by two.

## What it makes

Two cards side by side: the config, and the command with the files it makes in `dist/`. Each card has one border and the `--panel` fill. The keys of the config are `--dev`. On a phone the cards stand one above the other, and a long line scrolls in its card.

## Specks in the background

`docs/assets/home.js` draws small bits of the inks on a canvas behind the home page. They drift to the right and up, as the boxes ride out of the machine, and move at a quarter of the scroll. Most are `--tool`; the others are `--dev`, `--out`, and `--muted`. They take the colors of the theme when it changes.

- A visitor who asks for reduced motion gets no specks.
- The canvas takes no clicks, and a screen reader skips it.
- Keep them faint: a speck is never the thing a visitor reads.

## Type

- `--ui`: Ubuntu, with Noto Kufi Arabic, for headings, nav, and controls.
- `--text`: Ubuntu, with Noto Naskh Arabic, for body text.
- `--mono`: Ubuntu Mono, for code and file names.

The fonts are in `docs/assets/fonts/`, so the site loads nothing from another host. `font = false` in the Zensical config stops the theme from loading fonts from Google.

## Corners

| Token | Size | For |
|---|---|---|
| `--radius-s` | 4 px | Inline code, the focus ring. |
| `--radius-m` | 8 px | Controls: buttons, chips, tabs. |
| `--radius-l` | 12 px | Blocks: code, diagrams, steps, the tab bar. |
