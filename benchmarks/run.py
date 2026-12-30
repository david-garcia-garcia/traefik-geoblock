"""Measure what the plugin costs in a real Traefik, with and without the lookup cache of a BIN.

One Traefik has the plugin compiled in it, and the other loads it with Yaegi v2. Each scenario is a
route to the same service: without middlewares, reading the BIN in each request, or with cacheMaxEntries.
Every round measures all of them in a random order, so that what else the machine does affects them alike.

Usage, with Docker running and nothing else busy in the machine:

    python benchmarks/run.py            # measure, 10 to 15 minutes, and write the documentation
    python benchmarks/run.py --quick    # check that everything works; the numbers are not reliable
    python benchmarks/run.py --report   # write the documentation again from results.json

The paid DB8 is measured only when testdata/IP2LOCATION-DB8.BIN exists.
Set TRAEFIK_CPUS, SERVICE_CPUS and CLIENT_CPUS to choose the processors of each part.
"""

from __future__ import annotations

import json
import os
import platform
import random
import re
import subprocess
import sys
import time
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
from statistics import median

HERE = Path(__file__).resolve().parent
DYNAMIC = HERE / "middlewares.yml"
RESULTS = HERE / "results.json"
PAGE = HERE.parent / "docs" / "benchmarks.md"
CACHE = 100_000
# Container: what its log says only when it runs the plugin in that way
ENGINES = {"compiled": "Creating a compiled plugin", "yaegi-v2": "Loading plugin with Yaegi v2"}
# File: its fields and the headers that the route adds
DATABASES = {
    "lite": ("ip2location_lite", ["country"]),
    "db8": ("ip2location_db8", ["country", "region", "city", "latitude", "longitude", "isp", "domain"]),
}
if not (HERE.parent / "testdata" / "IP2LOCATION-DB8.BIN").exists():
    del DATABASES["db8"]
# Clients of the requests, and how many requests fill the cache with them
WORKLOADS = {"few": 100_000, "many": 600_000, "new": 0}
NONE = ("none", None, "few", False)
SCENARIOS = [NONE] + [
    (f"{database}-{workload}-{'cached' if cached else 'direct'}", database, workload, cached)
    for database in DATABASES for workload in WORKLOADS for cached in (False, True)
]


def docker(*args: str, env: dict | None = None) -> str:
    result = subprocess.run(["docker", *args], cwd=HERE, env=os.environ | (env or {}),
                            capture_output=True, text=True, encoding="utf-8")
    if result.returncode:
        sys.exit(f"docker {' '.join(args)}\n{result.stdout}{result.stderr}")
    return result.stdout + result.stderr if args[1] == "logs" else result.stdout


def compose(*args: str, env: dict | None = None) -> str:
    return docker("compose", *args, env=env)


def geoblock(scenario: tuple) -> dict:
    name, database, _, cached = scenario
    fields, keys = DATABASES[database]
    # A source key for each route, so that each one has its own cache
    source = {"databaseType": "bin", "path": f"/data/{database}.bin", "fieldsPreconfigured": fields}
    if cached:
        source["cacheMaxEntries"] = CACHE
    return {"plugin": {"geoblock": {
        "mode": "enrichandblock", "defaultAllow": True, "logLevel": "error", "ipHeaders": ["X-Client-Ip"],
        "requestHeaderEnrich": {f"X-Geo-{key.capitalize()}": key for key in keys},
        "databaseSources": {"default_ip2location": {"enabled": False}, name: source},
    }}}


def write_dynamic_configuration() -> None:
    """JSON is YAML too, so Traefik reads it."""
    routers = {s[0]: {"rule": f"PathPrefix(`/{s[0]}/`)", "service": "service"} for s in SCENARIOS}
    middlewares = {s[0]: geoblock(s) for s in SCENARIOS if s[1]}
    for name in middlewares:
        routers[name]["middlewares"] = [name]
    services = {"service": {"loadBalancer": {"servers": [{"url": "http://service"}]}}}
    DYNAMIC.write_text(json.dumps({"http": {"routers": routers, "middlewares": middlewares, "services": services}}, indent=1))


