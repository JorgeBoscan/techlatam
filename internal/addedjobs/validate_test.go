package addedjobs

import (
	"errors"
	"strings"
	"testing"
)

func okInput() Input {
	return Input{URL: "https://www.Example.com/jobs/42?ref=x", Company: "Acme", Title: "Backend Engineer"}
}

// The accepted link: a public https name. The paired refusals below use the same fixture with one thing changed.
func TestValidate_AcceptsAPublicHTTPSLink(t *testing.T) {
	got, domain, err := validate(okInput())
	if err != nil {
		t.Fatalf("validate = %v, want ok", err)
	}

	if domain != "example.com" {
		t.Errorf("domain = %q, want example.com (lowercase, no www.)", domain)
	}

	if got.URL != "https://www.Example.com/jobs/42?ref=x" {
		t.Errorf("url = %q, want it kept as typed", got.URL)
	}
}

func TestValidate_Link(t *testing.T) {
	cases := map[string]struct{ url, code string }{
		"empty":            {"", CodeRequired},
		"blank":            {"   ", CodeRequired},
		"http":             {"http://example.com/a", CodeInvalidURL},
		"no scheme":        {"example.com/a", CodeInvalidURL},
		"ftp":              {"ftp://example.com/a", CodeInvalidURL},
		"credentials":      {"https://user:pw@example.com/a", CodeInvalidURL},
		"user only":        {"https://user@example.com/a", CodeInvalidURL},
		"port":             {"https://example.com:8443/a", CodeInvalidURL},
		"ipv4":             {"https://93.184.216.34/a", CodeInvalidURL},
		"ipv6":             {"https://[2606:2800:220:1::1]/a", CodeInvalidURL},
		"loopback ip":      {"https://127.0.0.1/a", CodeInvalidURL},
		"short ipv4":       {"https://127.1/a", CodeInvalidURL},
		"hex ipv4":         {"https://0x7f.0.0.1/a", CodeInvalidURL},
		"hex label":        {"https://example.0xff/a", CodeInvalidURL},
		"decimal ipv4":     {"https://2130706433/a", CodeInvalidURL},
		"numeric last":     {"https://example.123/a", CodeInvalidURL},
		"localhost":        {"https://localhost/a", CodeInvalidURL},
		"dot localhost":    {"https://app.localhost/a", CodeInvalidURL},
		"local":            {"https://printer.local/a", CodeInvalidURL},
		"internal":         {"https://db.internal/a", CodeInvalidURL},
		"lan":              {"https://nas.lan/a", CodeInvalidURL},
		"home.arpa":        {"https://router.home.arpa/a", CodeInvalidURL},
		"single label":     {"https://intranet/a", CodeInvalidURL},
		"empty label":      {"https://a..example.com/a", CodeInvalidURL},
		"leading dot":      {"https://.example.com/a", CodeInvalidURL},
		"no host":          {"https:///a", CodeInvalidURL},
		"too long":         {"https://example.com/" + strings.Repeat("a", 2000), CodeTooLong},
		"space inside":     {"https://exa mple.com/a", CodeInvalidURL},
		"opaque":           {"https:example.com", CodeInvalidURL},
		"javascript":       {"javascript:alert(1)", CodeInvalidURL},
		"uppercase scheme": {"HTTPS://example.com/a", ""}, // url.Parse lowercases the scheme: accepted
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			in := okInput()
			in.URL = tc.url
			_, _, err := validate(in)

			if tc.code == "" {
				if err != nil {
					t.Fatalf("validate(%q) = %v, want ok", tc.url, err)
				}

				return
			}

			assertInvalid(t, err, "url", tc.code)
		})
	}
}

func TestValidate_LinkEdgeCases(t *testing.T) {
	for _, tc := range []struct{ url, domain string }{
		{"https://example.com:443/a", "example.com"},
		{"https://Example.COM./a", "example.com"},
		{"https://www.example.co.uk", "example.co.uk"},
		{"  https://jobs.example.com/x  ", "jobs.example.com"},
	} {
		in := okInput()
		in.URL = tc.url

		_, domain, err := validate(in)
		if err != nil || domain != tc.domain {
			t.Errorf("validate(%q) = %q, %v; want domain %q", tc.url, domain, err, tc.domain)
		}
	}

	in := okInput()
	in.URL = "https://example.com/" + strings.Repeat("a", 2000-len("https://example.com/"))

	if _, _, err := validate(in); err != nil {
		t.Errorf("a link of exactly 2000 characters = %v, want ok", err)
	}
}

func TestValidate_Text(t *testing.T) {
	cases := map[string]struct {
		mutate func(*Input)
		field  string
		code   string
	}{
		"company empty":    {func(in *Input) { in.Company = "" }, "company", CodeRequired},
		"company blank":    {func(in *Input) { in.Company = " \t\n" }, "company", CodeRequired},
		"company controls": {func(in *Input) { in.Company = "\x00\x01" }, "company", CodeRequired},
		"title empty":      {func(in *Input) { in.Title = "" }, "title", CodeRequired},
		"company long":     {func(in *Input) { in.Company = strings.Repeat("é", 201) }, "company", CodeTooLong},
		"title long":       {func(in *Input) { in.Title = strings.Repeat("a", 201) }, "title", CodeTooLong},
		"location long":    {func(in *Input) { in.Location = strings.Repeat("a", 201) }, "location", CodeTooLong},
		"salary long":      {func(in *Input) { in.Salary = strings.Repeat("a", 201) }, "salary", CodeTooLong},
		"notes long":       {func(in *Input) { in.Notes = strings.Repeat("a", 2001) }, "notes", CodeTooLong},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			in := okInput()
			tc.mutate(&in)
			_, _, err := validate(in)
			assertInvalid(t, err, tc.field, tc.code)
		})
	}
}

func TestValidate_TextAtTheLimitsIsKeptWhole(t *testing.T) {
	in := okInput()
	in.Company, in.Title = strings.Repeat("é", 200), strings.Repeat("t", 200)
	in.Location, in.Salary, in.Notes = strings.Repeat("l", 200), strings.Repeat("s", 200), strings.Repeat("n", 2000)

	got, _, err := validate(in)
	if err != nil || got.Company != in.Company || got.Title != in.Title || got.Location != in.Location ||
		got.Salary != in.Salary || got.Notes != in.Notes {
		t.Fatalf("validate at the limits = %v; every field must be kept whole", err)
	}
}

func TestValidate_StripsControlCharacters(t *testing.T) {
	in := okInput()
	in.Company = "  Ac\x00me  "
	in.Notes = "line one\nline two\ttabbed\x07"

	got, _, err := validate(in)
	if err != nil {
		t.Fatal(err)
	}

	if got.Company != "Acme" {
		t.Errorf("company = %q, want Acme (controls removed, trimmed)", got.Company)
	}

	if got.Notes != "line one line two tabbed" {
		t.Errorf("notes = %q, want line breaks and tabs as spaces and other controls gone", got.Notes)
	}
}

// The error names the field and the code and never carries the value.
func TestValidate_ErrorNeverEchoesTheValue(t *testing.T) {
	in := okInput()
	in.URL = "http://secret.example.com/token=abc"

	_, _, err := validate(in)
	if err == nil || strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "token") {
		t.Fatalf("error = %v, want one without the value", err)
	}
}

func assertInvalid(t *testing.T, err error, field, code string) {
	t.Helper()

	var invalid *InvalidError
	if !errors.As(err, &invalid) || invalid.Field != field || invalid.Code != code {
		t.Fatalf("error = %v, want InvalidError{%s, %s}", err, field, code)
	}
}
