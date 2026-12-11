package deploy_test

// A pretend `aws` for the upload tests. The scripts call `aws` as a separate
// process, so the test binary plays that part: TestMain sees TL_FAKE_AWS_STATE
// (set only by the wrapper script that newEnv writes) and runs fakeAwsMain
// instead of the tests. The pretend bucket and the log of every call live in
// files under that folder, so they survive from one `aws` call to the next.
//
// The fake is strict on purpose. It knows three commands and a short list of
// flags, in one argument form (`--flag value`), and exits 2 on anything else:
// a script that gains a flag, a command or a form the real tool might read
// differently fails here before a real deploy does.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
)

const fakeStateEnv = "TL_FAKE_AWS_STATE"

var (
	syncFlags = flagSpec{
		bools:  map[string]bool{"--delete": true},
		values: map[string]bool{"--exclude": true, "--cache-control": true},
	}
	cpFlags = flagSpec{
		values: map[string]bool{"--content-type": true, "--cache-control": true},
	}
	invalidationFlags = flagSpec{
		values: map[string]bool{"--distribution-id": true},
		multi:  map[string]bool{"--paths": true},
	}
	contentTypes = map[string]string{
		".html": "text/html", ".js": "application/javascript", ".css": "text/css",
		".txt": "text/plain", ".xml": "application/xml", ".svg": "image/svg+xml",
	}
)

type fakeConfig struct {
	Bucket       string `json:"bucket"`
	Distribution string `json:"distribution"`
	// FailCopyKey makes `s3 cp` to this key exit 1, as a failed upload would.
	FailCopyKey string `json:"fail_copy_key"`
}

type object struct {
	SHA          string `json:"sha"`
	Size         int    `json:"size"`
	CacheControl string `json:"cache_control"`
	ContentType  string `json:"content_type"`
}

type event struct {
	Call         int      `json:"call"`
	Kind         string   `json:"kind"` // put, delete or invalidate
	Op           string   `json:"op"`   // sync or cp
	Key          string   `json:"key,omitempty"`
	CacheControl string   `json:"cache_control,omitempty"`
	ContentType  string   `json:"content_type,omitempty"`
	SHA          string   `json:"sha,omitempty"`
	Paths        []string `json:"paths,omitempty"`
}

type callRecord struct {
	Call int      `json:"call"`
	Args []string `json:"args"`
}

type flagValue struct {
	Name   string
	Values []string
}

// flagSpec lists the flags one command accepts. Anything else is refused.
type flagSpec struct {
	bools  map[string]bool
	values map[string]bool
	multi  map[string]bool
}

type fakeAws struct {
	dir    string
	cfg    fakeConfig
	call   int
	bucket map[string]object
}

// uploadError stands for a transfer that fails at run time (exit 1), as
// opposed to a command the fake refuses (exit 2).
type uploadError struct{ msg string }

func fakeAwsMain(dir string, args []string) int {
	// The bucket is one file, so two calls at once (the parallel copies of step 4) would read it half
	// written. One call at a time, as if S3 serialised them; the real service takes them in parallel.
	path := filepath.Join(dir, "lock")
	lock, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600) //nolint:gosec // the test's own folder
	if err != nil {
		panic(err)
	}
	defer lock.Close() //nolint:errcheck // closing also releases the lock

	fd := int(lock.Fd())
	if err := syscall.Flock(fd, syscall.LOCK_EX); err != nil {
		panic(err)
	}

	f := &fakeAws{dir: dir, bucket: map[string]object{}}
	readJSON(filepath.Join(dir, "config.json"), &f.cfg)
	readJSON(filepath.Join(dir, "bucket.json"), &f.bucket)
	f.call = len(readLines(filepath.Join(dir, "calls.jsonl"))) + 1
	appendJSON(filepath.Join(dir, "calls.jsonl"), callRecord{Call: f.call, Args: args})
	if err := f.dispatch(args); err != nil {
		fmt.Fprintln(os.Stderr, "fake aws:", err)
		var upload uploadError
		if errors.As(err, &upload) {
			return 1
		}
		return 2
	}
	writeJSON(filepath.Join(dir, "bucket.json"), f.bucket)
	return 0
}

// Error makes uploadError an error.
func (e uploadError) Error() string { return e.msg }

func (f *fakeAws) dispatch(args []string) error {
	switch {
	case len(args) >= 2 && args[0] == "s3" && args[1] == "sync":
		return f.sync(args[2:])
	case len(args) >= 2 && args[0] == "s3" && args[1] == "cp":
		return f.cp(args[2:])
	case len(args) >= 2 && args[0] == "cloudfront" && args[1] == "create-invalidation":
		return f.invalidate(args[2:])
	}
	return fmt.Errorf("command not on the list: %q", args)
}