def fetch(engine: str, scenario: tuple) -> str:
    return compose("exec", "-T", "service", "sh", "-c",
                   f"curl -s -m 5 -w ' %{{http_code}}' -H 'X-Client-Ip: 8.8.8.8' http://{engine}/{scenario[0]}/ || true")


def wait() -> None:
    for engine in ENGINES:
        for _ in range(120):
            if fetch(engine, SCENARIOS[-1]).endswith(" 200"):
                break
            time.sleep(0.5)
        else:
            sys.exit(f"{engine} does not answer:\n{compose('logs', '--tail', '20', engine)}")


def start() -> None:
    write_dynamic_configuration()
    # The log of Traefik says how it runs the plugin, only with the DEBUG level, which would slow it down
    compose("up", "-d", "--build", env={"LOG_LEVEL": "DEBUG"})
    wait()
    for engine in ENGINES:
        log = compose("logs", engine)
        for other, message in ENGINES.items():
            if (message in log) != (other == engine):
                sys.exit(f"{engine} does not run the plugin as it should")
    compose("up", "-d")
    wait()
    for engine in ENGINES:
        for scenario in SCENARIOS:
            # Twice: the second answer of a cached route comes from memory
            for _ in range(2):
                body = fetch(engine, scenario)
                country = "US" if scenario[1] else ""
                if f"country={country} " not in body or (scenario[1] == "db8") != bool(re.search(r"city=\w", body)):
                    sys.exit(f"{engine}, {scenario[0]}: {body}")
        if errors := compose("logs", engine).strip():
            sys.exit(errors)


def cpu_seconds(engine: str) -> float:
    """Processor time of the Traefik container since it started."""
    return int(re.search(r"usage_usec (\d+)", compose("exec", "-T", engine, "cat", "/sys/fs/cgroup/cpu.stat"))[1]) / 1e6


def load(engine: str, scenario: tuple, *options: str) -> dict:
    result = json.loads(compose("exec", "-T", "client", "client", "-workload", scenario[2],
                                "-url", f"http://{engine}/{scenario[0]}/", *options))
    if result["failed"]:
        sys.exit(f"{engine}, {scenario[0]}: {result}")
    return result


def measure(engine: str, scenario: tuple, seconds: float) -> dict:
    before = cpu_seconds(engine)
    result = load(engine, scenario, "-z", f"{seconds}s")
    return {"cpu_us": (cpu_seconds(engine) - before) / result["requests"] * 1e6, "rps": result["requests"] / result["seconds"]}


def warm(engine: str) -> None:
    for scenario in SCENARIOS:
        load(engine, scenario, "-z", "0.5s")
        if scenario[3] and WORKLOADS[scenario[2]]:
            load(engine, scenario, "-n", str(WORKLOADS[scenario[2]]))


def run(rounds: int, seconds: float) -> dict:
    start()
    cpu = compose("exec", "-T", "service", "sh", "-c", "grep -m1 'model name' /proc/cpuinfo || uname -m")
    traefik = compose("exec", "-T", "yaegi-v2", "traefik", "version")
    hits = {w: float(compose("exec", "-T", "client", "client", "-hit-rate", "-workload", w)) for w in WORKLOADS}
    print("Every route does what it should. Filling the caches", flush=True)
    with ThreadPoolExecutor() as pool:
        list(pool.map(warm, ENGINES))
    print("Measuring", flush=True)
    jobs = [(engine, scenario) for engine in ENGINES for scenario in SCENARIOS]
    samples: dict = {engine: {scenario[0]: [] for scenario in SCENARIOS} for engine in ENGINES}
    for n in range(rounds):
        random.shuffle(jobs)
        for engine, scenario in jobs:
            samples[engine][scenario[0]].append(measure(engine, scenario, seconds))
        print(f"Round {n + 1} of {rounds}", flush=True)
        results = {
            "date": time.strftime("%Y-%m-%d"), "rounds": n + 1, "seconds": seconds,
            "cpu": cpu.split(":")[-1].strip(), "system": f"Docker on {platform.system()}",
            "traefik": re.search(r"Version:\s+(\S+)", traefik)[1], "go": re.search(r"Go version:\s+go(\S+)", traefik)[1],
            "hits": hits, "samples": samples,
        }
        if rounds > 1:  # each round, so that a stopped measurement is not lost
            RESULTS.write_text(json.dumps(results, indent=1) + "\n", encoding="utf-8", newline="\n")
    return results


