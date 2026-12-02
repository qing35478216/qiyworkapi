// tenant_gate.go 按调用方（api_keys[].name 对应的一把 key）限制在途请求数。
//
// 为什么需要它：账号池的 pool.max_in_flight 是"每个账号最多几个在途"，
// 它保证不了"某个站点别把整个池子占满"。多站点共享部署时，一个突发流量的
// 站点可以把全部账号的额度吃光，其余站点只能拿到「无可用账号」的 429。
// 这里在鉴权层按 key 做并发闸门，超限直接拒绝，不进入选号/轮换链路。
//
// 为什么用并发而不是 RPM：上游真实瓶颈是并发（账号数 × max_in_flight），
// 并发闸门不需要滑动窗口、不依赖时钟、也不会在窗口边界误判；RPM 若要加，
// 应另做令牌桶，而不是把两套语义塞进一个字段。
package server

import (
	"sync"
	"sync/atomic"
)

// tenantGate 每把 key 一个计数器的并发闸门。
//
// 计数器按 key 值（不是 name）索引：name 允许重复，key 在配置层已保证唯一。
// key 数量是个位数，条目常驻可接受；配置删 key 后残留的计数器为 0，
// 不占实质资源（如需清理可在配置热重载时做，当前不做，避免误删在途计数）。
type tenantGate struct {
	m sync.Map // key string -> *atomic.Int64
}

func (g *tenantGate) counter(key string) *atomic.Int64 {
	if v, ok := g.m.Load(key); ok {
		return v.(*atomic.Int64)
	}
	v, _ := g.m.LoadOrStore(key, new(atomic.Int64))
	return v.(*atomic.Int64)
}

// tryAcquire 尝试占用一个名额。
//
// limit<=0 视为不限：直接返回空 release，调用方无需分支。
// 返回 false 时不会改变计数（先加后减，保证失败路径无泄漏）。
func (g *tenantGate) tryAcquire(key string, limit int) (release func(), ok bool) {
	if limit <= 0 {
		return func() {}, true
	}
	c := g.counter(key)
	if c.Add(1) > int64(limit) {
		c.Add(-1)
		return nil, false
	}
	return func() { c.Add(-1) }, true
}

// inflight 返回当前在途数（供测试/观测）。
func (g *tenantGate) inflight(key string) int64 {
	if v, ok := g.m.Load(key); ok {
		return v.(*atomic.Int64).Load()
	}
	return 0
}
