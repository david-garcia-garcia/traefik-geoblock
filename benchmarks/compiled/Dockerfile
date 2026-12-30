# Traefik with this plugin compiled in it, in the same way as
# https://github.com/david-garcia-garcia/traefik-with-plugins, but with the code of this folder.
# The build context is the root of the repository.
FROM golang:1.27.5-alpine AS build
RUN apk add --no-cache git
RUN git clone -q --depth 1 --branch v3.8.3 https://github.com/traefik/traefik.git /traefik
WORKDIR /traefik

COPY go.mod go.sum *.go /geoblock/
COPY pkg /geoblock/pkg
COPY benchmarks/compiled/compiled.go pkg/plugins/

# Builder.Build looks for a compiled plugin first. The dashboard is not built, and needs a file to embed.
RUN set -eux; \
    sed -i '/^func (b Builder) Build(/a\	if compiled, ok := compiledPlugins[pName]; ok {\n\t\treturn compiled(config, middlewareName)\n\t}\n' pkg/plugins/builder.go; \
    grep -q 'compiledPlugins\[pName\]' pkg/plugins/builder.go; \
    mkdir -p webui/static; touch webui/static/index.html; \
    go mod edit \
      -require=github.com/david-garcia-garcia/traefik-geoblock@v0.0.0 -replace=github.com/david-garcia-garcia/traefik-geoblock=/geoblock

RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -mod=mod -ldflags "-s -w -X github.com/traefik/traefik/v3/pkg/version.Version=3.8.3" -o /bin/traefik ./cmd/traefik

FROM alpine:3.25
COPY --from=build /bin/traefik /usr/local/bin/traefik
ENTRYPOINT ["traefik"]
