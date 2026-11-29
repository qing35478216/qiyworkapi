package bodyparse

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestParseBadBodyFallsBack(t *testing.T) {
	for _, raw := range [][]byte{nil, {}, []byte(`{broken`), []byte(`null`)} {
		b := Parse(raw)
		if len(raw) > 0 && !bytes.Equal(raw, []byte(`null`)) && b.Valid() {
			t.Errorf("Parse(%q) unexpectedly valid", raw)
		}
		if !bytes.Equal(b.Bytes(), raw) {
			t.Errorf("Bytes() = %q, want raw %q", b.Bytes(), raw)
		}
	}
}

func TestCloneIsDeepAndIndependent(t *testing.T) {
	raw := []byte(`{"model":"m","messages":[{"role":"user","content":"hi"}],"nested":{"k":["a"]}}`)
	b := Parse(raw)
	c := b.Clone()
	msg := c.Object()["messages"].([]any)[0].(map[string]any)
	msg["content"] = "changed"
	c.Object()["nested"].(map[string]any)["k"].([]any)[0] = "changed"

	if got := b.Object()["messages"].([]any)[0].(map[string]any)["content"]; got != "hi" {
		t.Errorf("clone mutated original message: %v", got)
	}
	if got := b.Object()["nested"].(map[string]any)["k"].([]any)[0]; got != "a" {
		t.Errorf("clone mutated original nested slice: %v", got)
	}
	if !bytes.Equal(b.Bytes(), mustCanonical(t, raw)) {
		t.Errorf("original body changed after clone: %s", b.Bytes())
	}
}

func TestRawMessagesPreservesOriginalBytes(t *testing.T) {
	raw := []byte(`{"messages": [ { "role":"user", "content":[{"type":"text","text":"x"}] } ], "model":"m"}`)
	b := Parse(raw)
	got := string(b.RawMessages())
	if !bytes.Contains([]byte(got), []byte(`"role":"user"`)) {
		t.Fatalf("raw messages lost: %q", got)
	}
	// 原始字节包含空格与字段顺序，不能被 marshal 重写——轮级/粘性键依赖它。
	if !bytes.Contains([]byte(got), []byte(`{ "role"`)) {
		t.Errorf("raw messages were re-marshaled: %q", got)
	}
}

func mustCanonical(t *testing.T, raw []byte) []byte {
	t.Helper()
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(obj)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
