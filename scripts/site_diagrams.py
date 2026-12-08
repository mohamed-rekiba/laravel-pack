"""Copies the diagrams into the site, in the colors of the site.

The diagram tool draws in GitHub's Primer colors, and the README keeps
those. The site has its own palette in docs/assets/tokens.css. Each color of a
diagram is a Primer hue, or a hue mixed into the background. This script
finds that hue and the amount of the mix, then makes the same mix from the
hue of the site that has the same role. It stops when a color fits no hue,
so that no Primer color gets into the site. Run it with `make site`.
"""

import re
import sys
from pathlib import Path

SRC = Path("docs/diagrams")
OUT = Path("dist/site/diagrams")
TOKENS = Path("docs/assets/tokens.css")

# The Primer colors that the diagram tool uses, for each theme.
PRIMER = {
    "dark": {
        "bg": "#0d1117", "panel": "#151b23", "gray": "#656c76", "line": "#3d444d", "fg": "#f0f6fc", "muted": "#9198a1",
        "blue": "#4493f8", "green": "#3fb950", "purple": "#ab7df8",
        "yellow": "#d29922", "orange": "#f0883e", "red": "#f85149",
    },
    "light": {
        "bg": "#ffffff", "panel": "#f6f8fa", "gray": "#818b98", "line": "#d1d9e0", "fg": "#1f2328", "muted": "#59636e",
        "blue": "#0969da", "green": "#1a7f37", "purple": "#8250df",
        "yellow": "#9a6700", "orange": "#bc4c00", "red": "#cf222e",
    },
}

# The role of each Primer hue, as a token of the site. In the diagrams,
# blue is the developer and the end user, purple is laravel-pack, red is an
# error for the developer to fix, and
# green, yellow, and orange are the targets that the build makes. Gray is
# the color of the lines; the site makes it from its text and background.
ROLE = {
    "fg": "fg", "gray": "gray", "blue": "dev", "purple": "tool", "red": "dev",
    "green": "out", "yellow": "out", "orange": "out",
}
# A diagram that uses a hue for another role. In the overview, green is
# the parts of laravel-pack: the CLI and the runtime library.
ROLES = {"overview": {"green": "tool"}}
# A line or a text in a role with an ink token takes the ink: the fill
# color of the role is too light for a line on light paper.
INK = 0.6
SAME = ("bg", "panel", "line", "fg", "muted")
# A shape of the class "zone" is a floor: the ground of a system. The
# diagram tool draws floors in blue or gray; the site draws them in neutral
# colors, so the inks stay on the things that act.
# The largest error of one channel, out of 255, for a fit to count. The
# diagram tool shades a few dark faces in its own way, up to 6.2 from a mix;
# that error does not change the role of the color.
FIT = 8
# The largest spread of the channels, out of 255, for a color to be gray.
GRAY = 16


def rgb(h):
    return [int(h[i:i + 2], 16) for i in (1, 3, 5)]


def hexa(c):
    return "#" + "".join(f"{max(0, min(255, round(v))):02x}" for v in c)


def tokens():
    css = TOKENS.read_text(encoding="utf-8")
    dark = re.search(r'\[data-md-color-scheme="slate"\] \{(.*?)\n\}', css, re.S).group(1)
    light = re.search(r'\[data-md-color-scheme="default"\] \{(.*?)\n\}', css, re.S).group(1)

    def read(block):
        return dict(re.findall(r"--([a-z-]+): (#[0-9a-f]{6});", block))

    return {"dark": read(dark), "light": read(light)}


