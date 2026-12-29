"""Build or preview the documentation site.

The Markdown under docs/ stays the single source and keeps reading well on
GitHub. This script stages a copy of them in docs-site/.build/
for Zensical, adapted to a site:

- docs-site/home.md is the landing page, docs/README.md the overview page;
- links to pages are rewritten to their staged location, including absolute
  GitHub links to docs/ pages;
- links to anything outside docs/ (examples, sources) point to GitHub;
- the "Documentation › Page" breadcrumb line at the top of a page is dropped,
  the site has its own navigation;
- GitHub alerts (> [!WARNING]) become admonitions;
- animated diagrams (assets/diagrams/*.svg) are marked, so that
  javascripts/diagram.js adds their controls.

Files under docs-site/ other than the build tooling (home.md, stylesheets/,
javascripts/) are site-only and copied as they are.

Usage (from the repository root):

    uv run --with-requirements docs-site/requirements.txt python docs-site/site.py serve
    uv run --with-requirements docs-site/requirements.txt python docs-site/site.py build

`build` fails on a link to a page or anchor that does not exist, and on a
diagram that does not match its source (see diagrams.py).
"""

from __future__ import annotations

import html.parser
import posixpath
import re
import shutil
import subprocess
import sys
import time
from pathlib import Path

import diagrams

SITE_DIR = Path(__file__).resolve().parent
REPO = SITE_DIR.parent
STAGE = SITE_DIR / ".build"
OUTPUT = SITE_DIR / ".site"
CONFIG = SITE_DIR / "mkdocs.yml"

GITHUB = "https://github.com/david-garcia-garcia/traefik-geoblock"
GITHUB_BLOB = f"{GITHUB}/blob/master/"
GITHUB_TREE = f"{GITHUB}/tree/master/"

# Repository path -> staged path, for pages that move.
RENAMES = {
    "docs/README.md": "overview.md",
}

# Site-only files, copied as they are: docs-site path -> staged path.
SITE_ONLY = {"home.md": "index.md", "stylesheets": "stylesheets", "javascripts": "javascripts"}

ALERT_TYPES = {
    "NOTE": "note",
    "TIP": "tip",
    "IMPORTANT": "info",
    "WARNING": "warning",
    "CAUTION": "danger",
}

LINK_RE = re.compile(r"(\]\()([^)\s]+)((?:\s+\"[^\"]*\")?\))")
HTML_SRC_RE = re.compile(r"((?:src|href)=\")([^\"]+)(\")")
DIAGRAM_RE = re.compile(r"(!\[[^\]]*\]\([^)\s]*/diagrams/[^)\s]+\.svg\))")
BREADCRUMB_RE = re.compile(r"^\[[^\]]+\]\([^)]+\).*›")
ALERT_RE = re.compile(r"^>\s*\[!(\w+)\]\s*$")
FENCE_RE = re.compile(r"^\s*(```|~~~)")


def source_files() -> list[Path]:
    """Repository-relative paths of every file the site is built from."""
    files: list[Path] = []
    for folder in ("docs", "assets"):
        files += sorted(p.relative_to(REPO) for p in (REPO / folder).rglob("*") if p.is_file())
    return files


def staged_path(repo_path: str) -> str | None:
    """Where a repository file lands in the site, or None if it stays on GitHub."""
    if repo_path in RENAMES:
        return RENAMES[repo_path]
    if repo_path.startswith("docs/"):
        return repo_path[len("docs/") :]
    if repo_path.startswith("assets/"):
        return "assets/" + repo_path[len("assets/") :]
    return None


def rewrite_url(url: str, src_repo_path: str) -> str:
    if url.startswith(GITHUB_BLOB):
        target = url[len(GITHUB_BLOB) :]
    elif url.startswith("#") or re.match(r"^[a-z][a-z0-9+.-]*:", url):
        return url
    else:
        target = posixpath.normpath(posixpath.join(posixpath.dirname(src_repo_path), url))

    path, _, anchor = target.partition("#")
    anchor = f"#{anchor}" if anchor else ""

    staged = staged_path(path)
    if staged is None or not (REPO / path).exists():
        if url.startswith(GITHUB_BLOB):
            return url
        base = GITHUB_TREE if (REPO / path).is_dir() else GITHUB_BLOB
        return f"{base}{path}{anchor}"

    here = posixpath.dirname(staged_path(src_repo_path) or "")
    return posixpath.relpath(staged, here or ".") + anchor


def convert_alerts(lines: list[str]) -> list[str]:
    out: list[str] = []
    i = 0
    while i < len(lines):
        match = ALERT_RE.match(lines[i])
        if not match or match.group(1).upper() not in ALERT_TYPES:
            out.append(lines[i])
            i += 1
            continue
        kind = ALERT_TYPES[match.group(1).upper()]
        i += 1
        body: list[str] = []
        while i < len(lines) and lines[i].startswith(">"):
            body.append(re.sub(r"^>\s?", "", lines[i]))
            i += 1
        while body and not body[0].strip():
            body.pop(0)
        title = ""
        if body and re.fullmatch(r"\*\*[^*]+\*\*", body[0].strip()):
            title = ' "' + body.pop(0).strip().strip("*").replace('"', "'") + '"'
        out.append(f"!!! {kind}{title}")
        out.append("")
        out.extend(("    " + line) if line.strip() else "" for line in body)
        out.append("")
    return out


