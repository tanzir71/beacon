package bundle

import "github.com/tanzir71/beacon/internal/i18n"

var (
	// ErrJobUnavailable means the owning application cannot admit offline work.
	ErrJobUnavailable = i18n.Errorf("bundle.jobUnavailable")
	// ErrJobBusy means the previous worker or result read has not joined.
	ErrJobBusy = i18n.Errorf("bundle.jobBusy")
	// ErrJobNotFound refuses unknown, replaced or unavailable results.
	ErrJobNotFound = i18n.Errorf("bundle.jobNotFound")
	// ErrJobSelection requires an explicit nonempty export selection.
	ErrJobSelection = i18n.Errorf("bundle.jobSelection")
	// ErrJobArchivePath requires an absolute bounded local input path.
	ErrJobArchivePath = i18n.Errorf("bundle.jobArchivePath")
	// ErrJobDestination refuses output inside site sources or managed state.
	ErrJobDestination = i18n.Errorf("bundle.jobDestination")
	// ErrJobChunkRange refuses an invalid, oversized or out-of-order upload.
	ErrJobChunkRange = i18n.Errorf("bundle.jobChunkRange")
)