def fit(color, primer):
    """Returns the Primer hue, and the amounts a and b, so that the color is
    a of the hue plus b of the background. A face in shade has a + b < 1:
    the rest is black."""
    bg = rgb(primer["bg"])
    c = rgb(color)
    best = None
    for name in ROLE:
        h = rgb(primer[name])
        hh = sum(v * v for v in h)
        hb = sum(x * y for x, y in zip(h, bg))
        bb = sum(v * v for v in bg)
        ch = sum(x * y for x, y in zip(c, h))
        cb = sum(x * y for x, y in zip(c, bg))
        det = hh * bb - hb * hb
        if det == 0:
            continue
        a = max(0.0, (ch * bb - cb * hb) / det)
        b = max(0.0, (cb * hh - ch * hb) / det)
        # A real mix: no more than all of the hue and the background.
        if a + b > 1.1:
            continue
        err = max(abs(a * x + b * y - z) for x, y, z in zip(h, bg, c))
        if best is None or err < best[3]:
            best = (name, a, b, err)
    return best


def lightness(c):
    return sum(c) / 3


def recolor(svg, theme, site, roles=ROLE):
    primer = PRIMER[theme]
    exact = {primer[k]: site[k] for k in SAME}
    errors = []

    def swap(color):
        color = color.lower()
        if color in exact:
            return exact[color]
        best = fit(color, primer)
        if best is None or best[3] > FIT:
            c = rgb(color)
            # A gray of Primer's own scale: the neutral of the same lightness.
            if max(c) - min(c) <= GRAY:
                return neutral(color)
            errors.append(color)
            return color
        name, a, b, _ = best
        role = roles[name]
        if a > INK and role + "-ink" in site:
            role += "-ink"
        bg, hue = rgb(site["bg"]), rgb(site[role])
        return hexa([a * h + b * g for h, g in zip(hue, bg)])

    def neutral(color):
        """The floor color: text mixed into the background by the amount
        that gives the same lightness as the Primer color. Below the
        lightness of the background, it mixes in black."""
        c, bg, fg = (lightness(rgb(x)) for x in (color, primer["bg"], primer["fg"]))
        t = (c - bg) / (fg - bg)
        sb, sf = rgb(site["bg"]), rgb(site["fg"])
        if t < 0:
            return hexa([v * (1 + t * 4) for v in sb])
        return hexa([b + t * (f - b) for b, f in zip(sb, sf)])

    def floor(tag):
        tag = re.sub(r'(fill)="(#[0-9a-fA-F]{6})"', lambda m: f'{m.group(1)}="{neutral(m.group(2))}"', tag)
        return re.sub(r'(stroke)="(#[0-9a-fA-F]{6})"', lambda m: f'{m.group(1)}="{site["line"]}"', tag)

    def each(m):
        text = m.group(0)
        if text.startswith("<"):
            if 'class="zone"' in text:
                return floor(text)
            return re.sub(r"#[0-9a-fA-F]{6}\b", lambda c: swap(c.group(0)), text)
        return swap(text)

    out = re.sub(r'<[a-z]+[^>]*class="zone"[^>]*>|#[0-9a-fA-F]{6}\b', each, svg)
    return out, sorted(set(errors))


def with_gray(site, theme):
    """Adds the gray of the site: the text mixed into the background by the
    same amount as Primer's gray."""
    primer = PRIMER[theme]
    bg, fg, gray = rgb(primer["bg"]), rgb(primer["fg"]), rgb(primer["gray"])
    t = sum((g - b) * (f - b) for g, b, f in zip(gray, bg, fg)) / sum((f - b) ** 2 for f, b in zip(fg, bg))
    sb, sf = rgb(site["bg"]), rgb(site["fg"])
    return {**site, "gray": hexa([b + t * (f - b) for b, f in zip(sb, sf)])}


def main():
    site = {theme: with_gray(t, theme) for theme, t in tokens().items()}
    OUT.mkdir(parents=True, exist_ok=True)
    failed = False
    for path in sorted(SRC.glob("*.svg")):
        theme = "dark" if path.stem.endswith("-dark") else "light"
        roles = {**ROLE, **ROLES.get(path.stem.removesuffix("-dark"), {})}
        out, errors = recolor(path.read_text(encoding="utf-8"), theme, site[theme], roles)
        for color in errors:
            print(f"{path}: {color} fits no Primer hue", file=sys.stderr)
            failed = True
        (OUT / path.name).write_text(out, encoding="utf-8")
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
