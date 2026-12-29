"""Draw the animated diagrams of the documentation as SVG files.

GitHub shows an SVG as an image, and its CSS animation plays there. The site
puts the same SVG in the page and adds a button per scene (javascripts/diagram.js).

Usage (from the repository root), after changing this file:

    python docs-site/diagrams.py

The site build fails when an SVG does not match this file.
"""

from __future__ import annotations

import json
import re
import textwrap
from collections.abc import Callable
from dataclasses import dataclass, field
from html import escape
from math import dist
from pathlib import Path

FOLDER = Path(__file__).resolve().parent.parent / "assets" / "diagrams"
SPEED = 430  # pixels per second
TRAIL = 60
FADE = 0.2

LIGHT = {
    "bg": "#f8fafc", "frame": "#ffffff", "border": "#cbd5e1", "node": "#ffffff", "text": "#0f172a", "muted": "#56637a",
    "edge": "#94a3b8", "on": "#ffffff", "main": "#0f766e", "plugin": "#ecfdf5", "log-bg": "#fff7e6",
    "ok": "#15803d", "bad": "#c62828", "log": "#b45309", "info": "#2563eb",
}
DARK = {
    "bg": "#111a22", "frame": "#17232d", "border": "#334656", "node": "#1f2e3a", "text": "#e6f1f5", "muted": "#a3b4c2",
    "edge": "#678093", "on": "#0c141a", "main": "#5eead4", "plugin": "#12302f", "log-bg": "#33291a",
    "ok": "#4ade80", "bad": "#f87171", "log": "#fbbf24", "info": "#93c5fd",
}


@dataclass
class Drawing:
    """What one SVG shows. """

    name: str
    key: str  # prefix of the ids and classes, so that two drawings can share a page
    size: tuple[int, int]
    title: str
    still: str  # caption when the reader asked for no motion
    frames: dict  # boxes around other boxes: x, y, width, height, title
    nodes: dict  # x, y, width, height, name, second line, kind
    edges: dict  # points, kind (request, call, log, decision), arrow at both ends
    labels: list  # x, y, anchor, kind, text
    steps: list  # the badge of these nodes goes below them
    scenes: Callable[[Film], None]
    wrap: int = 100  # characters in a line of the caption
    static: list[str] = field(default_factory=list)  # more elements, over the frames
    css: list[str] = field(default_factory=list)  # the rules those elements need

    @property
    def target(self) -> Path:
        return FOLDER / f"{self.name}.svg"

    def center(self, node: str) -> tuple[float, float]:
        x, y, w, h = self.nodes[node][:4]
        return x + w / 2, y + h / 2


def rounded(points: list, radius: float = 12) -> str:
    """The path of a polyline with rounded corners."""
    out = f"M{points[0][0]:g} {points[0][1]:g}"
    for a, corner, b in zip(points, points[1:], points[2:]):
        enter, leave = (tuple(c + (p - c) * radius / dist(q, corner) for p, c in zip(q, corner)) for q in (a, b))
        out += f"L{enter[0]:g} {enter[1]:g}Q{corner[0]:g} {corner[1]:g} {leave[0]:g} {leave[1]:g}"
    return out + f"L{points[-1][0]:g} {points[-1][1]:g}"

class Film:
    """Collects keyframes and the elements they move, on one time line."""

    def __init__(self, drawing: Drawing) -> None:
        self.drawing = drawing
        self.keyframes: list[tuple[str, list]] = []
        self.scenes: list[dict] = []
        self.under: list[str] = []
        self.over: list[str] = []
        self.top: list[str] = []
        self.now = 0.0

    def animate(self, frames: list) -> str:
        name = f"arch-{len(self.keyframes)}"
        self.keyframes.append((name, frames))
        return f"arch-anim {name}"

    def show(self, start: float, stop: float) -> str:
        return self.animate([
            (start, {"opacity": 0}), (start + FADE, {"opacity": 1}), (stop - FADE, {"opacity": 1}), (stop, {"opacity": 0}),
        ])

    def travel(self, points: list, color: str, start: float) -> float:
        """Send a dot with a trail along the points; return when it arrives."""
        marks = [0.0]
        for a, b in zip(points, points[1:]):
            marks.append(marks[-1] + dist(a, b))
        total = marks[-1]
        duration = max(total / SPEED, 0.35)
        stop = start + duration
        trail = min(TRAIL, total / 2)
        gone = stop + duration * trail / total
        dot = self.animate(
            [(start - 0.01, {"opacity": 0}), (start, {"opacity": 1}), (stop, {"opacity": 1}), (stop + 0.01, {"opacity": 0})]
            + [(start + duration * m / total, {"transform": f"translate({p[0]:g}px,{p[1]:g}px)"}) for p, m in zip(points, marks)]
        )
        tail = self.animate([
            (start - 0.01, {"opacity": 0}), (start, {"opacity": 0.5, "stroke-dashoffset": f"{trail:.0f}"}),
            (gone, {"opacity": 0.5, "stroke-dashoffset": f"{-total:.0f}"}), (gone + 0.01, {"opacity": 0}),
        ])
        self.under.append(
            f'<path class="arch-trail arch-{color} {tail}" d="{rounded(points)}" pathLength="{total:.0f}" '
            f'stroke-dasharray="{trail:.0f} {2 * total:.0f}"/>'
        )
        self.over.append(f'<circle class="arch-dot arch-{color} {dot}" r="6.5"/>')
        return stop

    def glow(self, node: str, color: str, start: float, stop: float) -> None:
        x, y, w, h = self.drawing.nodes[node][:4]
        self.over.append(
            f'<rect class="arch-glow arch-{color} {self.show(start, stop)}" x="{x}" y="{y}" width="{w}" height="{h}" rx="10"/>'
        )

    def badge(self, node: str, color: str, text: str, start: float, stop: float) -> None:
        """A label on the top edge of a node, such as the status the visitor gets."""
        w = 18 + 8 * len(text)
        x, y = self.drawing.center(node)[0], self.drawing.nodes[node][1]
        if node in self.drawing.steps:  # Below the node: above it is the title of the frame.
            y += self.drawing.nodes[node][3] + 29
        self.top.append(
            f'<g class="{self.show(start, stop)}"><rect class="arch-dot arch-{color}" x="{x - w / 2:g}" y="{y - 20}" width="{w}" height="24" rx="12"/>'
            f'<text class="arch-badge" x="{x:g}" y="{y - 3}">{escape(text)}</text></g>'
        )

