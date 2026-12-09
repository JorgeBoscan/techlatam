package ingest

import (
	"context"
	"strconv"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/source"
)

// endlessBoard always has a further page.
type endlessBoard struct{ calls int }

func (*endlessBoard) Name() string { return "endless" }

func (b *endlessBoard) ListPage(context.Context, string) (source.Page, error) {
	b.calls++
	n := strconv.Itoa(b.calls)
	return source.Page{Jobs: []source.RawJob{{URL: "https://x.test/" + n}}, NextTarget: n, HasNext: true}, nil
}

// A board's window (max_pages) ends the walk cleanly after that many pages:
// no error, so the window counts as the whole board for closure. Without a
// window the fixed bound is still an error.
func TestWalkBoard_Window(t *testing.T) {
	b := &endlessBoard{}
	jobs, _, err := walkBoard(context.Background(), boardWalk{adapter: b, maxPages: 3}, source.FirstPage)
	if err != nil || len(jobs) != 3 || b.calls != 3 {
		t.Fatalf("window 3: %d jobs, %d calls, err %v; want 3, 3, nil", len(jobs), b.calls, err)
	}
	b = &endlessBoard{}
	if _, _, err := walkBoard(context.Background(), boardWalk{adapter: b}, source.FirstPage); err == nil ||
		b.calls != maxBoardPages {
		t.Fatalf("no window: %d calls, err %v; want %d calls and an error", b.calls, err, maxBoardPages)
	}
}

// Every board key the site schema allows has an adapter.
func TestBoardAdapters_Wired(t *testing.T) {
	for _, k := range []string{"getonbrd", "himalayas", "remoteok", "jobicy"} {
		if boardAdapters[k] == nil || boardAdapters[k](nil, "x").Name() != k {
			t.Errorf("board %q is not wired to its adapter", k)
		}
	}
}
