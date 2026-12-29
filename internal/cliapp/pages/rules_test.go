package pages

import (
	"testing"

	"github.com/SnishaperTeam/snishaper-core/proxy"
)

func TestFilterRuleGroupsModesSourcesAndSearch(t *testing.T) {
	groups := []proxy.SiteGroup{
		{ID: "1", Name: "Google", Website: "google", Mode: "mitm", Domains: []string{"google.com"}},
		{ID: "2", Name: "YouTube", Website: "google", Mode: "tls-rf", Domains: []string{"youtube.com"}},
		{ID: "3", Name: "Custom", Website: "example", Mode: "", Domains: []string{"example.org"}},
		{ID: "4", Name: "Modified", Website: "example", Mode: "transparent", Domains: []string{"example.net"}},
	}
	layers := map[string]string{"1": "default", "2": "default", "3": "user", "4": "override"}

	cases := []struct {
		name   string
		mode   string
		source string
		search string
		want   int
	}{
		{"all", "ALL", "all", "", 4},
		{"mitm", "MITM", "all", "", 1},
		{"tls-rf", "TLS-RF", "all", "", 1},
		{"transparent", "TRANSPARENT", "all", "", 1},
		{"default source", "ALL", "default", "", 2},
		{"user source", "ALL", "user", "", 1},
		{"override source", "ALL", "override", "", 1},
		{"search", "ALL", "all", "youtube", 1},
		{"search and source", "ALL", "user", "google", 0},
	}
	for _, tc := range cases {
		got := filterRuleGroups(groups, layers, tc.mode, tc.source, tc.search)
		if len(got) != tc.want {
			t.Errorf("%s: got %d groups, want %d", tc.name, len(got), tc.want)
		}
	}
	if got := effectiveRuleMode(""); got != "DIRECT" {
		t.Errorf("empty mode effective = %q, want DIRECT", got)
	}
}