class Scene:
    """One scene: every mark it leaves stays until the scene ends."""

    def __init__(self, film: Film, label: str, caption: str) -> None:
        self.film, self.label, self.caption = film, label, caption
        self.start, self.at = film.now, film.now + 0.5
        self.marks: list = []

    def __enter__(self) -> "Scene":
        return self

    def __exit__(self, *_: object) -> None:
        # Long enough to read the caption.
        stop = max(self.at + 1.6, self.start + 1.5 + len(self.caption) / 21)
        for n, (call, args, start) in enumerate(self.marks):
            # A new mark on a node replaces the one it had.
            following = [m[2] for m in self.marks[n + 1 :] if m[0] == call and m[1][0] == args[0]]
            call(*args, start, following[0] + FADE if following else stop)
        self.film.over.append(caption(self.film.drawing, self.caption, self.film.show(self.start, stop)))
        self.film.scenes.append({"label": self.label, "at": round(self.start, 2), "caption": self.caption})
        self.film.now = stop

    def glow(self, node: str, color: str) -> None:
        if any(m[0] == self.film.glow and m[1] == (node, color) for m in self.marks):
            return
        self.marks.append((self.film.glow, (node, color), self.at - 0.05))

    def badge(self, node: str, color: str, text: str) -> None:
        self.marks.append((self.film.badge, (node, color, text), self.at - 0.05))

    def go(self, edge: str, color: str, back: bool = False) -> None:
        points = self.film.drawing.edges[edge][0]
        self.at = self.film.travel(points[::-1] if back else points, color, self.at)

    def ask(self, edge: str, node: str, color: str, answer: str) -> None:
        """A call to a backend and its answer."""
        self.go(edge, color)
        self.glow(node, answer)
        self.at += 0.1
        self.go(edge, answer, back=True)

    def enter(self, until: str, color: str = "info", passed: str = "ok") -> None:
        """The request reaches the plugin and passes every check before `until`."""
        drawing = self.film.drawing
        self.at = self.film.travel([drawing.edges["enter"][0][0], drawing.center(drawing.steps[0])], color, self.at)
        for step in drawing.steps[: drawing.steps.index(until)]:
            self.glow(step, passed)
            self.walk(step, color)

    def walk(self, step: str, color: str) -> None:
        drawing = self.film.drawing
        following = drawing.steps[drawing.steps.index(step) + 1]
        self.at = self.film.travel([drawing.center(step), drawing.center(following)], color, self.at)

    def refuse(self, step: str, color: str, status: str) -> None:
        """The check at `step` answers the visitor itself."""
        self.glow(step, color)
        drawing = self.film.drawing
        self.at = self.film.travel([drawing.center(step), drawing.edges["enter"][0][0]], color, self.at + 0.15)
        self.badge("client", color, status)


def caption(drawing: Drawing, text: str, cls: str) -> str:
    width, height = drawing.size
    limit = drawing.wrap
    rows = textwrap.wrap(text, limit)
    while len(textwrap.wrap(text, limit - 1)) == len(rows):  # Lines of a similar length.
        limit -= 1
    rows = textwrap.wrap(text, limit)
    spans = "".join(f'<tspan x="{width / 2:g}" y="{height - 45 + 22 * n}">{escape(row)}</tspan>' for n, row in enumerate(rows))
    return f'<text class="arch-caption {cls}">{spans}</text>'

