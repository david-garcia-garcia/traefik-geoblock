## 1. Merge

- [x] 1.1 `pkg/dbprovider/combine.go`: `Named.Priority`, `Remote`, `FillKeys`; order, skip and failure rules; tests.

## 2. HTTP source

- [x] 2.1 `pkg/dbwrappers/http.go`: URL template check, request, JSON path and `$body` mapping, value rules; tests.

## 3. Config and wiring

- [x] 3.1 `pkg/geoblock/config.go`: `Priority`, `HTTP.Timeout`, http row validation, no auto-update dir for http; tests.
- [x] 3.2 `pkg/geoblock/plugin.go`: open http rows, pass priority and keys in use, `CheckAll` warning; tests.

## 4. Docs and integration

- [x] 4.1 README: http rows, `priority`, local-lookup statement.
- [x] 4.2 Docker/Pester route for an http row under Traefik.