func parseFlags(args []string, sp flagSpec) (pos []string, flags []flagValue, err error) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case !strings.HasPrefix(a, "-"):
			pos = append(pos, a)
		case strings.Contains(a, "="):
			return nil, nil, fmt.Errorf("flag=value form is not on the list: %q", a)
		case sp.bools[a]:
			flags = append(flags, flagValue{Name: a})
		case sp.values[a]:
			if i+1 >= len(args) {
				return nil, nil, fmt.Errorf("flag %s needs a value", a)
			}
			i++
			flags = append(flags, flagValue{Name: a, Values: []string{args[i]}})
		case sp.multi[a]:
			fv := flagValue{Name: a}
			for i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				i++
				fv.Values = append(fv.Values, args[i])
			}
			flags = append(flags, fv)
		default:
			return nil, nil, fmt.Errorf("flag not on the list: %q", a)
		}
	}
	return pos, flags, nil
}

func flagValues(flags []flagValue, name string) []string {
	var out []string
	for _, fl := range flags {
		if fl.Name == name {
			out = append(out, fl.Values...)
		}
	}
	return out
}

func hasFlag(flags []flagValue, name string) bool {
	for _, fl := range flags {
		if fl.Name == name {
			return true
		}
	}
	return false
}

// s3Target splits s3://bucket/key and insists on the configured bucket.
func (f *fakeAws) s3Target(url string) (string, error) {
	rest, ok := strings.CutPrefix(url, "s3://")
	if !ok {
		return "", fmt.Errorf("not an s3:// address: %q", url)
	}
	bucket, key, _ := strings.Cut(rest, "/")
	if bucket != f.cfg.Bucket {
		return "", fmt.Errorf("bucket %q is not the pretend bucket", bucket)
	}
	return key, nil
}

