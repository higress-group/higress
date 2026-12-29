package provider

import (
	"strings"
	"testing"
)

func BenchmarkUnchangedRequest(b *testing.B) {
	body := []byte(`{"model":"gpt","messages":[{"role":"user","content":"` + strings.Repeat("a", 1<<20) + `"}]}`)
	b.ReportAllocs()
	for b.Loop() {
		out, err := ReplaceByCustomSettings(body, nil)
		if err != nil {
			b.Fatal(err)
		}
		if _, err = convertDeveloperRoleToSystem(out); err != nil {
			b.Fatal(err)
		}
	}
}