def style(film: Film) -> str:
    def palette(colors: dict) -> str:
        return ";".join(f"--a-{name}:{value}" for name, value in colors.items())

    rules = [
        f".arch{{{palette(LIGHT)};font-family:Inter,system-ui,-apple-system,'Segoe UI',sans-serif}}",
        f"@media (prefers-color-scheme:dark){{.arch{{{palette(DARK)}}}}}",
        # On the site the reader picks the scheme.
        f"[data-md-color-scheme=default] .arch{{{palette(LIGHT)}}}",
        f"[data-md-color-scheme=slate] .arch{{{palette(DARK)}}}",
        ".arch-bg{fill:var(--a-bg);stroke:var(--a-border)}",
        ".arch-frame{fill:var(--a-frame);stroke:var(--a-border);stroke-width:1.5}",
        ".arch-frame.arch-plugin{fill:var(--a-plugin);stroke:var(--a-main);stroke-width:2}",
        ".arch-title{fill:var(--a-muted);font-size:13px;font-weight:600}.arch-title.arch-plugin{fill:var(--a-main)}",
        ".arch-node{fill:var(--a-node);stroke:var(--a-edge);stroke-width:1.5}",
        ".arch-node.arch-log{fill:var(--a-log-bg);stroke:var(--a-log);stroke-width:2}",
        ".arch-name{fill:var(--a-text);font-size:14.5px;font-weight:600;text-anchor:middle}",
        ".arch-sub{fill:var(--a-muted);font-size:12px;text-anchor:middle}",
        ".arch-edge{fill:none;stroke:var(--a-edge);stroke-width:1.8}",
        ".arch-edge.arch-call{stroke-dasharray:5 4}",
        ".arch-edge.arch-log{stroke:var(--a-log);stroke-width:2.4;stroke-dasharray:1 6;stroke-linecap:round}",
        ".arch-edge.arch-decision{stroke:var(--a-bad);stroke-width:2}",
        ".arch-label{fill:var(--a-muted);font-size:12.5px}",
        ".arch-label.arch-log{fill:var(--a-log);font-weight:600}.arch-label.arch-decision{fill:var(--a-bad);font-weight:600}",
        ".arch-head-edge{fill:var(--a-edge)}.arch-head-log{fill:var(--a-log)}.arch-head-decision{fill:var(--a-bad)}",
        ".arch-slot{fill:var(--a-node);stroke:var(--a-bad);stroke-width:1.2}",
        ".arch-badge{fill:var(--a-on);font-size:13px;font-weight:700;text-anchor:middle}",
        ".arch-caption{fill:var(--a-text);font-size:17px;font-weight:600;text-anchor:middle}",
        ".arch-glow{fill-opacity:.13;stroke-width:3}.arch-trail{fill:none;stroke-width:6;stroke-linecap:round}",
    ]
    for color in ("ok", "bad", "log", "info"):
        rules.append(
            f".arch-glow.arch-{color},.arch-dot.arch-{color}{{fill:var(--a-{color})}}"
            f".arch-glow.arch-{color},.arch-trail.arch-{color}{{stroke:var(--a-{color})}}"
        )
    rules += [
        f".arch-anim{{opacity:0;animation:{film.now:.2f}s linear infinite}}.arch-still{{opacity:0}}",
        "@media (prefers-reduced-motion:reduce){.arch .arch-anim{animation:none}.arch-still{opacity:1}}",
    ]
    rules += film.drawing.css
    for name, frames in film.keyframes:
        merged: dict[float, dict] = {0: {"opacity": 0}}
        for time, properties in frames:
            merged.setdefault(round(100 * max(time, 0) / film.now, 3), {}).update(properties)
        body = "".join(f"{at:g}%{{{';'.join(f'{k}:{v}' for k, v in merged[at].items())}}}" for at in sorted(merged))
        rules.append(f".arch .{name}{{animation-name:{name}}}@keyframes {name}{{{body}100%{{opacity:0}}}}")
    return "\n".join(rules)

def draw(drawing: Drawing) -> str:
    film = Film(drawing)
    drawing.scenes(film)
    width, height = drawing.size
    frames, edges, nodes = [], [], []
    for name, (x, y, w, h, title) in drawing.frames.items():
        extra = " arch-plugin" if name.startswith("plugin") else ""
        frames.append(f'<rect class="arch-frame{extra}" x="{x}" y="{y}" width="{w}" height="{h}" rx="14"/>')
        frames.append(f'<text class="arch-title{extra}" x="{x + 16}" y="{y + 22}">{title}</text>')
    for points, kind, both in drawing.edges.values():
        head = kind if kind in ("log", "decision") else "edge"
        start = f' marker-start="url(#arch-{head})"' if both else ""
        edges.append(f'<path class="arch-edge arch-{kind}" d="{rounded(points)}"{start} marker-end="url(#arch-{head})"/>')
    for x, y, anchor, kind, text in drawing.labels:
        extra = f" arch-{kind}" if kind else ""
        edges.append(f'<text class="arch-label{extra}" x="{x}" y="{y}" text-anchor="{anchor}">{text}</text>')
    for x, y, w, h, name, sub, kind in drawing.nodes.values():
        extra = " arch-log" if kind == "log" else ""
        nodes.append(f'<rect class="arch-node{extra}" x="{x}" y="{y}" width="{w}" height="{h}" rx="10"/>')
        nodes.append(f'<text class="arch-name" x="{x + w / 2:g}" y="{y + h / 2 - 3:g}">{name}</text>')
        nodes.append(f'<text class="arch-sub" x="{x + w / 2:g}" y="{y + h / 2 + 14:g}">{sub}</text>')
    markers = "".join(
        f'<marker id="arch-{head}" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="8" markerHeight="8" markerUnits="userSpaceOnUse" '
        f'orient="auto-start-reverse"><path class="arch-head-{head}" d="M0 0L10 5L0 10z"/></marker>'
        for head in ("edge", "log", "decision")
    )
    data = escape(json.dumps(film.scenes, ensure_ascii=False, separators=(",", ":")))
    svg = "\n".join([
        f'<svg class="arch" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {width} {height}" width="{width}" height="{height}" role="img" aria-labelledby="arch-t arch-d" data-scenes="{data}">',
        f'<title id="arch-t">{drawing.title}</title>',
        f'<desc id="arch-d">{escape(" ".join(scene["caption"] for scene in film.scenes))}</desc>',
        f"<style>\n{style(film)}\n</style>",
        f"<defs>{markers}</defs>",
        f'<rect class="arch-bg" x="0.5" y="0.5" width="{width - 1}" height="{height - 1}" rx="14"/>',
        *frames, *edges, *drawing.static, *film.under, *nodes, *film.over, *film.top, caption(drawing, drawing.still, "arch-still"),
        "</svg>",
    ]) + "\n"
    return re.sub(r"\barch\b", drawing.key, svg)

