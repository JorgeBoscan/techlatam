package secrets_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"

	"github.com/JorgeBoscan/techlatam/internal/platform/secrets"
)

const (
	paramName   = "/techlatam/dev/database-url"
	markerValue = "ZQMARK7731VAL"
)

// fakeSSM records the request and answers with out/err, or waits for the
// context (or block) when block is set.
type fakeSSM struct {
	out     *ssm.GetParameterOutput
	err     error
	block   chan struct{}
	gotName *string
	gotDec  *bool
}

func (f *fakeSSM) GetParameter(
	ctx context.Context, in *ssm.GetParameterInput, _ ...func(*ssm.Options),
) (*ssm.GetParameterOutput, error) {
	f.gotName, f.gotDec = in.Name, in.WithDecryption
	if f.block != nil {
		// Never answers; like the real SDK it returns only when the context ends.
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-f.block:
		}
	}
	return f.out, f.err
}

func factory(c secrets.ParameterClient) secrets.ClientFactory {
	return func(context.Context) (secrets.ParameterClient, error) { return c, nil }
}

func withValue(v string) *ssm.GetParameterOutput {
	return &ssm.GetParameterOutput{Parameter: &types.Parameter{Value: aws.String(v)}}
}

func TestRead_ReturnsValueAskingForDecryptionOfTheConfiguredName(t *testing.T) {
	f := &fakeSSM{out: withValue(markerValue)}
	got, err := secrets.Read(context.Background(), factory(f), paramName, time.Second)
	if err != nil || got != markerValue {
		t.Fatalf("Read() = %q, %v; want the value and no error", got, err)
	}
	if aws.ToString(f.gotName) != paramName {
		t.Errorf("asked for %q, want %q", aws.ToString(f.gotName), paramName)
	}
	if f.gotDec == nil || !*f.gotDec {
		t.Error("did not ask for decryption")
	}
}

// A parameter ARN goes to GetParameter exactly as given.
func TestRead_PassesAParameterARNUnchanged(t *testing.T) {
	const arn = "arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/database_url"
	f := &fakeSSM{out: withValue(markerValue)}
	if _, err := secrets.Read(context.Background(), factory(f), arn, time.Second); err != nil {
		t.Fatalf("Read() = %v", err)
	}
	if aws.ToString(f.gotName) != arn {
		t.Errorf("asked for %q, want the ARN unchanged", aws.ToString(f.gotName))
	}
}

func TestRead_RejectsMissingOrEmptyValue(t *testing.T) {
	cases := map[string]*ssm.GetParameterOutput{
		"nil output":   nil,
		"no parameter": {},
		"nil value":    {Parameter: &types.Parameter{}},
		"empty value":  withValue(""),
		"blank value":  withValue("  \n"),
	}
	for name, out := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := secrets.Read(context.Background(), factory(&fakeSSM{out: out}), paramName, time.Second)
			if err == nil || !strings.Contains(err.Error(), paramName) {
				t.Fatalf("Read() error = %v, want one naming %s", err, paramName)
			}
		})
	}
}

func TestRead_ErrorsNameTheParameterAndKeepTheCause(t *testing.T) {
	cause := errors.New("access denied")
	_, err := secrets.Read(context.Background(), factory(&fakeSSM{err: cause}), paramName, time.Second)
	if !errors.Is(err, cause) || !strings.Contains(err.Error(), paramName) {
		t.Fatalf("Read() error = %v, want one wrapping the cause and naming %s", err, paramName)
	}
	failing := func(context.Context) (secrets.ParameterClient, error) { return nil, cause }
	_, err = secrets.Read(context.Background(), failing, paramName, time.Second)
	if !errors.Is(err, cause) || !strings.Contains(err.Error(), paramName) {
		t.Fatalf("Read() error for a failing client = %v, want one wrapping the cause and naming %s", err, paramName)
	}
}

// A read that never answers must end at the reader's own limit. The test has
// its own, longer deadline so a missing limit fails fast instead of hanging.
func TestRead_GivesUpAtItsTimeLimit(t *testing.T) {
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })

	slowClient := &fakeSSM{block: release}
	slowFactory := func(ctx context.Context) (secrets.ParameterClient, error) {
		select {
		case <-ctx.Done(): // loading the AWS configuration is inside the limit too.
			return nil, ctx.Err()
		case <-release:
			return slowClient, nil
		}
	}
	for name, newClient := range map[string]secrets.ClientFactory{
		"client never answers":  factory(slowClient),
		"factory never answers": slowFactory,
	} {
		t.Run(name, func(t *testing.T) {
			done := make(chan error, 1)
			go func() {
				_, err := secrets.Read(context.Background(), newClient, paramName, 50*time.Millisecond)
				done <- err
			}()
			select {
			case err := <-done:
				if err == nil {
					t.Fatal("Read() = nil error for a parameter store that never answers")
				}
			case <-time.After(2 * time.Second):
				t.Fatal("Read() did not give up at its time limit")
			}
		})
	}
}

// assertNoPieceOfMarker fails if text holds the marker or any 5-character
// piece of it: a message with only part of the value is still a leak.
func assertNoPieceOfMarker(t *testing.T, what, text string) {
	t.Helper()
	const piece = 5
	for i := 0; i+piece <= len(markerValue); i++ {
		if strings.Contains(text, markerValue[i:i+piece]) {
			t.Errorf("%s contains part of the fetched value (%q): %s", what, markerValue[i:i+piece], text)
			return
		}
	}
}

// captureOutput sends the default slog logger (at debug level, so nothing is
// filtered out), stdout and stderr to one buffer until the test ends, and
// returns a function that reads what was written.
func captureOutput(t *testing.T) func() string {
	t.Helper()
	var logs bytes.Buffer
	oldLogger, oldOut, oldErr := slog.Default(), os.Stdout, os.Stderr
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout, os.Stderr = w, w
	piped := make(chan string, 1)
	go func() {
		b, _ := io.ReadAll(r)
		piped <- string(b)
	}()
	var out string
	finish := func() {
		if w == nil {
			return
		}
		os.Stdout, os.Stderr = oldOut, oldErr
		slog.SetDefault(oldLogger)
		_ = w.Close()
		w = nil
		out = logs.String() + <-piped
		_ = r.Close()
	}
	t.Cleanup(finish)
	return func() string { finish(); return out }
}

// The value comes back together with an error: the error must not carry any
// part of it.
func TestRead_ErrorNeverContainsAnyPartOfTheValue(t *testing.T) {
	cause := errors.New("access denied")
	f := &fakeSSM{out: withValue(markerValue), err: cause}
	_, err := secrets.Read(context.Background(), factory(f), paramName, time.Second)
	if err == nil {
		t.Fatal("Read() = nil error, want the read failure")
	}
	assertNoPieceOfMarker(t, "the error", err.Error())
}

// Neither a successful nor a failed read may log, print or write the value.
func TestRead_NeverLogsOrPrintsAnyPartOfTheValue(t *testing.T) {
	cases := map[string]*fakeSSM{
		"success":      {out: withValue(markerValue)},
		"read failure": {out: withValue(markerValue), err: errors.New("access denied")},
	}
	for name, f := range cases {
		t.Run(name, func(t *testing.T) {
			written := captureOutput(t)
			_, _ = secrets.Read(context.Background(), factory(f), paramName, time.Second)
			assertNoPieceOfMarker(t, "the log and console output", written())
		})
	}
}
