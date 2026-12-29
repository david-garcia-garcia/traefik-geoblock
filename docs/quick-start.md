[Documentation](README.md) › Quick start

# Quick start

Install the plugin, add one middleware, and check that your requests carry a country. No account and no token: a country database comes with the plugin.

- [Install](#install)
- [Add a first middleware](#add-a-first-middleware)
- [Check it](#check-it)
- [Try it locally](#try-it-locally)
- [Before production](#before-production)

## Install

**Traefik v3.5.0 or later** is required, and **unsafe operations must be enabled** for this plugin. Traefik may label that setting "unsafe"; it is a Yaegi sandbox flag the IP2Location reader needs, not a security warning about the plugin.

Install [locally](https://traefik.io/blog/using-private-plugins-in-traefik-proxy-2-5/) or from the [Traefik Plugin catalog](https://plugins.traefik.io/plugins).

### From the plugin catalog

```yaml
experimental:
  plugins:
    geoblock:
      moduleName: github.com/david-garcia-garcia/traefik-geoblock
      version: v1.2.5 # latest tag: https://github.com/david-garcia-garcia/traefik-geoblock/releases
      settings:
        useunsafe: true
```

### From a local copy

```yaml
experimental:
  localPlugins:
    geoblock:
      moduleName: github.com/david-garcia-garcia/traefik-geoblock
      settings:
        useunsafe: true
```

Clone the plugin into the Traefik plugins tree:

```dockerfile
RUN mkdir -p /plugins-local/src/github.com/david-garcia-garcia
RUN git clone https://github.com/david-garcia-garcia/traefik-geoblock \
    /plugins-local/src/github.com/david-garcia-garcia/traefik-geoblock \
    --branch v1.2.5 --single-branch
```

### Where the plugin finds its files

With the official Traefik image you normally do not need `TRAEFIK_PLUGIN_GEOBLOCK_PATH`. When it is unset, the plugin looks where Traefik puts it, relative to Traefik's working directory (`/` in the official image): `plugins-local/src/github.com/david-garcia-garcia/traefik-geoblock` (local plugin), then `plugins-storage/sources/*/src/github.com/david-garcia-garcia/traefik-geoblock` (catalog plugin; Traefik unpacks it under `gop-<random>`).

Set `TRAEFIK_PLUGIN_GEOBLOCK_PATH` when the plugin lives elsewhere. It takes the plugin root: an exact directory, or a glob. A set env (glob or exact) does not fall through to the defaults. If several directories match, the most recently modified one is used for every bundled file. The plugin opens `{that dir}/seeds/<filename>` or `{that dir}/<filename>` — it does not walk the tree. `geoblockban.html` is at the plugin root, not under `seeds/`. When the bundled file cannot be found, the error names the directory and the exact paths tried. A source with a `url` then logs one WARN and waits for the download; a source without one fails to start.

```bash
# Only when the plugin is not under Traefik's default plugin paths
# Docker Compose
environment:
  - TRAEFIK_PLUGIN_GEOBLOCK_PATH=/plugins-local/src/github.com/david-garcia-garcia/traefik-geoblock

# Docker run
docker run -e TRAEFIK_PLUGIN_GEOBLOCK_PATH=/plugins-local/src/github.com/david-garcia-garcia/traefik-geoblock traefik:latest
```

## Add a first middleware

This one only adds headers. Nothing is blocked, so it is safe to try on a live route:

```yaml
http:
  middlewares:
    geo:
      plugin:
        geoblock:
          mode: enrich
          requestHeaderEnrich:
            X-Geo-Country: country
            X-Geo-Country-Name: country_name
          databaseAutoUpdateDir: /data/geoblock # a persistent volume
  routers:
    app:
      rule: Host(`app.example.com`)
      service: app
      middlewares:
        - geo
```

To block as well, change the mode and add a list:

```yaml
          mode: enrichandblock
          blockedCountries:
            - RU
            - CN
          defaultAllow: true  # everybody else gets in
          allowPrivate: true  # your own network too
```

> [!WARNING]
> `defaultAllow` and `allowPrivate` are `false` by default. In a mode that blocks, a middleware without them only lets in the countries and CIDRs you list.

## Check it

Your application receives the new headers. To see them without touching it, keep them in the [Traefik access log](enrichment.md#access-logs-and-dashboards).

- The country is `PRIVATE`: the plugin finds the address of your proxy and not the visitor's, or no address at all. Read [Find the real client IP](client-ip.md).
- The country is `XX`: no source knows that public address.
- Every request gets 403: look for the reason with [`logStatusDetailHeader`](decision-reasons.md).

## Try it locally

The `docker-compose.yml` file of this repository starts Traefik with the plugin and several test routes. It needs Docker with Compose:

```bash
git clone https://github.com/david-garcia-garcia/traefik-geoblock
cd traefik-geoblock
docker compose up -d
```

On `/foo`, Germany, France and the United Kingdom are allowed and everything else is blocked. Pretend to come from an address in the United States:

```bash
curl -i -H "X-Real-IP: 8.8.8.8" http://localhost:8000/foo   # 403
```

This file trusts the headers of any client, which is what makes the test work. Do not copy that part (`forwardedHeaders.insecure`) to production.

## Before production

> [!WARNING]
>
> **Do not run Traefik middlewares as Yaegi plugins in production.**
>
> Traefik's plugin system interprets plugins at request time. For production traffic, compile the middleware into the Traefik binary instead: see [traefik-with-plugins](https://github.com/david-garcia-garcia/traefik-with-plugins). Discussion: [Traefik #12213](https://github.com/traefik/traefik/issues/12213).

- The plugin reads the [real client IP](client-ip.md), and a visitor cannot choose it.
- `databaseAutoUpdateDir` is on a [persistent volume](databases.md#which-file-is-used).
- Traefik can reach the [database vendor](databases.md#network-access).
- You have decided what happens when a lookup fails: [`banIfError`](configuration.md#when-a-lookup-fails).
