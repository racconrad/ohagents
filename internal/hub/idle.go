package hub

import "time"

// defaultIdleTimeout is how long a CLI may print nothing before the run is killed. Reasoning models
// can think silently for several minutes, so this stays well above that and below the 15 minute total limit.
const defaultIdleTimeout = 8 * time.Minute
