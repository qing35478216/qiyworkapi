package main

import (
	"strings"
	"testing"
)

func TestNormalizeAPIKeys(t *testing.T) {
	// 空表：保持单 key 行为，不报错。
	c, err := ParseConfig([]byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.APIKeys) != 0 {
		t.Errorf("empty api_keys = %v", c.APIKeys)
	}

	// 命名补全 + 显式停用跳过。
	c, err = ParseConfig([]byte(`{"api_keys":[
		{"key":" k1 ","name":"site-a"},
		{"key":"k2"},
		{"key":"k3","name":"off","enabled":false}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.APIKeys) != 2 {
		t.Fatalf("api_keys = %+v want 2", c.APIKeys)
	}
	if c.APIKeys[0].Key != "k1" || c.APIKeys[0].Name != "site-a" {
		t.Errorf("first = %+v", c.APIKeys[0])
	}
	if c.APIKeys[1].Name != "key-2" {
		t.Errorf("unnamed should default to key-N, got %q", c.APIKeys[1].Name)
	}

	// max_in_flight 负数钳 0（0 = 不限）。
	c, err = ParseConfig([]byte(`{"api_keys":[{"key":"k9","max_in_flight":-3}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if c.APIKeys[0].MaxInFlight != 0 {
		t.Errorf("negative max_in_flight should clamp to 0, got %d", c.APIKeys[0].MaxInFlight)
	}

	// 空 key 与重复 key 必须 fail fast（否则空串会被无头请求命中）。
	for _, raw := range []string{
		`{"api_keys":[{"key":"  "}]}`,
		`{"api_keys":[{"key":"dup"},{"key":"dup"}]}`,
	} {
		if _, err := ParseConfig([]byte(raw)); err == nil {
			t.Errorf("ParseConfig(%s) should fail", raw)
		}
	}
}

func TestDeployServerMode(t *testing.T) {
	c, err := ParseConfig([]byte(`{"deploy":{"mode":"server"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if c.Deploy.Mode != "server" {
		t.Fatalf("mode = %q", c.Deploy.Mode)
	}
	// 模拟活跃类任务必须关；保号类必须留。
	if c.Schedule.ActivityEnabled || c.Schedule.TravelEnabled ||
		c.Schedule.BlackcatEnabled || c.Schedule.GrowthEnabled {
		t.Errorf("server mode should disable simulated-activity tasks: %+v", c.Schedule)
	}
	if !c.Schedule.CheckinEnabled || !c.Schedule.KeepaliveEnabled {
		t.Errorf("server mode must keep checkin/keepalive: %+v", c.Schedule)
	}

	// personal 为默认，不改变任何开关。
	c, err = ParseConfig([]byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if c.Deploy.Mode != "personal" {
		t.Errorf("default mode = %q", c.Deploy.Mode)
	}
	if !c.Schedule.ActivityEnabled {
		t.Error("personal mode must keep activity enabled")
	}

	// 非法值 fail fast。
	if _, err := ParseConfig([]byte(`{"deploy":{"mode":"cloud"}}`)); err == nil ||
		!strings.Contains(err.Error(), "deploy.mode") {
		t.Errorf("invalid mode should fail with deploy.mode hint, got %v", err)
	}
}

func TestHostPlatformConfig(t *testing.T) {
	c, err := ParseConfig([]byte(`{"upstream":{"host_platform":"windows"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if c.Upstream.HostPlatform != "windows" {
		t.Errorf("host_platform = %q", c.Upstream.HostPlatform)
	}
	if _, err := ParseConfig([]byte(`{"upstream":{"host_platform":"linux"}}`)); err == nil {
		t.Error("linux override should be rejected")
	}
}