def request_scenes(film: Film) -> None:
    exit_ = film.drawing.edges["leave"][0][-1]

    def lookup(s: Scene, country: str) -> None:
        """Everything up to the headers, which every request gets."""
        s.enter("lookup")
        s.ask("database", "database", "info", "ok")
        s.glow("lookup", "ok")
        s.walk("lookup", "info")
        s.glow("headers", "ok")
        s.badge("headers", "ok", country)
        s.at += 0.3

    def leave(s: Scene, step: str, badge: str = "200") -> None:
        s.at = film.travel([film.drawing.center(step), exit_], "ok", s.at)
        s.glow("app", "ok")
        s.badge("app", "ok", badge)

    with Scene(film, "Allowed", "The plugin finds the client IP, looks up its country and writes the headers. The country is allowed, so the request goes on.") as s:
        lookup(s, "DE")
        s.walk("headers", "info")
        s.glow("skip", "info")
        s.walk("skip", "info")
        s.glow("rules", "ok")
        leave(s, "rules")

    with Scene(film, "Blocked", "Same path, blocked country. The plugin answers 403 itself, and the application never sees the request.") as s:
        lookup(s, "US")
        s.walk("headers", "info")
        s.glow("skip", "info")
        s.walk("skip", "info")
        s.refuse("rules", "bad", "403")

    with Scene(film, "Skipped path", "A path, method or header you exclude skips the rules, not the lookup: the request still carries its country.") as s:
        lookup(s, "US")
        s.walk("headers", "info")
        s.glow("skip", "log")
        s.badge("skip", "log", "/health")
        s.at += 0.4
        leave(s, "skip")

    with Scene(film, "Enrich only", "With mode: enrich nothing is blocked. The application reads the headers, and Traefik can keep them in its access log.") as s:
        lookup(s, "FR")
        leave(s, "headers", "country: FR")
        s.go("log", "log")
        s.glow("accesslog", "log")
        s.badge("accesslog", "log", "country: FR")

    with Scene(film, "Lookup fails", "No source answers. With banIfError: true, the default, the request is blocked. A skip rule would still let it through.") as s:
        s.enter("lookup")
        s.ask("service", "service", "info", "bad")
        s.glow("lookup", "bad")
        for step in ("lookup", "headers", "skip"):
            s.walk(step, "log")
        s.refuse("rules", "bad", "403")


REQUEST = Drawing(
    name="request",
    key="req",
    size=(1120, 500),
    title="The path of a request through the plugin",
    still="Every request is looked up and gets its headers first. Only then do the skip rules and the blocking rules run.",
    frames={
        "traefik": (205, 60, 715, 196, "Traefik"),
        "plugin": (221, 94, 683, 146, "This plugin, in order"),
    },
    nodes={
        "client": (20, 138, 140, 56, "Visitor", "browser, API or bot", ""),
        "ip": (238, 140, 120, 52, "Client IP", "ipHeaders", ""),
        "lookup": (370, 140, 120, 52, "Lookup", "country, city, ASN", ""),
        "headers": (502, 140, 120, 52, "Headers", "on the request", ""),
        "skip": (634, 140, 120, 52, "Skip rules", "path, method", ""),
        "rules": (766, 140, 120, 52, "Block rules", "CIDR, country", ""),
        "app": (965, 138, 135, 56, "Application", "your service", ""),
        "database": (345, 326, 170, 56, "GeoIP database", "local file", ""),
        "service": (555, 326, 170, 56, "HTTP service", "only if you add one", ""),
        "accesslog": (765, 326, 150, 56, "access.log", "keeps the headers", "log"),
    },
    edges={
        "enter": ([(160, 166), (238, 166)], "request", False),
        "s1": ([(358, 166), (370, 166)], "request", False),
        "s2": ([(490, 166), (502, 166)], "request", False),
        "s3": ([(622, 166), (634, 166)], "request", False),
        "s4": ([(754, 166), (766, 166)], "request", False),
        "leave": ([(886, 166), (965, 166)], "request", False),
        "database": ([(415, 192), (415, 326)], "call", True),
        "service": ([(445, 192), (445, 290), (640, 290), (640, 326)], "call", True),
        "log": ([(840, 256), (840, 326)], "log", False),
    },
    labels=[
        (407, 282, "end", "", "no network call"),
        (848, 296, "start", "log", "writes"),
    ],
    steps=["ip", "lookup", "headers", "skip", "rules"],
    scenes=request_scenes,
)


