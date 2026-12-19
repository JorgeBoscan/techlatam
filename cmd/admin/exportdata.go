package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing/fstest"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/JorgeBoscan/techlatam/internal/companiesadmin"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

const exportDataUsage = "usage: admin export-data <data-repo-dir> [--from <export.yaml>]"

func init() { commands["export-data"] = exportData } // a command is one registration and its own file

// exportData is `admin export-data <data-repo-dir> [--from <file>]`: apply the admin's pending changes (the export of
// the Companies page, or the file given) to a checkout of the private data repo, keeping its comments and order. The
// result is loaded as a settings set first; when that fails nothing is written. Exit 0 applied, 1 failure, 64 usage.
func exportData(ctx context.Context, args []string) int {
	dir, from, ok := exportArgs(args)
	if !ok {
		say(stderr, exportDataUsage)
		return exitUsageError
	}

	v, err := schema.New()
	if err != nil {
		say(stderr, "admin: export-data: the schemas cannot be loaded")
		return exitFailed
	}

	raw, err := exportInput(ctx, from, v)
	if err == nil {
		err = applyToCheckout(dir, raw, v)
	}

	if err != nil {
		say(stderr, "admin: export-data: %v", err)
		return exitFailed
	}

	return exitOK
}

// exportArgs is the checkout folder and the optional --from file, in either order.
func exportArgs(args []string) (dir, from string, ok bool) {
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--from" && i+1 < len(args) && from == "":
			i++
			from = args[i]
		case strings.HasPrefix(a, "--from=") && from == "":
			from = strings.TrimPrefix(a, "--from=")
		case !strings.HasPrefix(a, "-") && dir == "":
			dir = a
		default:
			return "", "", false
		}
	}

	return dir, from, dir != ""
}

// exportInput is the export to apply: the file, or the pending changes read from the database.
func exportInput(ctx context.Context, from string, v *schema.Validator) ([]byte, error) {
	if from != "" {
		raw, err := os.ReadFile(from) //nolint:gosec // the maintainer's own argument, on the maintainer's own machine
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", from, err)
		}

		return raw, nil
	}

	_, pool, closePool, code := connect(ctx)
	if code != exitOK {
		return nil, errors.New("the database could not be reached")
	}
	defer closePool()

	base, _, err := settings.NewStore(pool, v).Active(ctx)
	if err != nil {
		return nil, fmt.Errorf("reading the active settings set: %w", err)
	}

	return companiesadmin.BuildExport(ctx, store.New(pool), base, v, time.Now())
}

// parseExport reads an export file and checks it against admin_export.v1.
func parseExport(raw []byte, v *schema.Validator) (companiesadmin.File, error) {
	var generic any
	if err := yaml.Unmarshal(raw, &generic); err != nil {
		return companiesadmin.File{}, fmt.Errorf("the export is not YAML: %w", err)
	}

	asJSON, err := json.Marshal(generic)
	if err != nil {
		return companiesadmin.File{}, fmt.Errorf("the export cannot be read: %w", err)
	}

	var payload any
	if err = json.Unmarshal(asJSON, &payload); err != nil {
		return companiesadmin.File{}, fmt.Errorf("the export cannot be read: %w", err)
	}

	if err = v.Validate(companiesadmin.ExportSchema, payload); err != nil {
		return companiesadmin.File{}, fmt.Errorf("the export is not valid: %w", err)
	}

	var f companiesadmin.File
	if err = yaml.Unmarshal(raw, &f); err != nil {
		return companiesadmin.File{}, fmt.Errorf("the export cannot be read: %w", err)
	}

	return f, nil
}

// applyToCheckout edits a copy of the checkout in memory, loads the copy as a settings set, and only then writes the
// files that changed into dir. Any failure leaves dir exactly as it was.
func applyToCheckout(dir string, raw []byte, v *schema.Validator) error {
	f, err := parseExport(raw, v)
	if err != nil {
		return err
	}

	files, err := readCheckout(dir)
	if err != nil {
		return err
	}

	ed := newEditor(files)

	if err = ed.apply(f); err != nil {
		return err
	}

	changed, err := ed.encode()
	if err != nil {
		return err
	}

	for p, body := range changed {
		files[p] = &fstest.MapFile{Data: body}
	}

	if _, err = settings.Load(files, v); err != nil {
		return fmt.Errorf("the result is not a valid settings set, nothing written:\n%w", err)
	}

	return writeChanged(dir, changed)
}

// readCheckout reads every file of the checkout (the .git folder aside) into memory.
func readCheckout(dir string) (fstest.MapFS, error) {
	root := os.DirFS(dir)
	files := fstest.MapFS{}

	err := fs.WalkDir(root, ".", func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && d.Name() == ".git":
			return fs.SkipDir
		case d.IsDir():
			return nil
		}

		body, readErr := fs.ReadFile(root, p)
		files[p] = &fstest.MapFile{Data: body}

		return readErr
	})
	if err != nil {
		return nil, fmt.Errorf("reading the data repo checkout: %w", err)
	}

	if len(files) == 0 {
		return nil, errors.New("the data repo checkout is empty or not a folder")
	}

	return files, nil
}

// writeChanged writes the changed files into dir, creating a new one's folder.
func writeChanged(dir string, changed map[string][]byte) error {
	for p, body := range changed {
		full := filepath.Join(dir, filepath.FromSlash(p)) // p is one of the editor's own paths, never user input

		if err := os.MkdirAll( // #nosec G703 -- the maintainer's own checkout folder
			filepath.Dir(full),
			0o750,
		); err != nil {
			return fmt.Errorf("writing %s: %w", p, err)
		}

		if err := os.WriteFile(full, body, 0o600); err != nil { // #nosec G703 -- the maintainer's own checkout folder
			return fmt.Errorf("writing %s: %w", p, err)
		}

		say(stdout, "wrote %s", p)
	}

	if len(changed) == 0 {
		say(stdout, "nothing to change")
	}

	return nil
}

// encodeYAML is a document or node as the data repo writes it, with the given indent: used for a file with nothing to
// splice into, for a new list item, and for the expected content of a spliced file.
func encodeYAML(doc *yaml.Node, indent int) ([]byte, error) {
	var buf bytes.Buffer

	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(indent)

	if err := enc.Encode(doc); err != nil {
		return nil, err
	}

	if err := enc.Close(); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}
