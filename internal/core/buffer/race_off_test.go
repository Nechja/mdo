//go:build !race

package buffer

import "time"

const raceTimeoutScale = time.Second
