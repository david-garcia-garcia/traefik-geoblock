"""Fill the nginx docroot: committed seeds, the zipped lite BIN, and fake lookup answers."""

from __future__ import annotations

import json
import shutil
import zipfile
from pathlib import Path

SEEDS = Path("/seeds")
DOCROOT = Path("/www")
LITE_BIN = "IP2LOCATION-LITE-DB1.IPV6.BIN"
# Answers of the fake lookup service behind /httpsource. Other IPs are a 404.
GEO_ANSWERS = {
    "8.8.8.8": {"country": "nz", "city": "Wellington"},
}
# A German address, so the fallback to the local BIN is visible.
REDIRECT_IP = "85.214.132.117"


def main() -> None:
    DOCROOT.mkdir(parents=True, exist_ok=True)
    for item in SEEDS.iterdir():
        if item.is_file():
            shutil.copy2(item, DOCROOT / item.name)
    lite = SEEDS / LITE_BIN
    if not lite.is_file():
        raise SystemExit(f"missing {lite}")
    with zipfile.ZipFile(DOCROOT / f"{LITE_BIN}.ZIP", "w", zipfile.ZIP_STORED) as archive:
        archive.write(lite, LITE_BIN)
    geo = DOCROOT / "geo"
    geo.mkdir(exist_ok=True)
    for ip, answer in GEO_ANSWERS.items():
        (geo / f"{ip}.json").write_text(json.dumps(answer), encoding="utf-8")
    # nginx answers a directory without its trailing slash with a redirect.
    (geo / f"{REDIRECT_IP}.json").mkdir(exist_ok=True)


if __name__ == "__main__":
    main()
