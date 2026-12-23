package cliapp

import (
	"reflect"
	"testing"
)

func TestSplitCommandArgs(t *testing.T) {
	cases := []struct {
		line string
		want []string
	}{
		{`sites add '{"name":"示例", "mode":"direct"}'`, []string{"sites", "add", `{"name":"示例", "mode":"direct"}`}},
		{`dns add '{"name":"CF","url":"https://1.1.1.1/dns-query","enabled":true}'`, []string{"dns", "add", `{"name":"CF","url":"https://1.1.1.1/dns-query","enabled":true}`}},
		{`tun config '{"mtu": 9000}'`, []string{"tun", "config", `{"mtu": 9000}`}},
		{`sub add "https://example.com/sub?a=1&b=2" "my sub"`, []string{"sub", "add", "https://example.com/sub?a=1&b=2", "my sub"}},
		{`   `, nil},
	}
	for _, tc := range cases {
		got := splitCommandArgs(tc.line)
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("splitCommandArgs(%q) = %#v, want %#v", tc.line, got, tc.want)
		}
	}
}
