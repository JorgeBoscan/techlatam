package cvread

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/ledongthuc/pdf"
)

const (
	minTextRunes = 50      // below this the file is treated as having no text (a scanned CV yields a few stray marks)
	maxTextBytes = 2 << 20 // the extracted text is cut here; a CV is a few thousand characters
	maxXMLBytes  = 20 << 20
)

// The two refusals of Extract. Neither carries any of the file's content.
var (
	// ErrUnsupported means the file is not a PDF, DOCX or TXT document (415).
	ErrUnsupported = errors.New("cvread: unsupported file type")
	// ErrUnreadable means no usable text could be read: empty, scanned, protected or damaged (415 unreadable_cv).
	ErrUnreadable = errors.New("cvread: no readable text")
)

// Extract returns the text of a PDF, DOCX or TXT file held in memory. The type must agree with both the extension and
// the file's first bytes. Nothing is written to disk and no error holds file content.
func Extract(name string, data []byte) (string, error) {
	var (
		text string
		err  error
	)

	switch kind(name, data) {
	case "pdf":
		text, err = pdfText(data)
	case "docx":
		text, err = docxText(data)
	case "txt":
		text = txtText(data)
	default:
		return "", ErrUnsupported
	}

	if err != nil {
		return "", ErrUnreadable
	}

	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) < minTextRunes {
		return "", ErrUnreadable
	}

	return text, nil
}

// kind sniffs the file type: the extension and the content must say the same thing.
func kind(name string, data []byte) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".pdf":
		if bytes.HasPrefix(data, []byte("%PDF-")) {
			return "pdf"
		}
	case ".docx":
		if bytes.HasPrefix(data, []byte("PK\x03\x04")) {
			return "docx"
		}
	case ".txt":
		if utf8.Valid(data) && !bytes.Contains(data, []byte{0}) {
			return "txt"
		}
	}

	return ""
}

func txtText(data []byte) string {
	if len(data) > maxTextBytes {
		data = data[:maxTextBytes]
	}

	return strings.ToValidUTF8(string(data), "")
}

// docxText reads the text runs of word/document.xml, one line per paragraph.
func docxText(data []byte) (string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", err
	}

	for _, f := range zr.File {
		if f.Name != "word/document.xml" {
			continue
		}

		rc, err := f.Open()
		if err != nil {
			return "", err
		}

		defer rc.Close() //nolint:errcheck // read-only, in memory

		return wordText(io.LimitReader(rc, maxXMLBytes))
	}

	return "", errors.New("no document.xml")
}

func wordText(r io.Reader) (string, error) {
	var (
		b      strings.Builder
		inText bool
	)

	dec := xml.NewDecoder(r)

	for b.Len() < maxTextBytes {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return "", err
		}

		inText = wordToken(&b, tok, inText)
	}

	return b.String(), nil
}

// wordToken adds one XML token to b and returns whether the next character data is a text run.
func wordToken(b *strings.Builder, tok xml.Token, inText bool) bool {
	switch t := tok.(type) {
	case xml.StartElement:
		if t.Name.Local == "tab" || t.Name.Local == "br" {
			b.WriteByte(' ')
		}

		return t.Name.Local == "t"
	case xml.EndElement:
		if t.Name.Local == "p" {
			b.WriteByte('\n')
		}

		return false
	case xml.CharData:
		if inText {
			b.Write(t)
		}
	}

	return inText
}

// pdfText reads the plain text of a PDF. The library can panic on a damaged file, which counts as unreadable.
func pdfText(data []byte) (text string, err error) {
	defer func() {
		if recover() != nil {
			text, err = "", errors.New("pdf: damaged")
		}
	}()

	r, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", err
	}

	plain, err := r.GetPlainText()
	if err != nil {
		return "", err
	}

	out, err := io.ReadAll(io.LimitReader(plain, maxTextBytes))

	return string(out), err
}
