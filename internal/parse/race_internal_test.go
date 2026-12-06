//go:build race

package parse

// windowTextCount is how many texts the window test generates: under -race, which runs it about 50 times slower,
// a quarter, so this package does not become the slowest of make test.
const windowTextCount = 100
