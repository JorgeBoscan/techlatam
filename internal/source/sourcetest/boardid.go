package sourcetest

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/source"
)

// AcceptedBoardIDs are ids every fixed-host ATS pattern must accept; RejectedBoardIDs are ids none may: a path
// separator, an escape, userinfo, a dot segment, a space, a host, non-ASCII, an empty or an over-long id.
var (
	AcceptedBoardIDs = []string{"a", "acme", "Acme-Co", "a_b", "0abc", strings.Repeat("a", 100)}
	RejectedBoardIDs = []string{
		"a/b", "a%2Fb", "a@b", "..", ".", "a b", "evil.com/x", "a\\b", "a?x=1", "a#f", "-a", "_a", ".a",
		"café", "аbc", "", strings.Repeat("a", 101), "a\nb",
	}
)

// AssertBoardIDsStayOnHost proves, for one fixed-host adapter, that the id patterns keep a board id inside the
// adapter's one fixed host: every rejected sample fails the site's pattern, and every accepted sample builds an
// endpoint (endpointTemplate is the adapter's own constant) whose host is host, with no userinfo and no port.
func AssertBoardIDsStayOnHost(t *testing.T, site, endpointTemplate, host string) {
	t.Helper()

	re, ok := source.BoardIDPattern(site)
	if !ok {
		t.Fatalf("%s has no board id pattern", site)
	}

	for _, id := range RejectedBoardIDs {
		if re.MatchString(id) {
			t.Errorf("%s: the pattern accepts %q", site, id)
		}
	}

	for _, id := range AcceptedBoardIDs {
		if !re.MatchString(id) {
			t.Errorf("%s: the pattern rejects %q", site, id)
			continue
		}

		assertEndpointHost(t, site, fmt.Sprintf(endpointTemplate, id), id, host)
	}
}

func assertEndpointHost(t *testing.T, site, endpoint, id, host string) {
	t.Helper()

	u, err := url.Parse(endpoint)
	if err != nil || u.Hostname() != host || u.User != nil || u.Port() != "" || u.Scheme != "https" {
		t.Errorf("%s: id %q builds %v (%v), want https on %s alone", site, id, u, err, host)
	}
}
