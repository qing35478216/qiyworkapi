// Package bodyparse 持有一次请求体的单次 JSON 解析结果，供全链路读取与改写共用。
//
// 背景：chat 请求体此前在入站到出站的链路上被 json.Unmarshal 12 次、
// json.Marshal 5 次（handler peek / ToolNameAllowlist / newChatStat / ExtractKey /
// TurnKey / hasImagePart / prompt.Rewrite / rewriteModel / ResolveConversationID /
// PrepareBody / InjectPromptCacheKey / ensureConsoleSystem）。对 8k token 的 prompt
// 而言这是纯 CPU 与 GC 浪费，且直接摊在首字节延迟上。
//
// Body 把"解析"与"变换"解耦：Parse 一次，各步骤只读写同一份 map，最后 Bytes 一次。
// 旧的函数式 API 全部保留为 wrapper（内部 Parse + 调 FromBody 变体），因此未切主的
// 调用方（panel/blackcat/旧测试）行为零漂移。
//
// rawMessages 单独保留原始 messages 字节：TurnKey 的非文本 part 签名取的是
// 原始 JSON 字节的 sha256，若从 map 重新 marshal 会得到不同摘要、造成轮键漂移。
package bodyparse

import "encoding/json"

// Body 是单次解析后的请求体。零值可用（Valid=false，Bytes 返回原始字节）。
type Body struct {
	raw         []byte
	obj         map[string]any
	rawMessages json.RawMessage
	valid       bool
}

// Parse 解析请求体。坏 JSON / 空 body 不报错，Valid() 为 false，
// 后续 Bytes() 原样返回输入——与旧链路"坏 body 不二次错误化"一致。
func Parse(raw []byte) *Body {
	b := &Body{raw: raw}
	if len(raw) == 0 {
		return b
	}
	if err := json.Unmarshal(raw, &b.obj); err != nil {
		return b
	}
	b.valid = true
	// 轻量二次扫描：只定位 messages 的原始字节，其余字段由 RawMessage 跳过解析。
	var probe struct {
		Messages json.RawMessage `json:"messages"`
	}
	if json.Unmarshal(raw, &probe) == nil && len(probe.Messages) > 0 {
		b.rawMessages = probe.Messages
	}
	return b
}

// Valid 报告 JSON 是否解析成功。
func (b *Body) Valid() bool { return b != nil && b.valid }

// Raw 返回最初传入的字节（不做任何改写）。
func (b *Body) Raw() []byte {
	if b == nil {
		return nil
	}
	return b.raw
}

// Object 返回可写的解析结果。坏 body 返回 nil——调用方应先判 Valid()。
func (b *Body) Object() map[string]any {
	if b == nil {
		return nil
	}
	return b.obj
}

// RawMessages 返回原始 messages 数组字节（可能为 nil）。
func (b *Body) RawMessages() json.RawMessage {
	if b == nil {
		return nil
	}
	return b.rawMessages
}

// Bytes 序列化当前解析结果；序列化失败时回退原始字节（与旧链路一致）。
func (b *Body) Bytes() []byte {
	if b == nil || !b.valid {
		return b.Raw()
	}
	out, err := json.Marshal(b.obj)
	if err != nil {
		return b.Raw()
	}
	return out
}

// Clone 深拷贝一份，供轮转重试隔离：每次重试从同一基线出发，
// 与旧链路"每次从同一份 body 字节重新解析"语义一致。
func (b *Body) Clone() *Body {
	if b == nil {
		return nil
	}
	c := &Body{raw: b.raw, rawMessages: b.rawMessages, valid: b.valid}
	if b.obj != nil {
		c.obj = cloneObject(b.obj)
	}
	return c
}

func cloneObject(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = cloneValue(v)
	}
	return out
}

func cloneValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		return cloneObject(x)
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = cloneValue(e)
		}
		return out
	default:
		return v
	}
}
