package deploy_test

import (
	"path/filepath"
	"strings"
	"testing"
)

func runAddresses(t testing.TB, args ...string) result {
	t.Helper()
	return runBash(t, "", nil, filepath.Join(repoRoot(t), "scripts/deploy/addresses.sh"), args...)
}

func TestAddressesFromTheAPIHostname(t *testing.T) {
	cases := []struct{ host, site string }{
		{"api.example.test", "example.test"},
		{"api.dev.example.test", "dev.example.test"},
		{"api.localhost", "localhost"},
		// Only the leading api. goes: an api. further in belongs to the name.
		{"api.api.example.test", "api.example.test"},
		{"api.example.api.test", "example.api.test"},
		{"api.a-b.example.test", "a-b.example.test"},
		{"api.EXAMPLE.test", "EXAMPLE.test"},
	}
	for _, c := range cases {
		t.Run(c.host, func(t *testing.T) {
			r := runAddresses(t, c.host)
			mustPass(t, r)
			want := "NEXT_PUBLIC_API_BASE_URL=https://" + c.host + "\n" +
				"NEXT_PUBLIC_SITE_URL=https://" + c.site + "\n" +
				"NEXT_PUBLIC_MCP_URL=https://mcp." + c.site + "/mcp\n"
			if r.Out != want {
				t.Errorf("printed\n%s\nwant\n%s", r.Out, want)
			}
		})
	}
}

// An empty variable is the commonest mistake, so it gets its own message.
func TestAddressesSaysWhenTheHostnameIsEmpty(t *testing.T) {
	mustFail(t, runAddresses(t, ""), "is empty")
}

func TestAddressesRefusesAnythingButAPlainHostname(t *testing.T) {
	bad := map[string]string{
		"empty":                   "",
		"no api prefix":           "example.test",
		"api in the middle":       "foo.api.example.test",
		"api without a dot":       "apiexample.test",
		"only the prefix":         "api.",
		"capital prefix":          "API.example.test",
		"scheme":                  "https://api.example.test",
		"scheme without slashes":  "https:api.example.test",
		"path":                    "api.example.test/x",
		"trailing slash":          "api.example.test/",
		"port":                    "api.example.test:443",
		"space inside":            "api.example .test",
		"trailing space":          "api.example.test ",
		"leading space":           " api.example.test",
		"newline then a variable": "api.example.test\nEVIL=1",
		"carriage return":         "api.example.test\r",
		"empty label":             "api..example.test",
		"trailing dot":            "api.example.test.",
		"label starts with -":     "api.-example.test",
		"label ends with -":       "api.example-.test",
		"query":                   "api.example.test?x=1",
		"user info":               "user@api.example.test",
		"underscore":              "api.exa_mple.test",
		"star":                    "api.*.test",
	}
	for name, host := range bad {
		t.Run(name, func(t *testing.T) {
			r := runAddresses(t, host)
			mustFail(t, r, "addresses.sh:")
			if r.Out != "" {
				t.Errorf("a refused hostname still printed: %q", r.Out)
			}
			if strings.Contains(r.Err, "EVIL") {
				t.Errorf("the message repeats the value: %q", r.Err)
			}
		})
	}
	for name, args := range map[string][]string{"no argument": nil, "two arguments": {"api.example.test", "x"}} {
		t.Run(name, func(t *testing.T) {
			r := runAddresses(t, args...)
			mustFail(t, r, "usage")
			if r.Out != "" {
				t.Errorf("printed %q", r.Out)
			}
		})
	}
}
