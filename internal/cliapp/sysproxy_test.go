package cliapp

import (
	"errors"
	"strings"
	"testing"
)

// TestDisableSysProxyOwnershipGuard 验证 CLI sysproxy off 与 App.shutdown 共享
// 的所有权守卫：非本程序设置的系统代理一律不关闭，只有确认归本程序所有时才
// 调用平台关闭动作。平台动作以假函数注入，测试不触碰真实系统代理/注册表。
func TestDisableSysProxyOwnershipGuard(t *testing.T) {
	tests := []struct {
		name       string
		managed    bool
		disableErr error
		wantCode   int
		wantCalls  int
		wantLine   string
	}{
		{
			name:      "unmanaged proxy is left untouched",
			managed:   false,
			wantCode:  0,
			wantCalls: 0,
			wantLine:  "未做改动",
		},
		{
			name:      "managed proxy is disabled",
			managed:   true,
			wantCode:  0,
			wantCalls: 1,
			wantLine:  "系统代理已关闭",
		},
		{
			name:       "disable failure is reported",
			managed:    true,
			disableErr: errors.New("registry locked"),
			wantCode:   1,
			wantCalls:  1,
			wantLine:   "关闭系统代理失败",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			var lines []string
			code := disableSysProxyIfManaged(tc.managed, func() error {
				calls++
				return tc.disableErr
			}, func(s string) { lines = append(lines, s) })

			if code != tc.wantCode {
				t.Fatalf("exit = %d, want %d; lines: %v", code, tc.wantCode, lines)
			}
			if calls != tc.wantCalls {
				t.Fatalf("disable called %d times, want %d", calls, tc.wantCalls)
			}
			joined := strings.Join(lines, " ")
			if !strings.Contains(joined, tc.wantLine) {
				t.Fatalf("output %q does not contain %q", joined, tc.wantLine)
			}
		})
	}
}
