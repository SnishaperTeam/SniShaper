package app

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestParseGFWListPayloadPlain(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 150; i++ {
		sb.WriteString("domain")
		sb.WriteString(string(rune('a' + i%26)))
		sb.WriteString(string(rune('a' + (i/26)%26)))
		sb.WriteString(".example\n")
	}
	domains := parseGFWListPayload([]byte(sb.String()))
	if len(domains) != 150 {
		t.Fatalf("got %d domains, want 150", len(domains))
	}
}

func TestParseGFWListPayloadBase64(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 120; i++ {
		sb.WriteString("||site")
		sb.WriteString(string(rune('a' + i%26)))
		sb.WriteString(string(rune('a' + (i/26)%26)))
		sb.WriteString(".example^\n")
	}
	encoded := base64.StdEncoding.EncodeToString([]byte("[AutoProxy]\n! comment\n" + sb.String()))
	domains := parseGFWListPayload([]byte(encoded))
	if len(domains) != 120 {
		t.Fatalf("got %d domains, want 120", len(domains))
	}
	for _, d := range domains {
		if !strings.HasSuffix(d, ".example") {
			t.Fatalf("unexpected domain %q", d)
		}
	}
}
