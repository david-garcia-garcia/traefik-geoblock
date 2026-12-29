---
title: Home
hide:
  - navigation
  - toc
---

<div class="hero" markdown>

<img class="hero__logo" src="assets/logo.svg" alt="" width="160" height="160">

<p class="hero__eyebrow">Traefik middleware plugin</p>

# Know where every request comes from

<p class="hero__lead">Traefik Geoblock looks up the client IP in a local GeoIP database and writes the country, city and ASN on the request. Your applications and access logs read them as headers. When you want to, the same lookup allows or blocks by country.</p>

<div class="hero__actions" markdown>
[Get started](quick-start.md){ .md-button .md-button--primary }
[Configuration reference](configuration.md){ .md-button }
</div>

</div>

## See a request go through

![Animated diagram. A request goes through client IP, lookup, headers, skip rules and block rules before the application. A blocked request gets 403.](assets/diagrams/request.svg){ data-diagram=1 }

## What you can do

<div class="grid cards components" markdown>

-   :lucide-map-pin:{ .lg } **Add geography to your requests**

    ---

    Country, region, city, coordinates, provider and ASN, as request headers with the names you choose.

    - Your application reads a header instead of calling a GeoIP service.
    - The visitor never sees them.
    - Works without blocking anybody.

    <p class="component__setting">Set with <code>requestHeaderEnrich</code></p>

    [:lucide-arrow-right: Add country, city and ASN](enrichment.md)

-   :lucide-shield-ban:{ .lg } **Allow or block**

    ---

    By country, by address range, or both.

    - Allow a partner's range inside a blocked country.
    - Leave out health checks, methods or paths.
    - Your own ban page.

    <p class="component__setting">Set with <code>allowedCountries</code> and <code>blockedCountries</code></p>

    [:lucide-arrow-right: Allow or block](blocking.md)

-   :lucide-database:{ .lg } **Use the data you prefer**

    ---

    <p class="pills"><span>IP2Location</span><span>IPinfo</span><span>MaxMind</span><span>HTTP services</span></p>

    - A free country database is included: no account needed.
    - New versions are downloaded and swapped in without a restart.
    - Combine several sources by priority.

    <p class="component__setting">Set with <code>databaseSources</code></p>

    [:lucide-arrow-right: Databases](databases.md)

-   :lucide-route:{ .lg } **Read the right address**

    ---

    Behind a load balancer or a CDN, evaluate the visitor and not the proxy.

    - Skip the proxies you trust.
    - A forged `X-Forwarded-For` does not choose the country.
    - Several headers, in the order you set.

    <p class="component__setting">Set with <code>ipHeaderStrategy</code></p>

    [:lucide-arrow-right: Find the real client IP](client-ip.md)

</div>

## Traffic by country, from your access log

<p class="section-lead">Keep the headers in the Traefik access log and any log tool can chart them. This is New Relic.</p>

[![Request volume, geoblock decisions, traffic by country, and passed vs blocked over time](assets/dashboard-1.jpg)](enrichment.md#access-logs-and-dashboards)

## Where to go next

<div class="grid cards next" markdown>

-   :lucide-rocket:{ .lg } **[Quick start](quick-start.md)**

    Install the plugin and add a first middleware.

-   :lucide-waypoints:{ .lg } **[How it works](how-it-works.md)**

    What happens to a request, step by step.

-   :lucide-split:{ .lg } **[Modes](modes.md)**

    One lookup for many routes, each with its own rules.

-   :lucide-sliders-horizontal:{ .lg } **[Configuration](configuration.md)**

    Every setting and its default.

</div>
