//go:build !race

package parse

// windowTextCount is how many texts the window test generates (a quarter under -race: race_internal_test.go).
const windowTextCount = 400
