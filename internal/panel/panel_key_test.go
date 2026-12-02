package panel

import (
	"testing"

	"github.com/qing35478216/qiyworkapi/internal/livecfg"
)

// TestPanelKeyPriority 面板密钥优先级：独立 PanelKey > Live 快照 > 静态 APIKey。
// 独立密钥的意义：站点拿到的 api_keys 只能调 /v1，打不开 /panel/——
// 站点 key 泄露不等于配置失守。
func TestPanelKeyPriority(t *testing.T) {
	live := livecfg.New(livecfg.Snapshot{APIKey: "live-key"})

	cases := []struct {
		name string
		cfg  Config
		want string
	}{
		{"独立面板密钥优先于一切", Config{APIKey: "main", PanelKey: "panel", Live: live}, "panel"},
		{"无独立密钥时用 Live（热改生效）", Config{APIKey: "main", Live: live}, "live-key"},
		{"无 Live 时回落静态 api_key", Config{APIKey: "main"}, "main"},
		{"全空 = 不鉴权", Config{}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := &Panel{cfg: c.cfg}
			if got := p.apiKey(); got != c.want {
				t.Errorf("apiKey = %q want %q", got, c.want)
			}
		})
	}
}
