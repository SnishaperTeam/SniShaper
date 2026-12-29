package pages

import (
	"reflect"
	"testing"
)

func TestPageOrderMatchesWebViewSidebar(t *testing.T) {
	want := []string{
		"dashboard", "proxies", "subscriptions", "rules", "routing",
		"dns", "evolution", "logs", "connections", "settings", "about",
	}
	var got []string
	for _, p := range All(nil, nil) {
		got = append(got, p.Key)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("page order = %v, want %v", got, want)
	}
}

func TestFormatBytes(t *testing.T) {
	cases := []struct {
		in   int64
		want string
	}{
		{0, "0 B"},
		{512, "512 B"},
		{2048, "2.0 KiB"},
		{3 * 1024 * 1024, "3.0 MiB"},
	}
	for _, tc := range cases {
		if got := FormatBytes(tc.in); got != tc.want {
			t.Errorf("FormatBytes(%d) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
