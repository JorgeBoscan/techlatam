package usage

import (
	"fmt"
	"regexp"
	"strconv"
)

// dailyCron is the one schedule form the Usage page can show as a time: cron(M H * * ? *), numeric minute and hour.
var dailyCron = regexp.MustCompile(`^cron\((\d{1,2}) (\d{1,2}) \* \* \? \*\)$`)

// SummaryTimeUTC is "HH:MM" (UTC) of a daily EventBridge schedule expression, nil for anything else (a rate, a list, a
// range, a step, a wildcard, an hour or minute out of range, or an empty expression).
func SummaryTimeUTC(expr string) *string {
	m := dailyCron.FindStringSubmatch(expr)
	if m == nil {
		return nil
	}

	minute, _ := strconv.Atoi(m[1]) // two digits at most, by the pattern
	hour, _ := strconv.Atoi(m[2])

	if minute > 59 || hour > 23 {
		return nil
	}

	out := fmt.Sprintf("%02d:%02d", hour, minute)

	return &out
}
