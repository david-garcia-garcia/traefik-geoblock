[README](../README.md) › [Documentation](README.md) › Benchmarks

# Benchmarks

What a lookup in an IP2Location BIN costs, reading the file in each request or with a [lookup cache](databases.md#lookup-cache) of 100,000 entries. It is measured in a real Traefik with the plugin compiled in its binary, like [traefik-with-plugins](https://github.com/david-garcia-garcia/traefik-with-plugins), and with Yaegi v2.

- **Compiled, you do not need the cache.** A lookup takes 1 to 4 µs of a request of about 50 µs. The difference with the cache is as small as the noise of the measurement.
- **With Yaegi v2, the cache helps when clients come back.** It saves about 40 to 120 µs per request, a quarter to a half of the processor time.
- **It never helps with clients that do not come back.** Each lookup then reads the file and also writes the cache.
- **Compiling the plugin saves more than the cache.** Compiled without cache takes less time than Yaegi v2 with it, in every row.

The databases are the bundled LITE DB1 (12 MB, only the country) and the paid DB8 (462 MB, with seven fields written to headers).

## The lookup alone

In compiled Go, without Traefik or HTTP:

| | LITE | DB8 |
| --- | ---: | ---: |
| Read the BIN | 1.1 µs | 3.6 µs |
| Found in the cache | 0.05 µs | 0.06 µs |
| Not found: read the BIN and keep it | 1.3 µs | 4.0 µs |
| Memory of 100,000 entries | 34 MB | 42 MB |

The file was already in the memory of the system. A read that has to go to a slow disk takes much longer, and was not measured.

## In Traefik

The tables show the processor time that the whole Traefik uses for each request. **Difference** is the median of the rounds, with the lowest and the highest between brackets: when they go from negative to positive, the difference is too small to measure here.

### Compiled in Traefik

LITE:

<!-- results: compiled lite -->

| Clients | From the cache | Without cache | With cache | Difference | Requests per second |
| --- | ---: | ---: | ---: | ---: | ---: |
| 10,000 clients | 100% | 49 µs | 46 µs | **-3 µs** (-13 to +3) | 41,054 → 42,373 |
| 1,000,000 clients, some much more active | 84% | 48 µs | 47 µs | **0 µs** (-3 to +4) | 41,439 → 41,756 |
| A new client in each request | 0% | 49 µs | 51 µs | **+3 µs** (-5 to +11) | 40,508 → 39,434 |

<!-- end -->

DB8:

<!-- results: compiled db8 -->

| Clients | From the cache | Without cache | With cache | Difference | Requests per second |
| --- | ---: | ---: | ---: | ---: | ---: |
| 10,000 clients | 100% | 59 µs | 51 µs | **-6 µs** (-21 to +1) | 33,523 → 38,071 |
| 1,000,000 clients, some much more active | 84% | 58 µs | 53 µs | **-4 µs** (-11 to +4) | 34,189 → 36,901 |
| A new client in each request | 0% | 60 µs | 62 µs | **+2 µs** (-5 to +13) | 32,068 → 31,880 |

<!-- end -->

### Yaegi v2

LITE:

<!-- results: yaegi-v2 lite -->

| Clients | From the cache | Without cache | With cache | Difference | Requests per second |
| --- | ---: | ---: | ---: | ---: | ---: |
| 10,000 clients | 100% | 170 µs | 104 µs | **-68 µs** (-128 to -32) | 12,190 → 19,735 |
| 1,000,000 clients, some much more active | 84% | 161 µs | 122 µs | **-38 µs** (-52 to +4) | 12,642 → 17,462 |
| A new client in each request | 0% | 161 µs | 188 µs | **+25 µs** (+1 to +46) | 12,904 → 11,075 |

<!-- end -->

DB8:

<!-- results: yaegi-v2 db8 -->

| Clients | From the cache | Without cache | With cache | Difference | Requests per second |
| --- | ---: | ---: | ---: | ---: | ---: |
| 10,000 clients | 100% | 242 µs | 123 µs | **-120 µs** (-252 to -71) | 8,939 → 16,515 |
| 1,000,000 clients, some much more active | 84% | 252 µs | 146 µs | **-105 µs** (-176 to -36) | 9,086 → 14,408 |
| A new client in each request | 0% | 253 µs | 261 µs | **+14 µs** (-30 to +93) | 8,822 → 7,630 |

<!-- end -->

## How it is measured

<!-- results: environment -->

Measured on 2026-12-29 with Traefik 3.8.3 (Go 1.27.5), Docker on Windows, Intel(R) Core(TM) Ultra 7 265K, two processors for Traefik: 9 rounds, 1.5 seconds for each measurement. A request without the plugin takes 40 µs in the Traefik with the plugin compiled in it, and 55 µs in the other.

<!-- end -->

- Traefik, the service (nginx) and the client run in containers of the same machine, each with its own processors. The two Traefik differ only in how they run the plugin, and their logs confirm it.
- Each request has the IP of another client: one of 10,000 with the same probability, one of 1,000,000 with a Zipf distribution (exponent 1.05), or one never seen before. **From the cache** is what a simulation of that traffic gives for a cache of 100,000 entries.
- Each route has its own cache, filled before measuring. Every round measures all the routes, in a random order.
- The BIN is in a Docker volume and opened in place.

> [!NOTE]
> Your numbers will be different. What decides is how many of your clients come back, and that is not known here.

## Run it yourself

With Docker and Python, from the repository root. It takes 10 to 15 minutes, and a few more the first time to compile Traefik, and it writes the results in this page. Without the paid file in `testdata/IP2LOCATION-DB8.BIN` it measures only LITE.

```bash
python benchmarks/run.py
go test ./pkg/dbwrappers -run '^$' -bench BIN_
```

Every sample of the tables is in [`benchmarks/results.json`](../benchmarks/results.json).
