package httpapi

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/auth"
)

// slowCVAIRun answers the CV read after a pause longer than the test server's write timeout.
type slowCVAIRun struct {
	AIRunService
	pause time.Duration
}

func (s slowCVAIRun) ReadAIRunCV(context.Context, ReadAIRunCVRequestObject) (ReadAIRunCVResponseObject, error) {
	time.Sleep(s.pause)

	return ReadAIRunCV200JSONResponse{}, nil
}

// TestReadAIRunCV_ExtendsTheServersWriteDeadline: the server's write timeout is 100 ms, the read takes 400 ms, and the
// answer still arrives because the CV route sets its own, longer, write deadline.
func TestReadAIRunCV_ExtendsTheServersWriteDeadline(t *testing.T) {
	handler, _ := NewHandler(NewServer(nil, WithAIRun(slowCVAIRun{pause: 400 * time.Millisecond}),
		WithAPITimeout(29*time.Second)),
		func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				id := auth.Identity{UserID: uuid.New(), Method: auth.MethodSession}
				next.ServeHTTP(w, r.WithContext(auth.WithIdentity(r.Context(), id)))
			})
		})
	srv := httptest.NewUnstartedServer(handler)
	srv.Config.WriteTimeout = 100 * time.Millisecond
	srv.Start()
	t.Cleanup(srv.Close)

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", "cv.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("cv"))
	_ = mw.Close()

	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, srv.URL+"/v1/ai-run/cv", &body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())

	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("the response was cut before it arrived: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, resp.Body)

	if resp.StatusCode != http.StatusOK {
		t.Errorf("status %d, want 200", resp.StatusCode)
	}
}