def client_ip_scenes(film: Film) -> None:
    hop = film.drawing.center

    with Scene(film, "The chain", "A visitor can send any X-Forwarded-For. The load balancer appends the address it saw, so only the right-hand side is reliable.") as s:
        s.glow("visitor", "bad")
        s.go("one", "bad")
        s.glow("forged", "bad")
        s.badge("forged", "bad", "forged")
        s.at += 0.3
        s.glow("balancer", "info")
        s.go("two", "info")
        s.glow("real", "ok")
        s.badge("real", "ok", "the real visitor")
        s.at += 0.3
        s.glow("peer", "info")
        s.badge("peer", "info", "who connected")

    with Scene(film, "CheckAll", "CheckAll, the default: every address must pass the CIDR and private rules, but the country is the first one found. Here, the forged one.") as s:
        s.at = film.travel([(60, hop("forged")[1]), hop("forged")], "info", s.at)
        s.glow("forged", "bad")
        s.badge("forged", "bad", "country read here")
        s.at = film.travel([hop("forged"), hop("real")], "info", s.at)
        s.glow("real", "info")
        s.badge("real", "info", "CIDR rules only")
        s.at = film.travel([hop("real"), hop("peer")], "info", s.at)
        s.glow("peer", "info")
        s.badge("peer", "info", "needs allowPrivate")

    with Scene(film, "CheckFirst", "CheckFirst: only the leftmost address counts. Safe only when your proxy overwrites the header instead of appending to it.") as s:
        s.at = film.travel([(60, hop("forged")[1]), hop("forged")], "info", s.at)
        s.glow("forged", "bad")
        s.badge("forged", "bad", "the only one read")

    with Scene(film, "CheckFirstNonePrivate", "CheckFirstNonePrivate: the first public address from the left. It steps over private proxies, but a forged public address still wins.") as s:
        s.at = film.travel([(60, hop("forged")[1]), hop("forged")], "info", s.at)
        s.glow("forged", "bad")
        s.badge("forged", "bad", "first public one")

    with Scene(film, "RightmostUntrusted", "RightmostUntrusted: from the right, skip your trustedProxies and evaluate the next address. What the visitor forged is never read.") as s:
        s.at = film.travel([(1090, hop("peer")[1]), hop("peer")], "info", s.at)
        s.glow("peer", "info")
        s.badge("peer", "info", "trusted: skipped")
        s.at += 0.3
        s.at = film.travel([hop("peer"), hop("real")], "info", s.at)
        s.glow("real", "ok")
        s.badge("real", "ok", "country read here")


CLIENT_IP = Drawing(
    name="client-ip",
    key="ips",
    size=(1120, 460),
    title="Which client IP each ipHeaderStrategy evaluates",
    still="The visitor writes the left of X-Forwarded-For and your proxy the right. RightmostUntrusted reads it from the right.",
    frames={
        "header": (50, 186, 660, 140, "X-Forwarded-For"),
        "remote": (740, 186, 330, 140, "remoteAddress"),
    },
    nodes={
        "visitor": (60, 60, 200, 56, "Visitor", "203.0.113.9", ""),
        "balancer": (460, 60, 200, 56, "Load balancer", "10.10.60.5", ""),
        "traefik": (860, 60, 200, 56, "Traefik", "with this plugin", ""),
        "forged": (75, 226, 280, 52, "198.51.100.7", "sent by the visitor", ""),
        "real": (405, 226, 280, 52, "203.0.113.9", "added by the load balancer", ""),
        "peer": (765, 226, 280, 52, "10.10.60.5", "the direct connection", ""),
    },
    edges={
        "one": ([(260, 88), (460, 88)], "request", False),
        "two": ([(660, 88), (860, 88)], "request", False),
    },
    labels=[
        (360, 78, "middle", "", "X-Forwarded-For: 198.51.100.7"),
        (760, 78, "middle", "", "adds 203.0.113.9"),
    ],
    steps=["forged", "real", "peer"],
    scenes=client_ip_scenes,
)


