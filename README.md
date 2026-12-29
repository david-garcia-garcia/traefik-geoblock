[![Latest release](https://img.shields.io/github/v/release/david-garcia-garcia/traefik-geoblock?sort=semver)](https://github.com/david-garcia-garcia/traefik-geoblock/releases/latest)
[![Build](https://github.com/david-garcia-garcia/traefik-geoblock/actions/workflows/ci.yml/badge.svg?branch=master)](https://github.com/david-garcia-garcia/traefik-geoblock/actions/workflows/ci.yml)
[![Documentation](https://img.shields.io/badge/docs-website-0d9488)](https://david-garcia-garcia.github.io/traefik-geoblock/)
[![Go Report Card](https://goreportcard.com/badge/github.com/david-garcia-garcia/traefik-geoblock)](https://goreportcard.com/report/github.com/david-garcia-garcia/traefik-geoblock)
[![License](https://img.shields.io/badge/license-Apache%202.0-brightgreen.svg)](LICENSE)

# Traefik Geoblock and Geoenrich

<p align="center">
  <a href="https://david-garcia-garcia.github.io/traefik-geoblock/"><img src="assets/docs-banner.svg" alt="Read the documentation" width="880"></a>
</p>

<p align="center">
  <a href="https://david-garcia-garcia.github.io/traefik-geoblock/quick-start/"><b>Quick start</b></a> ·
  <a href="https://david-garcia-garcia.github.io/traefik-geoblock/how-it-works/"><b>How it works</b></a> ·
  <a href="https://david-garcia-garcia.github.io/traefik-geoblock/configuration/"><b>Configuration</b></a> ·
  <a href="https://david-garcia-garcia.github.io/traefik-geoblock/databases/"><b>Databases</b></a>
</p>

A Traefik middleware that looks up the client IP in a **local** GeoIP database (IP2Location, IPinfo or MaxMind) and writes country, city and ASN on the **request**, for your applications and access logs. The same lookup can **allow or block** by country or address range.

[![Animated diagram. A request goes through client IP, lookup, headers, skip rules and block rules before the application. A blocked request gets 403.](assets/diagrams/request.svg)](https://david-garcia-garcia.github.io/traefik-geoblock/how-it-works/)

## Quick start

<a name="installation"></a>It needs Traefik v3.5.0 or later. A country database is included, so there is no account to create.

```yaml
# Static configuration
experimental:
  plugins:
    geoblock:
      moduleName: github.com/david-garcia-garcia/traefik-geoblock
      version: v1.2.5
      settings:
        useunsafe: true # the IP2Location reader needs it
```

```yaml
# Dynamic configuration: add the middleware to your routers
http:
  middlewares:
    geo:
      plugin:
        geoblock:
          mode: enrich # only headers; enrichandblock also blocks
          requestHeaderEnrich:
            X-Geo-Country: country
```

Next: [check it, block by country, or try it locally](https://david-garcia-garcia.github.io/traefik-geoblock/quick-start/#add-a-first-middleware).

> [!WARNING]
> **Do not run Traefik middlewares as Yaegi plugins in production.** Compile this one into Traefik instead: see [Before production](https://david-garcia-garcia.github.io/traefik-geoblock/quick-start/#before-production).

## Documentation

<a name="geo-enrichment"></a><a name="optional-geoblock"></a><a name="geoip-database"></a><a name="source-priority"></a><a name="http-lookup-services"></a><a name="cache"></a><a name="common-providers"></a><a name="fieldspreconfigured"></a><a name="configuration-reference"></a><a name="client-ip-ipheaders"></a><a name="processing-order"></a>

Everything else is on the **[documentation site](https://david-garcia-garcia.github.io/traefik-geoblock/)**. Its sources are in [docs/](docs/README.md).

- [Add country, city and ASN](https://david-garcia-garcia.github.io/traefik-geoblock/enrichment/) to requests, logs and dashboards
- [Allow or block](https://david-garcia-garcia.github.io/traefik-geoblock/blocking/) by country or address range
- [Find the real client IP](https://david-garcia-garcia.github.io/traefik-geoblock/client-ip/) behind a load balancer or a CDN
- [Databases](https://david-garcia-garcia.github.io/traefik-geoblock/databases/) and [HTTP lookup services](https://david-garcia-garcia.github.io/traefik-geoblock/http-lookups/)
- [Configuration reference](https://david-garcia-garcia.github.io/traefik-geoblock/configuration/)

## More for Traefik

- [CrowdSec](https://github.com/david-garcia-garcia/crowdsec-bouncer-traefik-plugin): threat intelligence and automated blocking
- [ModSecurity CRS](https://github.com/david-garcia-garcia/traefik-modsecurity): web application firewall with the OWASP Core Rule Set
- [Traefik plugin catalog](https://david-garcia-garcia.github.io/traefik-plugin-catalog/): find other plugins, ranked by how well they are maintained
- [Traefik Rate Limit](https://doc.traefik.io/traefik/reference/routing-configuration/http/middlewares/ratelimit/)

## License

Apache License 2.0, see [LICENSE](LICENSE).

- This project includes IP2Location LITE data available from [`lite.ip2location.com`](https://lite.ip2location.com/database/ip-country).
- This project includes [IPinfo Lite](https://ipinfo.io) data (CC-BY-SA 4.0). IP address data powered by [IPinfo](https://ipinfo.io).
- This product includes GeoLite Data created by MaxMind, available from https://www.maxmind.com.
