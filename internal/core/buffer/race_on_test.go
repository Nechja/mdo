//go:build race

package buffer

import "time"

const raceTimeoutScale = 5 * time.Second
