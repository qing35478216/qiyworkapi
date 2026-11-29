package server

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/qing35478216/qiyworkapi/internal/bodyparse"
	"github.com/qing35478216/qiyworkapi/internal/prompt"
	"github.com/qing35478216/qiyworkapi/internal/session"
	"github.com/qing35478216/qiyworkapi/internal/upstream"
)

// TestBodyPipelineGolden 覆盖单次解析链路的全部关键读取与出站变换顺序。
// 顺序约束来自生产注释：tools/sessKey/turnKey/hasImage 必须在 prompt/rewriteModel
// 之前取，convID 必须在 rewriteModel 之后取。
func TestBodyPipelineGolden(t *testing.T) {
	raw := []byte(`{"model":"[global:]deepseek-v4.1-flash","stream":false,` +
		`"metadata":{"conversation_id":"conv-42"},"max_completion_tokens":1024,` +
		`"tools":[{"type":"function","function":{"name":"exec_command"}}],` +
		`"messages":[{"role":"user","content":"hello"}]}`)
	pb := bodyparse.Parse(raw)
	if !pb.Valid() {
		t.Fatal("body should parse")
	}

	model, _ := pb.Object()["model"].(string)
	if model != "[global:]deepseek-v4.1-flash" {
		t.Fatalf("model = %q", model)
	}
	if got := session.ExtractKeyFromBody(pb); got != "conv-42" {
		t.Errorf("ExtractKey = %q", got)
	}
	if got := session.ResolveConversationIDFromBody(pb); got != "conv-42" {
		t.Errorf("ResolveConversationID = %q", got)
	}
	if got := session.TurnKeyFromBody(pb); got != "u0:hello" {
		t.Errorf("TurnKey = %q", got)
	}
	tools := upstream.ToolNameAllowlistFromBody(pb)
	if tools == nil || !tools["exec_command"] {
		t.Errorf("ToolNameAllowlist = %v", tools)
	}
	if hasImagePartFromBody(pb) {
		t.Error("hasImagePart should be false")
	}
	if got := parseModelFromObject(pb.Object()); got != "[global:]deepseek-v4.1-flash" {
		t.Errorf("stat model = %q", got)
	}

	prompt.RewriteBody(pb, "GW-SYSTEM")
	rewriteModelOnBody(pb, "deepseek-v4.1-flash")
	if got := pb.Object()["model"]; got != "deepseek-v4.1-flash" {
		t.Errorf("model after rewrite = %v", got)
	}
	convID := session.ResolveConversationIDFromBody(pb)

	attempt := pb.Clone()
	upstream.PrepareBodyOnBody(attempt, true, nil, nil)
	upstream.InjectPromptCacheKeyOnBody(attempt, "uid-12345678-abcd", convID)
	out := attempt.Bytes()

	var got map[string]any
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("outbound body invalid: %v", err)
	}
	if got["stream"] != true {
		t.Errorf("stream = %v", got["stream"])
	}
	if got["model"] != "deepseek-v4.1-flash" {
		t.Errorf("outbound model = %v", got["model"])
	}
	if _, ok := got["max_completion_tokens"]; ok {
		t.Error("max_completion_tokens alias should be removed")
	}
	if got["max_tokens"] != float64(1024) {
		t.Errorf("max_tokens = %v", got["max_tokens"])
	}
	opts, _ := got["stream_options"].(map[string]any)
	if opts["include_usage"] != true {
		t.Errorf("stream_options = %v", opts)
	}
	key, _ := got["prompt_cache_key"].(string)
	if !strings.HasPrefix(key, "wb2a-uid-1234-") {
		t.Errorf("prompt_cache_key = %q", key)
	}
	msgs, _ := got["messages"].([]any)
	if len(msgs) != 2 {
		t.Fatalf("messages len = %d", len(msgs))
	}
	first, _ := msgs[0].(map[string]any)
	if first["role"] != "system" || first["content"] != "GW-SYSTEM" {
		t.Errorf("first message = %v", first)
	}

	// Clone 隔离：出站改写不能污染基线（否则第二次重试会带着上一次的中间态）。
	if _, ok := pb.Object()["prompt_cache_key"]; ok {
		t.Error("Clone leaked cache key into baseline")
	}
	if pb.Object()["stream"] != false {
		t.Error("Clone leaked stream=true into baseline")
	}
	if !bytesEqual(pb.Raw(), raw) {
		t.Error("baseline raw bytes changed")
	}
}

// TestBodyPipelineLegacyAPI 保证旧函数式 API 与 FromBody 变体给出一致结果
// （未切主的 panel / blackcat / 旧调用方仍走这些入口）。
func TestBodyPipelineLegacyAPI(t *testing.T) {
	cases := []string{
		`{"model":"m","messages":[{"role":"user","content":"hi"}]}`,
		`{"metadata":{"conversationId":"c1"},"messages":[{"role":"user","content":"x"}]}`,
		`{"messages":[{"role":"user","content":[{"type":"text","text":"a"},{"type":"image_url","image_url":{"url":"http://x/y"}}]}]}`,
		`{broken`,
		``,
	}
	for _, raw := range cases {
		b := bodyparse.Parse([]byte(raw))
		if got, want := session.ExtractKey([]byte(raw)), session.ExtractKeyFromBody(b); got != want {
			t.Errorf("ExtractKey(%q) = %q, FromBody = %q", raw, want, got)
		}
		if got, want := session.TurnKey([]byte(raw)), session.TurnKeyFromBody(b); got != want {
			t.Errorf("TurnKey(%q) = %q, FromBody = %q", raw, want, got)
		}
		if got, want := session.ResolveConversationID([]byte(raw)), session.ResolveConversationIDFromBody(b); got != want {
			t.Errorf("ResolveConversationID(%q) = %q, FromBody = %q", raw, want, got)
		}
		if got, want := hasImagePart([]byte(raw)), hasImagePartFromBody(b); got != want {
			t.Errorf("hasImagePart(%q) = %v, FromBody = %v", raw, want, got)
		}
	}
}

func bytesEqual(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
