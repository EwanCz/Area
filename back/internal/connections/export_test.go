package connections

import "time"

// SetRefreshTimeout spares a test the real wait for a provider that hangs.
func (t *Tokens) SetRefreshTimeout(d time.Duration) { t.refreshTimeout = d }
