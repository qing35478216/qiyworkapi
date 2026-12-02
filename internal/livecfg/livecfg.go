// Package livecfg 运行期可变配置的并发安全持有者。
//
// 背景：进程启动时读入的配置是普通字段（读多写零），但管理面板允许在线改配置，
// 于是少量"可热生效"的字段需要有并发安全的读写点。此处用不可变快照 + atomic 指针：
// 读方 Load 拿到一致视图，写方 Store 整体替换，无锁无数据竞争。
//
// 只承载**读路径深、热改需求强**的少数字段；池参数/排程参数等各有既有 setter
// （pool.SetBreaker、scheduler.Reconfigure 等），不重复收编到这里。
package livecfg

import (
	"sync/atomic"
	"time"
)

// APIKey 一把调用方密钥及其站点标识（多租户隔离用）。
type APIKey struct {
	Key  string
	Name string // 站点标识，写入审计/日志；空 = 未命名
	// MaxInFlight 该站点允许的最大在途请求数；<=0 = 不限。
	// 与 pool.max_in_flight（账号维度）互补：这里限的是"某个调用方别把池子占满"，
	// 超限直接 429，不进入选号/重试链路。
	MaxInFlight int
}

// Snapshot 一次读取的不可变配置视图。
type Snapshot struct {
	APIKey string // 网关/面板共同鉴权密钥；空 = 不鉴权

	// APIKeys / APIKeyValues 多站点密钥表（2026-12-02 服务器部署支持）。
	// 非空时 /v1/* 与 /status 走「任一匹配」鉴权，并把命中项的 Name 放进
	// context 供审计；APIKeyValues 与 APIKeys 等长，是预计算的 key 串，
	// 避免每请求构造切片。空时完全维持单 APIKey 行为。
	APIKeys              []APIKey
	APIKeyValues         []string
	SoftCooldown         time.Duration // 429 软冷却基数（<=0 时调用方回退内置默认）
	SanitizeFingerprints bool          // 出站请求体指纹脱敏
	RecordClientInfo     bool          // 请求日志是否记录调用来源（客户端 IP / UA）

	// 登录错峰闸门（config.login.*）：防止多个账号在短时间内批量登录，
	// 被上游风控判定为异常后整批吊销 refresh token。热生效。
	LoginMinInterval time.Duration // 两次成功登录的最小间隔；<=0 不限制
	LoginMaxPerHour  int           // 滚动 1 小时登录上限；<=0 不限制
	LoginMaxPerDay   int           // 滚动 24 小时登录上限；<=0 不限制
	LoginGuardOff    bool          // true = 完全放行（应急开关）
}

// Holder 原子持有当前快照。
type Holder struct {
	p atomic.Pointer[Snapshot]
}

// New 以初始快照构建。
func New(s Snapshot) *Holder {
	h := &Holder{}
	h.Store(s)
	return h
}

// Load 返回当前快照（Holder 为 nil 或从未 Store 时返回零值快照，调用方无需判空）。
func (h *Holder) Load() Snapshot {
	if h == nil {
		return Snapshot{}
	}
	if s := h.p.Load(); s != nil {
		return *s
	}
	return Snapshot{}
}

// Store 整体替换快照。
func (h *Holder) Store(s Snapshot) { h.p.Store(&s) }
