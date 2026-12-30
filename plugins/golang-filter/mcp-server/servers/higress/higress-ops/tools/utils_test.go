package tools

import "testing"

func TestCreateErrorResultPreservesMessage(t *testing.T) {
	const message = "failed at 75%: missing %s"
	result, err := CreateErrorResult(message)
	if result != nil || err == nil || err.Error() != message {
		t.Fatalf("unexpected response %v, error %v", result, err)
	}
}
