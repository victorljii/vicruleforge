package stages

import (
	"encoding/json"
	"testing"
)

func TestSchemasAreValidJSON(t *testing.T) {
	schemas := map[string]string{
		"triage":     triageSchema,
		"synthesize": synthesizeSchema,
		"repair":     repairSchema,
		"suggest":    suggestSchema,
	}
	for name, s := range schemas {
		if !json.Valid([]byte(s)) {
			t.Errorf("%s schema 不是合法 JSON", name)
		}
	}
}
