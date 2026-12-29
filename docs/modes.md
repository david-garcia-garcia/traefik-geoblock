[Documentation](README.md) › Modes

# Modes

One setting, `mode`, says whether a middleware looks up, blocks, or does both. Split them when several routes need different rules.

Set `mode` to choose lookup, block, or both. Empty `mode` is `enrichandblock`. `enrich` and `enrichandblock` open the GeoIP database; `block` does not. `disabled` is pass-through with no database.

| `mode` | Lookup + headers | Allow / block |
| --- | --- | --- |
| `enrich` | yes | no |
| `block` | no | yes (reads `countryHeader`) |
| `enrichandblock` | yes | yes |
| `disabled` | no | no |

## One lookup, many routes

![Animated diagram. A shared enrich middleware looks up the country, and one block middleware per route applies its own list.](../assets/diagrams/modes.svg)

To share one database and token across routes, put `mode: enrich` on a shared middleware and `mode: block` (country lists only) on each route. **Chain enrich before block.** If `block` runs first, `countryHeader` is missing and `banIfError` applies.

> [!WARNING]
> A `block` middleware trusts the `countryHeader` it finds. Without an `enrich` middleware before it, a visitor can send that header and choose their country.

```yaml
http:
  middlewares:
    geo-enrich:
      plugin:
        geoblock:
          mode: enrich
          countryHeader: X-IPCountry
          ipHeaders:
            - x-forwarded-for
            - x-real-ip
          # databaseSources / auto-update live here
    geo-block-us:
      plugin:
        geoblock:
          mode: block
          countryHeader: X-IPCountry
          ipHeaders:
            - x-forwarded-for
            - x-real-ip
          allowedCountries:
            - US
          defaultAllow: false
  routers:
    app:
      rule: Host(`app.example`)
      middlewares:
        - geo-enrich
        - geo-block-us
```

You can also keep a single middleware with `mode: enrichandblock` and the country lists on that same block.
