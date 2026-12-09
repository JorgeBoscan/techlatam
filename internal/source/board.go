// board.go defines the page-by-page shape every job-board ("board" kind)
// adapter shares, so ingestion walks any board the same way.

package source

import (
	"context"
	"net/url"
	"strings"
)

// FirstPage is the target a board walk starts at. A board that pages by
// cursor treats it as "no cursor yet".
const FirstPage = "1"

// MaxNameChars bounds an employer name at the limit the stored job's company
// field is validated against (schemas/source.v1.json's name field).
const MaxNameChars = 200

// httpsScheme is the only scheme a source is called on or linked with.
const httpsScheme = "https"

// Page is one page of a board: the postings and rejections translated from
// it, plus where the walk continues.
type Page struct {
	Jobs       []RawJob
	Rejections []Rejection
	// NextTarget is the target of the following ListPage call, valid only
	// when HasNext is true.
	NextTarget string
	// HasNext reports whether the reply stated a further page exists.
	HasNext bool
}

// Board is a board-kind source: one page per call, strictly in order, the
// caller deciding whether to ask for the next one. A page the adapter cannot
// decode is an error, never an empty Page (FR-014).
type Board interface {
	Name() string
	ListPage(ctx context.Context, target string) (Page, error)
}

// IsBoardPage reports whether rawURL is an https link on host (any letter
// case, as Remote OK sends "remoteOK.com") whose path starts with pathPrefix:
// a board's own posting page, never an employer's page or an apply endpoint
// (FR-007).
func IsBoardPage(rawURL, host, pathPrefix string) bool {
	u, err := url.Parse(rawURL)
	return err == nil && u.Scheme == httpsScheme && strings.EqualFold(u.Host, host) &&
		strings.HasPrefix(u.Path, pathPrefix) && len(u.Path) > len(pathPrefix)
}

// ClipName trims s and truncates it to MaxNameChars on a rune boundary: an
// employer name from an untrusted reply is never stored uncapped.
func ClipName(s string) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > MaxNameChars {
		return string(r[:MaxNameChars])
	}
	return s
}
