# Source (issueHost: local)

Chat ask: "review this commit from a fork, i believe it makes sense to support it. please grab the basic concept/purpose and use opd-workflow to propose a PR https://github.com/YojanaSolutionsInc/traefik-geoblock/commit/df6d09081907d15c9e1c8698726d6652589ab531. You are NOT to copy the code, only understand. The final solution will be similar only if that is the best solution to the problem."

Fork commit purpose (read, not copied): add `latitude` / `longitude` as `requestHeaderEnrich` Record keys, filled from MaxMind City/Enterprise and IPinfo Core/Plus MMDB coordinates and from IP2Location BIN coordinates; document the keys.
