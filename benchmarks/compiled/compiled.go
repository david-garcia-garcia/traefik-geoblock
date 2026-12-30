// This file is added to pkg/plugins of Traefik by the Dockerfile of this folder.

package plugins

import (
	"context"
	"fmt"
	"net/http"

	geoblock "github.com/david-garcia-garcia/traefik-geoblock"
	"github.com/mitchellh/mapstructure"
	"github.com/rs/zerolog/log"
)

// compiledPlugins creates the plugins that are part of the binary, by the name they have in the configuration.
var compiledPlugins = map[string]func(config map[string]any, middlewareName string) (Constructor, error){
	"geoblock": compile(geoblock.CreateConfig, geoblock.New),
}

// compile decodes the configuration like Traefik does for Yaegi plugins.
func compile[C any](createConfig func() *C, create func(context.Context, http.Handler, *C, string) (http.Handler, error)) func(map[string]any, string) (Constructor, error) {
	return func(config map[string]any, middlewareName string) (Constructor, error) {
		log.Debug().Msg("Creating a compiled plugin")

		cfg := createConfig()
		decoder, err := mapstructure.NewDecoder(&mapstructure.DecoderConfig{
			DecodeHook:       mapstructure.StringToSliceHookFunc(","),
			WeaklyTypedInput: true,
			Result:           cfg,
		})
		if err != nil {
			return nil, fmt.Errorf("creating configuration decoder: %w", err)
		}
		if err := decoder.Decode(config); err != nil {
			return nil, fmt.Errorf("decoding configuration: %w", err)
		}

		return func(ctx context.Context, next http.Handler) (http.Handler, error) {
			return create(ctx, next, cfg, middlewareName)
		}, nil
	}
}
