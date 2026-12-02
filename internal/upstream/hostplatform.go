// hostplatform.go 出站身份里的「宿主平台」覆盖。
//
// 背景（2026-12-02 部署评估）：身份指纹的版本、平台、UA 三者必须自洽。
// 本机 macOS 部署时按 runtime.GOOS 如实上报是对的；但把网关放到 Linux
// 服务器上供站点调用时，runtime 推导会得到「WorkBuddy 桌面端 5.12.1 +
// X-Client-Platform: linux + /v2/report 载荷 os=linux 且缺 osVersion/cpuModel」
// ——官方桌面分发包只有 macOS / Windows，这个组合在真机里根本不存在，
// 是设备侧写维度上最显眼的一处矛盾。
//
// 因此提供部署侧覆盖：服务器固定成账号签发平台的完整真机三元组，
// 与 UA 版本、X-Client-* 一起构成一套自洽指纹。默认 auto = 维持原行为。
package upstream

import (
	"runtime"
	"strings"
	"sync/atomic"
)

// 宿主平台覆盖取值。
const (
	HostPlatformAuto    = "auto"
	HostPlatformDarwin  = "darwin"
	HostPlatformWindows = "windows"
)

// hostPlatformOverride 进程级覆盖；空串表示未设置（等价 auto）。
// 用 atomic.Value 是因为 clientPlatform() / desktopHostFingerprint() 都是
// 包级无状态调用点，穿透 Client 传递会污染一串签名，而该值启动后不再变。
var hostPlatformOverride atomic.Value // string

// NormalizeHostPlatform 规范化并校验配置值：空/auto → auto，darwin/windows 原样，
// 其余返回 ok=false（调用方 fail fast，避免静默回落造成指纹与预期不符）。
func NormalizeHostPlatform(v string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", HostPlatformAuto:
		return HostPlatformAuto, true
	case HostPlatformDarwin:
		return HostPlatformDarwin, true
	case HostPlatformWindows:
		return HostPlatformWindows, true
	default:
		return "", false
	}
}

// SetHostPlatform 注入覆盖值（已规范化的 auto/darwin/windows）。auto 清除覆盖。
func SetHostPlatform(v string) {
	if v == "" || v == HostPlatformAuto {
		hostPlatformOverride.Store("")
		return
	}
	hostPlatformOverride.Store(v)
}

// hostPlatform 当前生效的宿主平台：有覆盖用覆盖，否则按运行时。
func hostPlatform() string {
	if v, ok := hostPlatformOverridden(); ok {
		return v
	}
	return runtime.GOOS
}

// hostPlatformOverridden 返回显式覆盖值；未覆盖时 ok=false。
// 与 hostPlatform 分开是必要的：auto 时 hostPlatform 返回 runtime.GOOS，
// 调用方无法区分「用户配了 darwin」与「恰好跑在 darwin」。
func hostPlatformOverridden() (string, bool) {
	v, ok := hostPlatformOverride.Load().(string)
	return v, ok && v != ""
}
