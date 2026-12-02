package server

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/qing35478216/qiyworkapi/internal/auth"
	"github.com/qing35478216/qiyworkapi/internal/livecfg"
	"github.com/qing35478216/qiyworkapi/internal/upstream"
)

func TestTenantGateAcquireRelease(t *testing.T) {
	var g tenantGate

	r1, ok := g.tryAcquire("sk-a", 1)
	if !ok {
		t.Fatal("first acquire should pass")
	}
	if _, ok := g.tryAcquire("sk-a", 1); ok {
		t.Fatal("second acquire should be rejected")
	}
	if got := g.inflight("sk-a"); got != 1 {
		t.Errorf("inflight = %d want 1 (failed acquire must not leak)", got)
	}
	r1()
	if got := g.inflight("sk-a"); got != 0 {
		t.Errorf("after release inflight = %d want 0", got)
	}
	if _, ok := g.tryAcquire("sk-a", 1); !ok {
		t.Fatal("acquire after release should pass")
	}

	// 0/负数 = 不限，且 release 是空操作。
	for _, limit := range []int{0, -1} {
		rel, ok := g.tryAcquire("sk-any", limit)
		if !ok {
			t.Errorf("limit=%d should be unlimited", limit)
		}
		rel()
	}

	// 不同 key 独立计数。
	if _, ok := g.tryAcquire("sk-b", 1); !ok {
		t.Fatal("other key should have its own slot")
	}
}

func TestTenantQuotaAtHandler(t *testing.T) {
	h := NewHandler(Config{
		Pool:         testPoolWith(&auth.Auth{UID: "u1", AccessToken: "at", ExpiresAt: 9999999999}),
		Upstream:     upstream.New(),
		APIKeyValues: []string{"sk-a"},
		APIKeys:      []livecfg.APIKey{{Key: "sk-a", Name: "site-a", MaxInFlight: 1}},
	})

	entered := make(chan struct{}, 1)
	unblock := make(chan struct{})
	var hold atomic.Bool
	hold.Store(true)
	guarded := h.withAuth(func(w http.ResponseWriter, r *http.Request) {
		entered <- struct{}{}
		if hold.Load() {
			<-unblock
		}
		w.WriteHeader(http.StatusOK)
	})
	newReq := func() *http.Request {
		r := httptest.NewRequest("GET", "/v1/models", nil)
		r.Header.Set("Authorization", "Bearer sk-a")
		return r
	}

	rec1 := httptest.NewRecorder()
	go guarded(rec1, newReq())
	<-entered // 第一个已占用唯一名额

	rec2 := httptest.NewRecorder()
	guarded(rec2, newReq())
	if rec2.Code != http.StatusTooManyRequests {
		t.Fatalf("second request code = %d want 429", rec2.Code)
	}
	if got := rec2.Header().Get("Retry-After"); got != "1" {
		t.Errorf("Retry-After = %q want 1", got)
	}
	if got := h.gate.inflight("sk-a"); got != 1 {
		t.Errorf("rejected request must not change inflight, got %d", got)
	}

	hold.Store(false)
	close(unblock)
	// 等第一个完成（exit code 在 recorder 上不可观测，用 inflight 归零判定）。
	deadline := time.Now().Add(2 * time.Second)
	for h.gate.inflight("sk-a") != 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := h.gate.inflight("sk-a"); got != 0 {
		t.Fatalf("after completion inflight = %d want 0", got)
	}

	// 名额释放后恢复可通行。
	rec3 := httptest.NewRecorder()
	guarded(rec3, newReq())
	if rec3.Code != http.StatusOK {
		t.Errorf("after release code = %d want 200", rec3.Code)
	}
}
