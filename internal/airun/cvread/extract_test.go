package cvread

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()

	data, err := fs.ReadFile(os.DirFS(filepath.Join("..", "..", "..", "testdata", "cv")), name)
	if err != nil {
		t.Fatal(err)
	}

	return data
}

func TestExtract_ReadsTheThreeFormats(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"cv_fixture.txt", "cv_fixture.docx", "cv_fixture.pdf"} {
		got, err := Extract(name, fixture(t, name))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		for _, want := range []string{"Senior backend engineer", "Acme Fintech", "valentina.quispe@example.com"} {
			if !strings.Contains(got, want) {
				t.Errorf("%s: text lacks %q", name, want)
			}
		}
	}
}

func TestExtract_Refusals(t *testing.T) {
	t.Parallel()

	long := []byte(strings.Repeat("a CV with enough words to pass the minimum. ", 4))
	cases := []struct {
		name string
		file string
		data []byte
		want error
	}{
		{"scanned pdf has no text", "scan.pdf", fixture(t, "cv_scanned.pdf"), ErrUnreadable},
		{"empty txt", "empty.txt", []byte("  \n"), ErrUnreadable},
		{"short txt", "short.txt", []byte("hello"), ErrUnreadable},
		{"damaged pdf", "bad.pdf", []byte("%PDF-1.4 garbage"), ErrUnreadable},
		{"damaged docx", "bad.docx", []byte("PK\x03\x04 not a zip"), ErrUnreadable},
		{"image with a pdf name", "cv.pdf", []byte("\x89PNG\r\n\x1a\n"), ErrUnsupported},
		{"pdf with a txt name", "cv.txt", append([]byte("%PDF-1.4\n"), 0), ErrUnsupported},
		{"unknown extension", "cv.rtf", long, ErrUnsupported},
		{"no extension", "cv", long, ErrUnsupported},
		{"txt that is not utf-8", "cv.txt", append([]byte{0xff, 0xfe}, long...), ErrUnsupported},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			if _, err := Extract(c.file, c.data); !errors.Is(err, c.want) {
				t.Fatalf("got %v, want %v", err, c.want)
			}
		})
	}
}
