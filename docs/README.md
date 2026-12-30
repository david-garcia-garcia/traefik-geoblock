[README](../README.md) › Documentation

# Documentation

Pick the page for what you want to do.

## Get started

| Page | What it covers |
| --- | --- |
| [Quick start](quick-start.md) | Install the plugin, add a first middleware, try it on your machine |
| [How it works](how-it-works.md) | The path of a request, step by step |

## Guides

| Page | What it covers |
| --- | --- |
| [Add country, city and ASN](enrichment.md) | Request headers, access logs and dashboards |
| [Allow or block](blocking.md) | Countries, address ranges, exceptions and the ban page |
| [Modes](modes.md) | One lookup shared by several routes, each with its own rules |
| [Find the real client IP](client-ip.md) | Behind a load balancer or a CDN, and forged headers |

## GeoIP data

| Page | What it covers |
| --- | --- |
| [Databases](databases.md) | IP2Location, IPinfo and MaxMind files, priority, automatic updates |
| [HTTP lookup services](http-lookups.md) | Ask a service instead of a file: cache, Redis, common providers |
| [Preconfigured fields](fields-preconfigured.md) | The name to use for each vendor package |

## Reference

| Page | What it covers |
| --- | --- |
| [Configuration reference](configuration.md) | Every setting and its default |
| [Benchmarks](benchmarks.md) | What a lookup costs, compiled and with Yaegi, with and without cache |
| [Decision reasons](decision-reasons.md) | What `pass:…` and `block:…` mean |

## Work on this site

The pages are the Markdown files of this folder. Preview or check them with [uv](https://docs.astral.sh/uv/), from the repository root:

```bash
uv run --with-requirements docs-site/requirements.txt python docs-site/site.py serve
uv run --with-requirements docs-site/requirements.txt python docs-site/site.py build
```

`build` fails on a broken link. The animated diagrams are drawn by [`docs-site/diagrams.py`](../docs-site/diagrams.py): change that file and run it, not the SVG.
