//go:build race

package js

// reviewRace reports that the race detector is on, which makes everything
// several times slower; latency bounds in the review tests are widened.
const reviewRace = true
