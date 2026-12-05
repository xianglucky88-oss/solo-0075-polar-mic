package product

import (
	"encoding/json"
	"os"
	"testing"
)

func TestDumpAcceptancePayload(t *testing.T) {
	payload, err := json.Marshal(acceptanceSample())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("/tmp/acceptance_input.json", payload, 0o600); err != nil {
		t.Fatal(err)
	}
}
