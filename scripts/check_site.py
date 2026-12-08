"""Checks the built site in dist/site before it is deployed.

It fails when a page links to a local file that is not there, such as a
file of the repository outside docs/, or to an #anchor that the page does
not have. Run it with
`make site-check`.
"""

import sys
from html.parser import HTMLParser
from pathlib import Path
from urllib.parse import unquote, urlsplit

SITE = Path("dist/site")
BASE = "/laravel-pack/"


class Links(HTMLParser):
    def __init__(self):
        super().__init__()
        self.links = []
        self.ids = set()

    def handle_starttag(self, tag, attrs):
        for name, value in attrs:
            if name in ("href", "src", "srcset") and value:
                self.links.append(value)
            elif name == "id" and value:
                self.ids.add(value)


def ids_of(page, cache={}):
    """The ids of the elements of a page, which a link's #anchor names."""
    if page not in cache:
        parser = Links()
        parser.feed(page.read_text(encoding="utf-8"))
        cache[page] = parser.ids
    return cache[page]


def local_target(page, link):
    parts = urlsplit(link)
    if parts.scheme or parts.netloc or not parts.path:
        return None
    # The site is served under BASE, so a link from the root of the domain
    # starts with it.
    if parts.path.startswith("/"):
        if not parts.path.startswith(BASE):
            return SITE / "outside" / parts.path.lstrip("/")
        target = (SITE / parts.path[len(BASE):]).resolve()
    else:
        target = (page.parent / parts.path).resolve()
    if target.is_dir():
        target = target / "index.html"
    return target


def main():
    errors = []
    pages = sorted(SITE.rglob("*.html"))
    if not pages:
        errors.append(f"{SITE} has no pages: run make site")
    for page in pages:
        parser = Links()
        parser.feed(page.read_text(encoding="utf-8"))
        for link in parser.links:
            target = local_target(page, link)
            if target and not target.is_file():
                errors.append(f"{page.relative_to(SITE)}: {link} is not in the site")
                continue
            parts = urlsplit(link)
            if parts.scheme or parts.netloc:
                continue
            anchor = unquote(parts.fragment)
            # The theme suffixes of an image, and #, name no element.
            if not anchor or anchor.startswith("gh-") or target and target.suffix != ".html":
                continue
            if anchor not in ids_of(target or page):
                errors.append(f"{page.relative_to(SITE)}: {link} names no element of the page")
    for error in errors:
        print(error, file=sys.stderr)
    print(f"checked {len(pages)} pages")
    return 1 if errors else 0


if __name__ == "__main__":
    sys.exit(main())
