package stages

import (
	"encoding/json"
	"testing"
)

func TestSchemasAreValidJSON(t *testing.T) {
	for name, s := range map[string]string{"triage": triageSchema} {
		if !json.Valid([]byte(s)) {
			t.Errorf("%s schema 不是合法 JSON", name)
		}
	}
}
