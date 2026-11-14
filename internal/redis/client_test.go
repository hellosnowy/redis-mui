package redis

import (
	"context"
	"testing"

	"redis-mui/internal/model"
)

// TestParseInfoOutput 验证 Redis INFO 多分段文本解析及命中率、DB 键统计提取
func TestParseInfoOutput(t *testing.T) {
	rawInfo := `# Server
redis_version:7.4.1
redis_mode:standalone
os:Linux 6.6 x86_64
process_id:1234
uptime_in_seconds:86400
uptime_in_days:1

# Clients
connected_clients:18
blocked_clients:2

# Memory
used_memory_human:12.50M
used_memory_peak_human:24.00M
mem_fragmentation_ratio:1.12

# Stats
total_connections_received:5000
total_commands_processed:120000
instantaneous_ops_per_sec:350
keyspace_hits:800
keyspace_misses:200

# Replication
role:master
connected_slaves:2

# Keyspace
db0:keys=125,expires=10,avg_ttl=36000
db2:keys=40,expires=0,avg_ttl=0
`

	status, dbMap := ParseInfoOutput(rawInfo)
	if status.RedisVersion != "7.4.1" || status.RedisMode != "standalone" {
		t.Fatalf("版本或模式解析错误: %+v", status)
	}
	if status.ConnectedClients != 18 || status.InstantaneousOpsPerSec != 350 {
		t.Fatalf("客户端或 QPS 解析错误: %+v", status)
	}
	if status.HitRatePercent != "80.00%" {
		t.Fatalf("期望命中率 80.00%%，实际得到 %s", status.HitRatePercent)
	}
	if dbMap[0] != 125 || dbMap[2] != 40 {
		t.Fatalf("DB 键数量映射不正确: %#v", dbMap)
	}
	if len(status.KeyspaceStats) != 2 {
		t.Fatalf("期望解析出 2 个 Keyspace DB 统计，实际得到 %d", len(status.KeyspaceStats))
	}
}

// TestExecLogCollectorAndReadOnly 验证命令日志环形队列淘汰逻辑与只读连接写入拦截
func TestExecLogCollectorAndReadOnly(t *testing.T) {
	collector := NewExecLogCollector(2)
	collector.Append(model.ExecLogEntry{Command: "PING 1"})
	collector.Append(model.ExecLogEntry{Command: "PING 2"})
	collector.Append(model.ExecLogEntry{Command: "PING 3"})

	snap := collector.Snapshot()
	if len(snap) != 2 || snap[0].Command != "PING 3" || snap[1].Command != "PING 2" {
		t.Fatalf("环形日志快照不符合预期: %#v", snap)
	}

	cw := &ClientWrapper{
		Config: model.ConnectionConfig{
			Name:     "Prod-ReadOnly",
			ReadOnly: true,
		},
	}
	if err := cw.SetStringValue(context.Background(), "k1", "v1"); err == nil {
		t.Fatal("只读连接应当拒绝 SetStringValue 写操作")
	}
}
