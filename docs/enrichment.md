[Documentation](README.md) › Add country, city and ASN

# Add country, city and ASN

Know where each request comes from, in your application and in your logs, without calling a GeoIP service from your code.

Every request that reaches the plugin gets a local GeoIP lookup. The result is written onto the **request** (`requestHeaderEnrich`), not the HTTP response:

- **Traefik access logs** can `keep` those headers so every line is geo-aware — dashboards, SIEM, compliance.
- **Applications** behind Traefik see the same headers (`X-Geo-Country`, city, ASN, …) and can branch on them without calling a GeoIP service.
- Headers are **not** copied onto the response, so browsers and other clients do not see them.

That is the feature most operators want. [Blocking](blocking.md) is optional.

## Configure it

Map each header name you want to a field:

```yaml
http:
  middlewares:
    geo-enrich:
      plugin:
        geoblock:
          mode: enrich
          countryHeader: X-IPCountry
          requestHeaderEnrich:
            X-IPCountry: country
            X-Geo-Country: country
            X-Geo-Country-Name: country_name
            X-Geo-Continent: continent
            X-Geo-Continent-Code: continent_code
            X-Geo-Region: region
            X-Geo-City: city
            X-Geo-Latitude: latitude
            X-Geo-Longitude: longitude
            X-Geo-Isp: isp
            X-Geo-Domain: domain
            X-Geo-Asn: asn
```

Every mapped header is written. A missing field is the string `null`. Country on a private IP is `PRIVATE`. A public IP for which no enabled source returns a country is `XX`, and then every other field is `null` too: a source that only knows the ASN needs another one that knows the country.

Which fields are populated depends on the [database](databases.md) you load (country-only LITE vs city/ISP/ASN packages). Map only the keys your file actually has if you want to avoid `null` columns.

| Header | Source |
| --- | --- |
| `requestHeaderEnrich` | Geo fields on the request |
| `countryHeader` | ISO country (default `X-IPCountry`). Lookup writes it; block reads it |
| `logStatusDetailHeader` | `pass:{reason}` or `block:{reason}` when set; unused in `enrich` / `disabled` |

## Access logs and dashboards

Keep the enrich headers in Traefik JSON access logs and any log pipeline can chart traffic by country, city, ASN, ISP, and allow/block reason. Here is that data in New Relic:

![Request volume, geoblock decisions, traffic by country, and passed vs blocked over time](../assets/dashboard-1.jpg)

![Requests by ISP and ASN](../assets/dashboard-2.jpg)

![Requests by region and city](../assets/dashboard-3.jpg)

![Blocked requests by country and ISP](../assets/dashboard-4.jpg)

```yaml
accessLog:
  filePath: "/var/log/traefik/access.log"
  format: json
  fields:
    headers:
      names:
        X-Geo-Country: keep
        X-Geo-Country-Name: keep
        X-Geo-City: keep
        X-Geo-Region: keep
        X-Geo-Asn: keep
        X-Geo-Isp: keep
        X-Geoblock-Decision: keep
```

`X-Geoblock-Decision` only exists in a mode that blocks, with [`logStatusDetailHeader`](decision-reasons.md) set to that name.