// globMatch is fnmatch without a path rule: the pattern must match the whole
// key and `*` crosses `/`.
func globMatch(pattern, key string) bool {
	var re strings.Builder
	re.WriteString("^")
	for i := 0; i < len(pattern); i++ {
		switch c := pattern[i]; c {
		case '*':
			re.WriteString(".*")
		case '?':
			re.WriteString(".")
		case '[':
			end := strings.IndexByte(pattern[i:], ']')
			if end < 0 {
				re.WriteString(`\[`)
				continue
			}
			set := strings.Replace(pattern[i+1:i+end], "!", "^", 1)
			re.WriteString("[" + set + "]")
			i += end
		default:
			re.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	re.WriteString("$")
	return regexp.MustCompile(re.String()).MatchString(key)
}

func (f *fakeAws) sync(args []string) error {
	pos, flags, err := parseFlags(args, syncFlags)
	if err != nil {
		return err
	}
	if len(pos) != 2 {
		return fmt.Errorf("s3 sync takes a source and a destination, got %q", pos)
	}
	if st, statErr := os.Stat(pos[0]); statErr != nil || !st.IsDir() {
		return fmt.Errorf("s3 sync source must be a local folder: %q", pos[0])
	}
	prefix, err := f.s3Target(pos[1])
	if err != nil {
		return err
	}
	if prefix != "" {
		prefix = strings.TrimSuffix(prefix, "/") + "/"
	}
	excludes := flagValues(flags, "--exclude")
	excluded := func(rel string) bool {
		for _, p := range excludes {
			if globMatch(p, rel) {
				return true
			}
		}
		return false
	}
	local, err := walkFiles(pos[0])
	if err != nil {
		return err
	}
	cache := flagValues(flags, "--cache-control")
	present := map[string]bool{}
	for _, rel := range local {
		present[rel] = true
		if excluded(rel) {
			continue
		}
		f.put("sync", prefix+rel, filepath.Join(pos[0], filepath.FromSlash(rel)), first(cache), "")
	}
	if hasFlag(flags, "--delete") {
		f.deleteMissing(prefix, present, excluded)
	}
	return nil
}

func first(v []string) string {
	if len(v) == 0 {
		return ""
	}
	return v[0]
}

func (f *fakeAws) deleteMissing(prefix string, present map[string]bool, excluded func(string) bool) {
	keys := make([]string, 0, len(f.bucket))
	for k := range f.bucket {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		rel, ok := strings.CutPrefix(key, prefix)
		if !ok || present[rel] || excluded(rel) {
			continue
		}
		delete(f.bucket, key)
		appendJSON(filepath.Join(f.dir, "events.jsonl"), event{Call: f.call, Kind: "delete", Op: "sync", Key: key})
	}
}

func (f *fakeAws) cp(args []string) error {
	pos, flags, err := parseFlags(args, cpFlags)
	if err != nil {
		return err
	}
	if len(pos) != 2 {
		return fmt.Errorf("s3 cp takes a source and a destination, got %q", pos)
	}
	if strings.HasPrefix(pos[0], "s3://") {
		return fmt.Errorf("s3 cp source must be local (no S3-to-S3 copy, no download): %q", pos[0])
	}
	st, err := os.Stat(pos[0])
	if err != nil {
		return err
	}
	if st.IsDir() {
		return fmt.Errorf("s3 cp of a folder needs --recursive, which is not on the list: %q", pos[0])
	}
	key, err := f.s3Target(pos[1])
	if err != nil {
		return err
	}
	if key == "" || strings.HasSuffix(key, "/") {
		return fmt.Errorf("s3 cp destination needs a key: %q", pos[1])
	}
	if key == f.cfg.FailCopyKey {
		return uploadError{"upload failed for " + key}
	}
	f.put("cp", key, pos[0], first(flagValues(flags, "--cache-control")), first(flagValues(flags, "--content-type")))
	return nil
}

func (f *fakeAws) invalidate(args []string) error {
	_, flags, err := parseFlags(args, invalidationFlags)
	if err != nil {
		return err
	}
	if ids := flagValues(flags, "--distribution-id"); len(ids) != 1 || ids[0] != f.cfg.Distribution {
		return fmt.Errorf("--distribution-id must be %q, got %q", f.cfg.Distribution, ids)
	}
	paths := flagValues(flags, "--paths")
	if len(paths) == 0 {
		return errors.New("--paths needs at least one path")
	}
	for _, p := range paths {
		if !strings.HasPrefix(p, "/") {
			return fmt.Errorf("invalidation path must start with /: %q", p)
		}
		if i := strings.IndexByte(p, '*'); i >= 0 && i != len(p)-1 {
			return fmt.Errorf("invalidation path may have * only at its end: %q", p)
		}
	}
	appendJSON(filepath.Join(f.dir, "events.jsonl"), event{Call: f.call, Kind: "invalidate", Paths: paths})
	return nil
}

func (f *fakeAws) put(op, key, file, cache, ctype string) {
	body, err := os.ReadFile(file) //nolint:gosec // the test reads the build folder it created.
	if err != nil {
		panic(err)
	}
	sum := sha256.Sum256(body)
	obj := object{SHA: hex.EncodeToString(sum[:]), Size: len(body), CacheControl: cache, ContentType: ctype}
	if obj.ContentType == "" {
		obj.ContentType = contentTypes[filepath.Ext(key)]
		if obj.ContentType == "" {
			obj.ContentType = "binary/octet-stream"
		}
	}
	f.bucket[key] = obj
	appendJSON(filepath.Join(f.dir, "events.jsonl"), event{
		Call: f.call, Kind: "put", Op: op, Key: key,
		CacheControl: obj.CacheControl, ContentType: obj.ContentType, SHA: obj.SHA,
	})
}

// walkFiles lists every file under root, hidden ones included, as sorted
// slash-separated paths relative to root.
func walkFiles(root string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(root, p)
		out = append(out, filepath.ToSlash(rel))
		return err
	})
	sort.Strings(out)
	return out, err
}

func readJSON(path string, v any) {
	b, err := os.ReadFile(path) //nolint:gosec // a path in the test's own folder
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err == nil {
		err = json.Unmarshal(b, v)
	}
	if err != nil {
		panic(err)
	}
}

func writeJSON(path string, v any) {
	b, err := json.Marshal(v)
	if err == nil {
		err = os.WriteFile(path, b, 0o600) //nolint:gosec // a path in the test's own folder
	}
	if err != nil {
		panic(err)
	}
}

func appendJSON(path string, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	mode := os.O_APPEND | os.O_CREATE | os.O_WRONLY
	fh, err := os.OpenFile(path, mode, 0o600) //nolint:gosec // a path in the test's own folder
	if err != nil {
		panic(err)
	}
	if _, err := fh.Write(append(b, '\n')); err != nil {
		panic(err)
	}
	if err := fh.Close(); err != nil {
		panic(err)
	}
}

func readLines(path string) []string {
	b, err := os.ReadFile(path) //nolint:gosec // a path inside the test's own folder.
	if err != nil || len(b) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}