def sources_scenes(film: Film) -> None:
    center = film.drawing.center

    def fill(s: Scene, source: str, field_: str, value: str, color: str = "ok") -> None:
        x, y = center(source)
        s.at = film.travel([(x, y + 28), (x, 190), (center(field_)[0], 190), center(field_)], color, s.at)
        s.glow(field_, color)
        s.badge(field_, color, value)

    with Scene(film, "Fill the gaps", "The highest priority answers first. Later sources only fill the fields still empty, and are not asked when nothing is missing.") as s:
        s.go("s1", "info")
        s.glow("first", "ok")
        start = s.at
        fill(s, "first", "country", "DE")
        s.at = start + 0.3
        fill(s, "first", "city", "Berlin")
        s.go("s2", "info")
        s.glow("second", "ok")
        fill(s, "second", "asn", "3320")
        s.badge("third", "info", "not asked")

    with Scene(film, "One fails", "A source that fails is logged and the next ones are asked. The request goes on as long as one of them answers.") as s:
        s.go("s1", "info")
        s.glow("first", "bad")
        s.badge("first", "bad", "failed")
        s.at += 0.3
        s.go("s2", "info")
        s.glow("second", "ok")
        fill(s, "second", "asn", "3320")
        s.go("s3", "info")
        s.glow("third", "ok")
        start = s.at
        fill(s, "third", "country", "DE")
        s.at = start + 0.3
        fill(s, "third", "city", "Berlin")

    with Scene(film, "Unknown address", "Nobody knows this public address: the country is XX, which your rules can match, and the other headers say null.") as s:
        for edge, node in (("s1", "first"), ("s2", "second"), ("s3", "third")):
            s.go(edge, "info")
            s.glow(node, "log")
            s.badge(node, "log", "no answer")
            s.at += 0.15
        for name, value in (("country", "XX"), ("city", "null"), ("asn", "null")):
            s.glow(name, "log")
            s.badge(name, "log", value)
            s.at += 0.25


SOURCES = Drawing(
    name="sources",
    key="src",
    size=(1120, 470),
    title="How several sources complete one answer, by priority",
    still="Sources are asked from the highest priority to the lowest. The first non-empty value of each field wins.",
    frames={"record": (230, 214, 830, 136, "What the request gets: the first non-empty value of each field")},
    nodes={
        "ip": (20, 72, 140, 56, "Client IP", "one lookup", ""),
        "first": (230, 72, 230, 56, "cityDb", "local file · priority: 10", ""),
        "second": (530, 72, 230, 56, "asnDb", "local file · priority: 0", ""),
        "third": (830, 72, 230, 56, "remote", "HTTP service · priority: -10", ""),
        "country": (255, 252, 240, 52, "country", "X-Geo-Country", ""),
        "city": (525, 252, 240, 52, "city", "X-Geo-City", ""),
        "asn": (795, 252, 240, 52, "asn", "X-Geo-Asn", ""),
    },
    edges={
        "s1": ([(160, 100), (230, 100)], "request", False),
        "s2": ([(460, 100), (530, 100)], "request", False),
        "s3": ([(760, 100), (830, 100)], "request", False),
    },
    labels=[(495, 92, "middle", "", "then"), (795, 92, "middle", "", "then")],
    steps=["country", "city", "asn"],
    scenes=sources_scenes,
)


def http_scenes(film: Film) -> None:
    def miss(s: Scene, pod: str) -> None:
        s.go(f"enter-{pod}", "info")
        s.go(f"memory-{pod}", "info")
        s.glow(f"memory-{pod}", "log")
        s.badge(f"memory-{pod}", "log", "miss")
        s.at += 0.2

    with Scene(film, "First request", "Nobody has asked for this address yet: the service answers once, and memory and Redis keep the answer for http.cacheTTL.") as s:
        miss(s, "a")
        s.go("redis-a", "info")
        s.glow("redis", "log")
        s.badge("redis", "log", "miss")
        s.at += 0.2
        s.ask("service-a", "service", "info", "ok")
        s.glow("plugin-a", "ok")
        s.go("memory-a", "ok")
        s.badge("memory-a", "ok", "stored")
        s.glow("memory-a", "ok")
        s.go("redis-a", "ok")
        s.glow("redis", "ok")
        s.badge("redis", "ok", "stored")

    with Scene(film, "Next requests", "From then on the answer comes from memory, with no network call.") as s:
        for _ in range(3):
            s.go("enter-a", "info")
            s.go("memory-a", "info")
            s.go("memory-a", "ok", back=True)
        s.glow("memory-a", "ok")
        s.badge("memory-a", "ok", "hit")
        s.glow("plugin-a", "ok")

    with Scene(film, "Another instance", "With Redis, a second Traefik reuses the answer the first one stored, and so does an instance that has just restarted.") as s:
        miss(s, "b")
        s.go("redis-b", "info")
        s.glow("redis", "ok")
        s.badge("redis", "ok", "hit")
        s.go("redis-b", "ok", back=True)
        s.glow("memory-b", "ok")
        s.badge("memory-b", "ok", "stored")
        s.glow("plugin-b", "ok")

    with Scene(film, "Service down", "If the service fails, the failure is remembered for 10 seconds, so an outage does not make every request wait for the timeout.") as s:
        miss(s, "a")
        s.ask("service-a", "service", "info", "bad")
        s.glow("memory-a", "bad")
        s.badge("memory-a", "bad", "failed: 10 s")
        s.glow("plugin-a", "bad")

    with Scene(film, "Redis down", "Redis is never required. If it does not answer, the plugin asks the service and keeps the answer in memory.") as s:
        miss(s, "b")
        s.go("redis-b", "info")
        s.glow("redis", "bad")
        s.badge("redis", "bad", "down")
        s.at += 0.3
        s.ask("service-b", "service", "info", "ok")
        s.glow("memory-b", "ok")
        s.badge("memory-b", "ok", "stored")
        s.glow("plugin-b", "ok")