def transform(text: str, src_repo_path: str) -> str:
    lines = text.splitlines()
    first = next((n for n, line in enumerate(lines) if line.strip()), None)
    if first is not None and BREADCRUMB_RE.match(lines[first]):
        del lines[first]

    in_fence = False
    for n, line in enumerate(lines):
        if FENCE_RE.match(line):
            in_fence = not in_fence
            continue
        if in_fence:
            continue
        line = LINK_RE.sub(lambda m: m.group(1) + rewrite_url(m.group(2), src_repo_path) + m.group(3), line)
        line = HTML_SRC_RE.sub(lambda m: m.group(1) + rewrite_url(m.group(2), src_repo_path) + m.group(3), line)
        lines[n] = DIAGRAM_RE.sub(r"\1{ data-diagram=1 }", line)

    text = "\n".join(convert_alerts(lines)) + "\n"
    return text


def write_if_changed(dest: Path, data: bytes) -> bool:
    if dest.exists() and dest.read_bytes() == data:
        return False
    dest.parent.mkdir(parents=True, exist_ok=True)
    dest.write_bytes(data)
    return True


def stage() -> int:
    """Stage every source file; returns how many staged files changed."""
    wanted: set[Path] = set()
    changed = 0
    for rel in source_files():
        repo_path = rel.as_posix()
        dest = STAGE / staged_path(repo_path)
        wanted.add(dest)
        if rel.suffix == ".md":
            data = transform((REPO / rel).read_text(encoding="utf-8"), repo_path).encode("utf-8")
        else:
            data = (REPO / rel).read_bytes()
        changed += write_if_changed(dest, data)
    for src, dest_name in SITE_ONLY.items():
        src_path = SITE_DIR / src
        files = sorted(p for p in src_path.rglob("*") if p.is_file()) if src_path.is_dir() else [src_path]
        for f in files:
            dest = STAGE / dest_name / f.relative_to(src_path) if src_path.is_dir() else STAGE / dest_name
            wanted.add(dest)
            changed += write_if_changed(dest, f.read_bytes())
    if STAGE.exists():
        for stale in [p for p in STAGE.rglob("*") if p.is_file() and p not in wanted]:
            stale.unlink()
            changed += 1
    return changed


class _Html(html.parser.HTMLParser):
    def __init__(self) -> None:
        super().__init__()
        self.ids: set[str] = set()
        self.hrefs: list[str] = []
        self._skip = 0

    def handle_starttag(self, tag: str, attrs: list[tuple[str, str | None]]) -> None:
        a = dict(attrs)
        if a.get("id"):
            self.ids.add(a["id"])
        if tag == "a" and a.get("name"):
            self.ids.add(a["name"])
        # Theme chrome (header, nav, footer) links to every page; check content only.
        if tag in ("header", "nav", "footer"):
            self._skip += 1
        if tag == "a" and a.get("href") and not self._skip:
            self.hrefs.append(a["href"])

    def handle_endtag(self, tag: str) -> None:
        if tag in ("header", "nav", "footer") and self._skip:
            self._skip -= 1


def check_links() -> list[str]:
    """Every in-site link must reach an existing page and anchor."""
    pages: dict[Path, _Html] = {}
    for page in OUTPUT.rglob("*.html"):
        parser = _Html()
        parser.feed(page.read_text(encoding="utf-8"))
        pages[page.resolve()] = parser

    errors: list[str] = []
    for page, parser in pages.items():
        for href in parser.hrefs:
            if re.match(r"^[a-z][a-z0-9+.-]*:", href) or href.startswith("//"):
                continue
            path, _, anchor = href.partition("#")
            target = (page.parent / path).resolve() if path else page
            if target.is_dir():
                target = target / "index.html"
            where = page.relative_to(OUTPUT.resolve()).as_posix()
            if target not in pages:
                if not target.exists():
                    errors.append(f"{where}: broken link {href}")
                continue
            if anchor and anchor not in pages[target].ids:
                errors.append(f"{where}: missing anchor {href}")
    return sorted(set(errors))


def zensical(*args: str) -> list[str]:
    exe = shutil.which("zensical")
    if not exe:
        sys.exit("zensical not found: run through `uv run --with-requirements docs-site/requirements.txt`")
    return [exe, *args, "--config-file", str(CONFIG)]


def build() -> int:
    if outdated := diagrams.outdated():
        print(f"Run `python docs-site/diagrams.py`: {', '.join(outdated)} does not match it", file=sys.stderr)
        return 1
    stage()
    if OUTPUT.exists():
        shutil.rmtree(OUTPUT)
    result = subprocess.run(zensical("build", "--clean", "--strict"), cwd=SITE_DIR)
    if result.returncode:
        return result.returncode
    errors = check_links()
    for error in errors:
        print(error, file=sys.stderr)
    print(f"{len(errors)} broken link(s)" if errors else "Links OK")
    return 1 if errors else 0


def serve(extra: list[str]) -> int:
    stage()
    proc = subprocess.Popen(zensical("serve", *extra), cwd=SITE_DIR)
    try:
        while proc.poll() is None:
            time.sleep(1)
            if stage():
                print("Docs changed: staged again", flush=True)
    except KeyboardInterrupt:
        pass
    finally:
        if proc.poll() is None:
            proc.terminate()
            proc.wait()
    return proc.returncode or 0


def main() -> int:
    command = sys.argv[1] if len(sys.argv) > 1 else ""
    if command == "build":
        return build()
    if command == "serve":
        return serve(sys.argv[2:])
    if command == "stage":
        stage()
        return 0
    print(__doc__)
    return 2


if __name__ == "__main__":
    sys.exit(main())