# Report

WORKLOAD_NAMES = {"few": "10,000 clients", "many": "1,000,000 clients, some much more active", "new": "A new client in each request"}


def values(results: dict, engine: str, name: str, field: str) -> list[float]:
    return [sample[field] for sample in results["samples"][engine][name]]


def number(value: float) -> str:
    return f"{value:.1f}" if abs(value) < 9.95 else f"{value:,.0f}"


def signed(value: float) -> str:
    return f"{round(value):+d}" if round(value) else "0"


def table(results: dict, engine: str, database: str) -> list[str]:
    lines = ["| Clients | From the cache | Without cache | With cache | Difference | Requests per second |",
             "| --- | ---: | ---: | ---: | ---: | ---: |"]
    for workload, name in WORKLOAD_NAMES.items():
        direct, cached = (f"{database}-{workload}-{kind}" for kind in ("direct", "cached"))
        a, b = (values(results, engine, n, "cpu_us") for n in (direct, cached))
        # In each round, so that a slower moment of the machine affects both
        change = [y - x for x, y in zip(a, b)]
        rps = [median(values(results, engine, n, "rps")) for n in (direct, cached)]
        lines.append(f"| {name} | {results['hits'][workload]:.0%} | {number(median(a))} µs | {number(median(b))} µs "
                     f"| **{signed(median(change))} µs** ({signed(min(change))} to {signed(max(change))}) | {rps[0]:,.0f} → {rps[1]:,.0f} |")
    return lines


def report(results: dict) -> None:
    databases = {name.split("-")[0] for name in results["samples"]["compiled"]} - {"none"}
    blocks = {f"{engine} {database}": table(results, engine, database) for engine in ENGINES for database in sorted(databases)}
    base = {engine: number(median(values(results, engine, "none", "cpu_us"))) for engine in ENGINES}
    blocks["environment"] = [
        f"Measured on {results['date']} with Traefik {results['traefik']} (Go {results['go']}), {results['system']}, "
        f"{results['cpu']}, two processors for Traefik: {results['rounds']} rounds, {results['seconds']:g} seconds for each measurement. "
        f"A request without the plugin takes {base['compiled']} µs in the Traefik with the plugin compiled in it, and {base['yaegi-v2']} µs in the other."]
    text = PAGE.read_text(encoding="utf-8")
    for name, lines in blocks.items():
        text, count = re.subn(rf"(<!-- results: {re.escape(name)} -->\n).*?(\n<!-- end -->)",
                              lambda m: m[1] + "\n" + "\n".join(lines) + "\n" + m[2], text, flags=re.S)
        if count != 1:
            sys.exit(f"{PAGE} has no place for the results of {name}")
    PAGE.write_text(text, encoding="utf-8", newline="\n")


def main() -> None:
    # The tables have arrows, which a redirected output on Windows cannot encode by default
    sys.stdout.reconfigure(encoding="utf-8")
    options = sys.argv[1:]
    if options == ["--report"]:
        report(json.loads(RESULTS.read_text(encoding="utf-8")))
        return
    if options not in ([], ["--quick"]):
        sys.exit(__doc__)
    try:
        results = run(*((1, 1) if options else (9, 1.5)))
    finally:
        compose("down", "-v")
        DYNAMIC.unlink(missing_ok=True)
    if options:
        for engine in ENGINES:
            print(engine, median(values(results, engine, "none", "cpu_us")))
            for database in DATABASES:
                print(database, *table(results, engine, database), sep="\n")
        return
    report(results)


if __name__ == "__main__":
    main()