HTTP_CACHE = Drawing(
    name="http-cache",
    key="hca",
    size=(1120, 530),
    title="How answers of an HTTP lookup service are cached",
    still="Memory first, then Redis if you set it, then the service. An answer is kept for http.cacheTTL, a failure for 10 seconds.",
    frames={
        "plugin-a": (170, 70, 390, 120, "Traefik A"),
        "plugin-b": (170, 270, 390, 120, "Traefik B"),
    },
    nodes={
        "plugin-a": (190, 112, 140, 56, "Plugin", "http source", ""),
        "memory-a": (400, 112, 140, 56, "Memory", "10,000 addresses", ""),
        "plugin-b": (190, 312, 140, 56, "Plugin", "http source", ""),
        "memory-b": (400, 312, 140, 56, "Memory", "10,000 addresses", ""),
        "redis": (650, 202, 160, 56, "Redis or Valkey", "optional, shared", ""),
        "service": (920, 202, 170, 56, "HTTP service", "the provider you pick", ""),
    },
    edges={
        "enter-a": ([(30, 140), (190, 140)], "request", False),
        "enter-b": ([(30, 340), (190, 340)], "request", False),
        "memory-a": ([(330, 140), (400, 140)], "call", True),
        "memory-b": ([(330, 340), (400, 340)], "call", True),
        "redis-a": ([(540, 140), (730, 140), (730, 202)], "call", True),
        "redis-b": ([(540, 340), (730, 340), (730, 258)], "call", True),
        "service-a": ([(260, 112), (260, 40), (1005, 40), (1005, 202)], "call", True),
        "service-b": ([(260, 368), (260, 430), (1005, 430), (1005, 258)], "call", True),
    },
    labels=[
        (30, 128, "start", "", "requests"),
        (30, 328, "start", "", "requests"),
        (740, 176, "start", "", "2. ask Redis"),
        (365, 128, "middle", "", "1"),
        (365, 328, "middle", "", "1"),
        (740, 296, "start", "", "2. ask Redis"),
        (640, 32, "middle", "", "3. ask the service"),
        (640, 422, "middle", "", "3. ask the service"),
    ],
    steps=[],
    scenes=http_scenes,
)


def update_scenes(film: Film) -> None:
    def answer(s: Scene) -> None:
        s.go("requests", "info")
        s.go("requests", "ok", back=True)

    with Scene(film, "First start", "The bundled database answers from the first request. Meanwhile the plugin downloads the current one and swaps it in, with no restart.") as s:
        s.go("seed", "info")
        s.glow("open", "info")
        s.badge("open", "info", "bundled copy")
        answer(s)
        s.go("get", "info")
        s.glow("vendor", "ok")
        s.go("get", "ok", back=True)
        s.glow("file", "ok")
        s.badge("file", "ok", "20261201")
        s.at += 0.3
        s.go("swap", "ok")
        s.glow("open", "ok")
        s.badge("open", "ok", "20261201")
        answer(s)

    with Scene(film, "Every 24 hours", "Once a day the plugin checks the date of the file. It downloads a new one only when the current one is more than 30 days old.") as s:
        s.badge("open", "info", "20261101")
        s.badge("file", "log", "over 30 days")
        s.glow("file", "log")
        s.at += 0.8
        s.go("get", "info")
        s.glow("vendor", "ok")
        s.go("get", "ok", back=True)
        s.glow("file", "ok")
        s.badge("file", "ok", "20261201")
        s.at += 0.3
        s.go("swap", "ok")
        s.glow("open", "ok")
        s.badge("open", "ok", "20261201")

    with Scene(film, "Restart", "With a persistent volume, a restart opens the newest dated file at once. On a temporary folder it would start again from the bundled copy.") as s:
        s.glow("file", "ok")
        s.badge("file", "ok", "20261201")
        s.at += 0.4
        s.go("swap", "ok")
        s.glow("open", "ok")
        s.badge("open", "ok", "20261201")
        answer(s)

    with Scene(film, "Download fails", "If the vendor does not answer, the database already open keeps working. The plugin logs an error and tries again at the next daily check.") as s:
        s.badge("open", "info", "20261101")
        s.go("get", "info")
        s.glow("vendor", "bad")
        s.badge("vendor", "bad", "error")
        s.at += 0.3
        s.glow("open", "ok")
        answer(s)


