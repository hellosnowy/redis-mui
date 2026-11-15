package redis

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"redis-mui/internal/model"
)

// TestCreateNewKeyAtomicRequiresIsolatedRedis 需要显式传入隔离 Redis 地址，避免触碰用户数据。
func TestCreateNewKeyAtomicRequiresIsolatedRedis(t *testing.T) {
	addr := os.Getenv("REDIS_MUI_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set REDIS_MUI_TEST_REDIS_ADDR to an isolated Redis instance")
	}

	host, portText, found := strings.Cut(addr, ":")
	if !found {
		t.Fatalf("invalid REDIS_MUI_TEST_REDIS_ADDR %q", addr)
	}
	port, parseErr := strconv.Atoi(portText)
	if parseErr != nil || port < 1 || port > 65535 {
		t.Fatalf("invalid REDIS_MUI_TEST_REDIS_ADDR %q", addr)
	}

	cw, err := NewClientWrapper(model.ConnectionConfig{
		Name: "isolated create-key test",
		Mode: model.ModeStandalone,
		Host: host,
		Port: port,
	}, nil)
	if err != nil {
		t.Fatalf("connect isolated Redis: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	prefix := fmt.Sprintf("redis-mui:create-test:%d:", time.Now().UnixNano())
	var keys []string
	addKey := func(suffix string) string {
		key := prefix + suffix
		keys = append(keys, key)
		return key
	}
	t.Cleanup(func() {
		if len(keys) > 0 && cw.client != nil {
			_ = cw.client.Del(context.Background(), keys...).Err()
		}
		cw.Close()
	})

	cases := []struct {
		name  string
		kind  model.KeyType
		extra string
		value string
	}{
		{name: "string", kind: model.KeyTypeString, value: "string-value"},
		{name: "hash", kind: model.KeyTypeHash, extra: "field", value: "hash-value"},
		{name: "list", kind: model.KeyTypeList, value: "list-value"},
		{name: "set", kind: model.KeyTypeSet, value: "set-value"},
		{name: "zset", kind: model.KeyTypeZSet, extra: "2.5", value: "zset-value"},
		{name: "stream", kind: model.KeyTypeStream, extra: "field", value: "stream-value"},
	}

	for _, tc := range cases {
		t.Run("create/"+tc.name, func(t *testing.T) {
			key := addKey("create:" + tc.name)
			if err := cw.CreateNewKey(ctx, key, tc.kind, 60, tc.extra, tc.value); err != nil {
				t.Fatalf("CreateNewKey: %v", err)
			}
			gotType, err := cw.client.Type(ctx, key).Result()
			if err != nil {
				t.Fatalf("TYPE: %v", err)
			}
			if gotType != string(tc.kind) {
				t.Fatalf("TYPE = %q, want %q", gotType, tc.kind)
			}
			ttl, err := cw.client.TTL(ctx, key).Result()
			if err != nil || ttl <= 0 || ttl > 60*time.Second {
				t.Fatalf("TTL = %v, %v; want positive and at most 60s", ttl, err)
			}
		})
	}

	for _, tc := range cases {
		t.Run("preserve-conflict/"+tc.name, func(t *testing.T) {
			key := addKey("conflict:" + tc.name)
			if err := cw.client.HSet(ctx, key, "original", "preserve-me").Err(); err != nil {
				t.Fatalf("seed key: %v", err)
			}
			if err := cw.client.Expire(ctx, key, 120*time.Second).Err(); err != nil {
				t.Fatalf("seed TTL: %v", err)
			}
			beforeTTL, err := cw.client.PTTL(ctx, key).Result()
			if err != nil {
				t.Fatalf("read seed TTL: %v", err)
			}

			createErr := cw.CreateNewKey(ctx, key, tc.kind, 30, tc.extra, tc.value)
			if createErr == nil || !strings.Contains(createErr.Error(), "已存在") {
				t.Fatalf("expected clear existing-key error, got %v", createErr)
			}
			gotType, err := cw.client.Type(ctx, key).Result()
			if err != nil || gotType != "hash" {
				t.Fatalf("existing TYPE changed to %q, err=%v", gotType, err)
			}
			fields, err := cw.client.HGetAll(ctx, key).Result()
			if err != nil || len(fields) != 1 || fields["original"] != "preserve-me" {
				t.Fatalf("existing hash changed to %#v, err=%v", fields, err)
			}
			afterTTL, err := cw.client.PTTL(ctx, key).Result()
			if err != nil || afterTTL <= 0 || afterTTL > beforeTTL || beforeTTL-afterTTL > 300*time.Millisecond {
				t.Fatalf("existing TTL changed: before=%v after=%v err=%v", beforeTTL, afterTTL, err)
			}
		})
	}

	t.Run("concurrent-create-only-one-wins", func(t *testing.T) {
		key := addKey("concurrent")
		start := make(chan struct{})
		errs := make(chan error, 2)
		var wg sync.WaitGroup
		for _, value := range []string{"first", "second"} {
			wg.Add(1)
			go func(value string) {
				defer wg.Done()
				<-start
				errs <- cw.CreateNewKey(ctx, key, model.KeyTypeString, 0, "", value)
			}(value)
		}
		close(start)
		wg.Wait()
		close(errs)
		created, conflicted := 0, 0
		for createErr := range errs {
			switch {
			case createErr == nil:
				created++
			case strings.Contains(createErr.Error(), "已存在"):
				conflicted++
			default:
				t.Fatalf("unexpected concurrent create error: %v", createErr)
			}
		}
		if created != 1 || conflicted != 1 {
			t.Fatalf("successful creates=%d, conflicts=%d; want one of each", created, conflicted)
		}
		value, err := cw.client.Get(ctx, key).Result()
		if err != nil || (value != "first" && value != "second") {
			t.Fatalf("concurrent winner value = %q, err=%v", value, err)
		}
	})

	t.Run("reject-invalid-input-before-write", func(t *testing.T) {
		cases := []struct {
			name  string
			kind  model.KeyType
			ttl   int64
			extra string
		}{
			{name: "ttl", kind: model.KeyTypeString, ttl: -2},
			{name: "ttl-overflow", kind: model.KeyTypeString, ttl: int64(^uint64(0) >> 1)},
			{name: "zset-nan", kind: model.KeyTypeZSet, ttl: 0, extra: "NaN"},
			{name: "zset-infinity", kind: model.KeyTypeZSet, ttl: 0, extra: "+Inf"},
			{name: "unsupported", kind: model.KeyType("module"), ttl: 0},
		}
		for _, tc := range cases {
			key := addKey("invalid:" + tc.name)
			if err := cw.CreateNewKey(ctx, key, tc.kind, tc.ttl, tc.extra, "value"); err == nil {
				t.Errorf("%s: expected input validation error", tc.name)
			}
			exists, err := cw.client.Exists(ctx, key).Result()
			if err != nil || exists != 0 {
				t.Errorf("%s: key unexpectedly exists (exists=%d, err=%v)", tc.name, exists, err)
			}
		}
	})

	t.Run("expiry-denial-does-not-leave-key", func(t *testing.T) {
		username := fmt.Sprintf("redis-mui-test-%d", time.Now().UnixNano())
		password := fmt.Sprintf("p-%d", time.Now().UnixNano())
		if err := cw.client.Do(ctx, "ACL", "SETUSER", username, "reset", "on", ">"+password,
			"~"+prefix+"*", "+exists", "+@write", "+eval", "-expire").Err(); err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "unknown command `acl`") {
				t.Skip("isolated Redis does not support ACL; EXPIRE-denial case requires Redis 6 or later")
			}
			t.Fatalf("create temporary ACL user: %v", err)
		}
		t.Cleanup(func() { _ = cw.client.Do(context.Background(), "ACL", "DELUSER", username).Err() })

		restricted, err := NewClientWrapper(model.ConnectionConfig{
			Name:     "isolated create-key ACL test",
			Mode:     model.ModeStandalone,
			Host:     host,
			Port:     port,
			Username: username,
			Password: password,
		}, nil)
		if err != nil {
			t.Fatalf("connect using temporary ACL user: %v", err)
		}
		t.Cleanup(restricted.Close)

		key := addKey("acl-expiry-denied")
		if err := restricted.CreateNewKey(ctx, key, model.KeyTypeString, 30, "", "value"); err == nil {
			t.Fatal("expected denied EXPIRE to reject creation")
		}
		exists, err := cw.client.Exists(ctx, key).Result()
		if err != nil || exists != 0 {
			t.Fatalf("key remained after denied EXPIRE (exists=%d, err=%v)", exists, err)
		}
	})

	t.Run("read-only-remains-enforced", func(t *testing.T) {
		cw.Config.ReadOnly = true
		defer func() { cw.Config.ReadOnly = false }()
		key := addKey("readonly")
		if err := cw.CreateNewKey(ctx, key, model.KeyTypeString, 0, "", "value"); err == nil {
			t.Fatal("read-only client unexpectedly created a key")
		}
		exists, err := cw.client.Exists(ctx, key).Result()
		if err != nil || exists != 0 {
			t.Fatalf("read-only key unexpectedly exists (exists=%d, err=%v)", exists, err)
		}
	})
}
