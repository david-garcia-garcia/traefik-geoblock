package dbwrappers

import "github.com/david-garcia-garcia/traefik-geoblock/pkg/dbsource"

// openReason is why a wrapper published the handle it logs on `BIN opened` / `MMDB opened`.
// One line per published handle: construction and keep-current share the message and differ here.
type openReason string

const (
	// reasonInit is the handle wrapper construction opened from the resolved file.
	reasonInit openReason = "init"
	// reasonSeed is the fallback construction opened because the dated file could not be read.
	reasonSeed openReason = "seed"
	// reasonCopy is the temp copy of the file that was live until now, opened where it was stored.
	reasonCopy openReason = "copy"
)

// updaterReason names a keep-current trigger as an open reason: promote or download.
func updaterReason(trigger dbsource.UpdateTrigger) openReason {
	return openReason(trigger)
}
