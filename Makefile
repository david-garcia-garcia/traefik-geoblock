generate:
	go generate
.PHONY: generate

test:
	go test -v -cover .
.PHONY: test

# Packages whose tests pass under Yaegi v0.16.1, the interpreter Traefik runs the plugin in.
# yaegi test needs a GOPATH layout: $GOPATH/src/github.com/david-garcia-garcia/traefik-geoblock.
YAEGI_MODULE := github.com/david-garcia-garcia/traefik-geoblock
YAEGI_PACKAGES := pkg/fileutils pkg/dbutils pkg/logging
# The cache tests: Yaegi encodes and assigns some types differently from compiled Go.
YAEGI_WRAPPER_TESTS := CachedBIN|OpenBIN_Mixed|OpenBIN_CacheOf|CachedHTTP|OpenHTTP|RedisClientConfig

test-yaegi:
	for p in $(YAEGI_PACKAGES); do GO111MODULE=off yaegi test -syscall -v $(YAEGI_MODULE)/$$p || exit 1; done
	GEOBLOCK_TEST_YAEGI_V0=1 GO111MODULE=off yaegi test -syscall -unsafe -v -run '$(YAEGI_WRAPPER_TESTS)' $(YAEGI_MODULE)/pkg/dbwrappers
.PHONY: test-yaegi