AUTO_UPDATE = Drawing(
    name="auto-update",
    key="upd",
    size=(1120, 440),
    title="How the plugin keeps a local database up to date",
    still="The plugin opens the newest file it has, checks its age every day, and swaps in a new download without restarting Traefik.",
    frames={
        "dir": (340, 66, 300, 130, "databaseAutoUpdateDir"),
        "plugin": (770, 66, 330, 270, "This plugin, inside Traefik"),
    },
    nodes={
        "vendor": (20, 114, 190, 56, "Database vendor", "IP2Location, IPinfo, MaxMind", ""),
        "file": (365, 114, 250, 56, "Dated file", "YYYYMMDD_source.BIN", ""),
        "open": (795, 114, 280, 56, "Open database", "answers every lookup", ""),
        "bundled": (365, 264, 250, 56, "Bundled database", "shipped in seeds/", ""),
        "traffic": (795, 256, 280, 56, "Requests", "never wait for a download", ""),
    },
    edges={
        "get": ([(340, 142), (210, 142)], "call", True),
        "swap": ([(615, 142), (795, 142)], "request", False),
        "seed": ([(615, 292), (700, 292), (700, 158), (795, 158)], "request", False),
        "requests": ([(935, 256), (935, 170)], "call", True),
    },
    labels=[
        (275, 132, "middle", "", "HTTPS"),
        (688, 132, "middle", "", "hot swap"),
        (712, 232, "start", "", "until then"),
    ],
    steps=[],
    scenes=update_scenes,
)


def modes_scenes(film: Film) -> None:
    def enrich(s: Scene, country: str) -> None:
        s.go("enter", "info")
        s.glow("enrich", "info")
        s.ask("database", "database", "info", "ok")
        s.glow("enrich", "ok")
        s.badge("enrich", "ok", f"country: {country}")
        s.at += 0.2

    with Scene(film, "One lookup", "One shared middleware does the lookup and writes the country. Each route adds a small middleware with its own list.") as s:
        enrich(s, "US")
        s.go("to-shop", "info")
        s.glow("shop-rule", "ok")
        s.go("shop", "ok")
        s.glow("shop", "ok")
        s.badge("shop", "ok", "200")

    with Scene(film, "Another route", "The same visitor on another route: same lookup, same header, a different list. Here the country is not on it.") as s:
        enrich(s, "US")
        s.go("to-admin", "info")
        s.glow("admin-rule", "bad")
        s.badge("admin-rule", "bad", "403")
        s.at += 0.2
        s.go("to-admin", "bad", back=True)
        s.go("enter", "bad", back=True)
        s.badge("client", "bad", "403")

    with Scene(film, "Wrong order", "A block middleware does not look anything up. If it runs before enrich, the country is missing and banIfError blocks the request.") as s:
        s.at = film.travel([(160, 208), (190, 208), (190, 90), (600, 90), (600, 142), (640, 142)], "info", s.at)
        s.glow("shop-rule", "bad")
        s.badge("shop-rule", "bad", "no country header")
        s.at += 0.4
        s.at = film.travel([(640, 142), (600, 142), (600, 90), (190, 90), (190, 208), (160, 208)], "bad", s.at)
        s.badge("client", "bad", "403")


MODES = Drawing(
    name="modes",
    key="mod",
    size=(1120, 470),
    title="One shared enrich middleware and one block middleware per route",
    still="The enrich middleware looks up the country once. Each block middleware reads that header and applies its own list.",
    frames={"plugin": (210, 60, 660, 310, "Traefik, with three middlewares of this plugin")},
    nodes={
        "client": (20, 180, 140, 56, "Visitor", "from the US", ""),
        "enrich": (240, 180, 200, 56, "geo-enrich", "mode: enrich", ""),
        "database": (240, 296, 200, 52, "GeoIP database", "opened once", ""),
        "shop-rule": (640, 114, 200, 56, "geo-block-us", "allowedCountries: US", ""),
        "admin-rule": (640, 246, 200, 56, "geo-block-eu", "allowedCountries: DE, FR", ""),
        "shop": (940, 114, 160, 56, "shop.example", "first route", ""),
        "admin": (940, 246, 160, 56, "admin.example", "second route", ""),
    },
    edges={
        "enter": ([(160, 208), (240, 208)], "request", False),
        "database": ([(340, 236), (340, 296)], "call", True),
        "to-shop": ([(440, 208), (540, 208), (540, 142), (640, 142)], "request", False),
        "to-admin": ([(440, 208), (540, 208), (540, 274), (640, 274)], "request", False),
        "shop": ([(840, 142), (940, 142)], "request", False),
        "admin": ([(840, 274), (940, 274)], "request", False),
    },
    labels=[(448, 198, "start", "", "X-IPCountry")],
    steps=[],
    scenes=modes_scenes,
)

DRAWINGS = [REQUEST, CLIENT_IP, SOURCES, HTTP_CACHE, AUTO_UPDATE, MODES]


def outdated() -> list[str]:
    """The SVG files that are missing or do not match this script."""
    return [d.target.name for d in DRAWINGS if not d.target.exists() or d.target.read_text(encoding="utf-8") != draw(d)]


if __name__ == "__main__":
    FOLDER.mkdir(parents=True, exist_ok=True)
    for drawing in DRAWINGS:
        drawing.target.write_text(draw(drawing), encoding="utf-8", newline="\n")
        print(drawing.target.name)
