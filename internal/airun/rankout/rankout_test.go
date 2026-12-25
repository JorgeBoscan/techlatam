package rankout

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/schema"
)

func item(id uuid.UUID) string {
	return fmt.Sprintf(`{"job_id":%q,"reason":"r","concern":"","confidence":0.5}`, id)
}

// A repeat keeps its first place, an invented id is dropped and a job left out is appended; the counts say so.
func TestInspect_RepairsAndCounts(t *testing.T) {
	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}
	a, b, c := uuid.New(), uuid.New(), uuid.New()
	raw := json.RawMessage(`{"items":[` + item(b) + `,` + item(b) + `,` + item(uuid.New()) + `,` + item(a) + `]}`)
	stored, check := Inspect(v, raw, []uuid.UUID{a, b, c})
	var out Output
	if check.Reason != "" || json.Unmarshal(stored, &out) != nil || len(out.Items) != 3 ||
		out.Items[0].JobID != b.String() || out.Items[2].JobID != c.String() {
		t.Fatalf("stored %s, check %+v", stored, check)
	}
	if check.Returned != 4 || check.Duplicates != 1 || check.Unknown != 1 || check.Appended != 1 {
		t.Errorf("check = %+v", check)
	}
}

func TestValidate_RefusesAnAnswerWithNoValidItem(t *testing.T) {
	v, _ := schema.New()
	for _, raw := range []string{`not json`, `{"items":[]}`, `{"items":[{"job_id":"x"}]}`} {
		if _, err := Validate(v, json.RawMessage(raw), []uuid.UUID{uuid.New()}); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q: err = %v, want ErrInvalid", raw, err)
		}
	}
}
