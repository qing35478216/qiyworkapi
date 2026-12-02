package upstream

import (
	"runtime"
	"testing"
)

func TestNormalizeHostPlatform(t *testing.T) {
	cases := map[string]string{
		"":        HostPlatformAuto,
		"auto":    HostPlatformAuto,
		" AUTO ":  HostPlatformAuto,
		"darwin":  HostPlatformDarwin,
		"Windows": HostPlatformWindows,
	}
	for in, want := range cases {
		got, ok := NormalizeHostPlatform(in)
		if !ok || got != want {
			t.Errorf("Normalize(%q) = %q,%v want %q,true", in, got, ok, want)
		}
	}
	if _, ok := NormalizeHostPlatform("linux"); ok {
		t.Error("linux 不应被接受为覆盖值：官方桌面分发包只有 darwin/windows")
	}
	if _, ok := NormalizeHostPlatform("win32"); ok {
		t.Error("win32 是载荷字段值，不是配置取值")
	}
}

func TestHostPlatformOverrideDrivesClientIdentity(t *testing.T) {
	t.Cleanup(func() { SetHostPlatform(HostPlatformAuto) })

	SetHostPlatform(HostPlatformWindows)
	if got := clientPlatform(); got != "windows" {
		t.Errorf("clientPlatform = %q want windows", got)
	}
	fp := desktopHostFingerprint()
	if fp["os"] != "win32" || fp["arch"] != "x64" || fp["osVersion"] == nil {
		t.Errorf("windows fingerprint = %v", fp)
	}

	SetHostPlatform(HostPlatformDarwin)
	if got := clientPlatform(); got != "macos" {
		t.Errorf("clientPlatform = %q want macos", got)
	}
	fp = desktopHostFingerprint()
	if fp["os"] != "darwin" || fp["arch"] != "arm64" || fp["cpuModel"] != "Apple M1 Pro" {
		t.Errorf("darwin fingerprint = %v", fp)
	}

	// auto 必须回到运行时语义（本机 darwin → macos）。
	SetHostPlatform(HostPlatformAuto)
	want := runtime.GOOS
	switch want {
	case "darwin":
		want = "macos"
	}
	if got := clientPlatform(); got != want {
		t.Errorf("auto clientPlatform = %q want %q", got, want)
	}
}
