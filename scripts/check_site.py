"""Checks the built site in dist/site before it is deployed.

It fails when a page links to a local file that is not there. Run it with
`make site-check`.
"""

import sys
from html.parser import HTMLParser
from pathlib import Path
from urllib.parse import urlsplit

SITE = Path("dist/site")


class Links(HTMLParser):
    def __init__(self):
        super().__init__()
        self.links = []

    def handle_starttag(self, tag, attrs):
        for name, value in attrs:
            if name in ("href", "src", "srcset", "data-light", "data-dark") and value:
                self.links.append(value)


def local_target(page, link):
    parts = urlsplit(link)
    if parts.scheme or parts.netloc or not parts.path:
        return None
    target = (page.parent / parts.path).resolve()
    if parts.path.endswith("/"):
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
    for error in errors:
        print(error, file=sys.stderr)
    print(f"checked {len(pages)} pages")
    return 1 if errors else 0


if __name__ == "__main__":
    sys.exit(main())
