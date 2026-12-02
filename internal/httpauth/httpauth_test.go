package httpauth

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func req(authz string) *http.Request {
	r := httptest.NewRequest("GET", "/", nil)
	if authz != "" {
		r.Header.Set("Authorization", authz)
	}
	return r
}

func TestVerifyBearer(t *testing.T) {
	cases := []struct {
		name  string
		key   string
		authz string
		want  bool
	}{
		{"空 key 放行（未启用鉴权）", "", "", true},
		{"空 key 也放行任意头", "", "Bearer whatever", true},
		{"正确 key", "sk-abc123", "Bearer sk-abc123", true},
		{"错误 key", "sk-abc123", "Bearer sk-wrong", false},
		{"缺 Authorization 头", "sk-abc123", "", false},
		{"缺 Bearer 前缀", "sk-abc123", "sk-abc123", false},
		{"前缀大小写不符（规范要求精确）", "sk-abc123", "bearer sk-abc123", false},
		{"多余空格", "sk-abc123", "Bearer  sk-abc123", false},
		{"前缀相同但内容短", "sk-abc123", "Bearer sk-abc12", false},
		{"前缀相同但内容长", "sk-abc123", "Bearer sk-abc1234", false},
		{"key 恰好是前缀", "sk-abc", "Bearer sk-abcdef", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := VerifyBearer(req(c.authz), c.key); got != c.want {
				t.Errorf("VerifyBearer(key=%q, authz=%q) = %v, want %v", c.key, c.authz, got, c.want)
			}
		})
	}
}

// TestVerifyBearerWithoutHeaderStillCompares 缺头路径不应因"提前返回"而暴露形状差异：
// 这里只验证它确实返回 false 且不 panic（常量时间的性质无法用单测断言，靠实现保证）。
func TestVerifyBearerWithoutHeaderStillCompares(t *testing.T) {
	if VerifyBearer(req(""), "any-key") {
		t.Error("missing header must not pass")
	}
}

func TestDigestIsFixedLength(t *testing.T) {
	// 不同长度输入摘要后应等长（这是常量时间比较的前提）
	if len(digest("")) != len(digest("a-much-longer-secret-value")) {
		t.Error("digest length must not depend on input length")
	}
	if len(digest("x")) != 32 {
		t.Errorf("sha256 digest length = %d, want 32", len(digest("x")))
	}
}

// TestMatchAny 多 key 匹配：命中任意一把即通过，并返回其下标。
func TestMatchAny(t *testing.T) {
	keys := []string{"sk-a", "sk-b", "sk-c"}
	cases := []struct {
		name  string
		authz string
		want  int
		ok    bool
	}{
		{"第一把", "Bearer sk-a", 0, true},
		{"第二把", "Bearer sk-b", 1, true},
		{"第三把", "Bearer sk-c", 2, true},
		{"未命中", "Bearer sk-z", -1, false},
		{"缺头", "", -1, false},
		{"缺 Bearer", "sk-a", -1, false},
		{"空 key 表", "Bearer sk-a", -1, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tbl := keys
			if c.name == "空 key 表" {
				tbl = nil
			}
			idx, ok := MatchAny(req(c.authz), tbl)
			if ok != c.ok || idx != c.want {
				t.Errorf("MatchAny(%q) = %d,%v want %d,%v", c.authz, idx, ok, c.want, c.ok)
			}
		})
	}
}
