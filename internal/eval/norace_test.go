//go:build !race

package main

// raceOn is true when the tests run with -race, which makes the code too slow to time.
const raceOn = false
