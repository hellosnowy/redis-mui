package redis

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"redis-mui/internal/model"
	"redis-mui/internal/util"
)

// ClientWrapper 封装单个 Redis 连接会话（支持单机、哨兵、集群模式、SSH 隧道、多 DB 切换与命令审计）
type ClientWrapper struct {
	// mu 保护客户端重连与 DB 切换的互斥锁
	mu sync.Mutex
	// Config 当前连接的静态配置
	Config model.ConnectionConfig
	// CurrentDB 当前选中的逻辑数据库索引（0~15，集群模式下恒为 0）
	CurrentDB int
	// client 底层 go-redis 通用客户端接口
	client goredis.UniversalClient
	// sshTunnel 若启用了 SSH 隧道，保存对应的跳板机连接实例
	sshTunnel *SSHTunnel
	// logCollector 全局命令执行日志收集器
	logCollector *ExecLogCollector
}

// NewClientWrapper 根据连接配置建立底层连接（含可选的 SSH 隧道与 TLS 配置）并返回封装实例
func NewClientWrapper(cfg model.ConnectionConfig, collector *ExecLogCollector) (*ClientWrapper, error) {
	cw := &ClientWrapper{
		Config:       cfg,
		CurrentDB:    cfg.DefaultDB,
		logCollector: collector,
	}
	if cfg.Mode == model.ModeCluster {
		cw.CurrentDB = 0
	}
	if err := cw.reconnectUnlocked(cw.CurrentDB); err != nil {
		cw.Close()
		return nil, err
	}
	return cw, nil
}

// reconnectUnlocked 在已持有互斥锁的前提下，使用指定 DB 索引重建底层 UniversalClient
func (cw *ClientWrapper) reconnectUnlocked(db int) error {
	if cw.client != nil {
		_ = cw.client.Close()
		cw.client = nil
	}
	if cw.sshTunnel != nil {
		_ = cw.sshTunnel.Close()
		cw.sshTunnel = nil
	}

	cfg := cw.Config
	var addrs []string
	if cfg.ClusterAddrs != "" {
		for _, part := range strings.Split(cfg.ClusterAddrs, ",") {
			trimmed := strings.TrimSpace(part)
			if trimmed != "" {
				addrs = append(addrs, trimmed)
			}
		}
	}
	port := cfg.Port
	if port <= 0 {
		port = 6379
	}
	primaryAddr := net.JoinHostPort(cfg.Host, strconv.Itoa(port))
	if len(addrs) == 0 || cfg.Mode == model.ModeStandalone {
		addrs = []string{primaryAddr}
	}

	tlsCfg, err := BuildTLSConfig(cfg.TLS, cfg.Host)
	if err != nil {
		return err
	}

	opts := &goredis.UniversalOptions{
		Addrs:            addrs,
		Username:         cfg.Username,
		Password:         cfg.Password,
		DB:               db,
		DialTimeout:      6 * time.Second,
		ReadTimeout:      8 * time.Second,
		WriteTimeout:     8 * time.Second,
		TLSConfig:        tlsCfg,
		DisableIndentity: true,
	}

	if cfg.Mode == model.ModeSentinel {
		opts.MasterName = cfg.SentinelMaster
		opts.SentinelPassword = cfg.SentinelPassword
	}

	if cfg.SSH.Enabled {
		tunnel, err := DialSSHTunnel(cfg.SSH)
		if err != nil {
			return err
		}
		cw.sshTunnel = tunnel
		opts.Dialer = tunnel.DialContext
	}

	cli := goredis.NewUniversalClient(opts)
	if cw.logCollector != nil {
		cli.AddHook(NewCommandLogHook(cfg.Name, func() int {
			return cw.CurrentDB
		}, cw.logCollector))
	}

	cw.client = cli
	cw.CurrentDB = db
	return nil
}

// TestConnection 测试给定连接配置是否可成功建立连接并通过 PING 校验
func TestConnection(ctx context.Context, cfg model.ConnectionConfig) (time.Duration, error) {
	start := time.Now()
	cw, err := NewClientWrapper(cfg, nil)
	if err != nil {
		return 0, err
	}
	defer cw.Close()

	if err := cw.client.Ping(ctx).Err(); err != nil {
		return 0, err
	}
	return time.Since(start), nil
}

// SelectDB 切换到指定的逻辑数据库（0~15），集群模式固定使用 DB0
func (cw *ClientWrapper) SelectDB(ctx context.Context, db int) error {
	cw.mu.Lock()
	defer cw.mu.Unlock()

	if cw.Config.Mode == model.ModeCluster {
		cw.CurrentDB = 0
		return nil
	}
	if db == cw.CurrentDB && cw.client != nil {
		return nil
	}
	if err := cw.reconnectUnlocked(db); err != nil {
		return err
	}
	return cw.client.Ping(ctx).Err()
}

// Close 释放 Redis 连接池与 SSH 隧道资源
func (cw *ClientWrapper) Close() {
	cw.mu.Lock()
	defer cw.mu.Unlock()

	if cw.client != nil {
		_ = cw.client.Close()
		cw.client = nil
	}
	if cw.sshTunnel != nil {
		_ = cw.sshTunnel.Close()
		cw.sshTunnel = nil
	}
}

// checkWritable 检查当前连接是否允许执行写操作（若开启只读保护则拦截报错）
func (cw *ClientWrapper) checkWritable() error {
	if cw.Config.ReadOnly {
		return fmt.Errorf("当前连接 [%s] 已启用只读安全保护模式，禁止修改或删除数据", cw.Config.Name)
	}
	return nil
}

// FetchServerStatus 执行 INFO ALL 命令并解析为结构化监控状态指标（含各 DB 键数量分布）
func (cw *ClientWrapper) FetchServerStatus(ctx context.Context) (*model.ServerStatus, map[int]int64, error) {
	rawInfo, err := cw.client.Info(ctx).Result()
	if err != nil {
		return nil, nil, err
	}
	status, dbMap := ParseInfoOutput(rawInfo)
	// 若当前选中库未在 INFO keyspace 中出现，补充调用一次 DBSIZE
	if count, err := cw.client.DBSize(ctx).Result(); err == nil {
		dbMap[cw.CurrentDB] = count
	}
	return status, dbMap, nil
}

// ParseInfoOutput 将 Redis INFO 命令返回的原始多段文本解析为 ServerStatus 结构体与 DB 键数映射
// 核心关键算法：按 # Section 分段扫描键值对，并解析 dbX:keys=N,expires=M,avg_ttl=T 格式的键空间统计
func ParseInfoOutput(rawInfo string) (*model.ServerStatus, map[int]int64) {
	status := &model.ServerStatus{
		RawSections: make(map[string]map[string]string),
		UpdatedAt:   time.Now(),
	}
	dbCounts := make(map[int]int64)
	currentSection := "General"
	status.RawSections[currentSection] = make(map[string]string)

	lines := strings.Split(rawInfo, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#") {
			sec := strings.TrimSpace(strings.TrimPrefix(line, "#"))
			if sec != "" {
				currentSection = sec
				if _, ok := status.RawSections[currentSection]; !ok {
					status.RawSections[currentSection] = make(map[string]string)
				}
			}
			continue
		}

		colonIdx := strings.IndexByte(line, ':')
		if colonIdx <= 0 {
			continue
		}
		k := strings.TrimSpace(line[:colonIdx])
		v := strings.TrimSpace(line[colonIdx+1:])
		status.RawSections[currentSection][k] = v

		switch k {
		case "redis_version":
			status.RedisVersion = v
		case "redis_mode":
			status.RedisMode = v
		case "os":
			status.OS = v
		case "process_id":
			status.ProcessID = v
		case "uptime_in_seconds":
			status.UptimeSeconds, _ = strconv.ParseInt(v, 10, 64)
		case "uptime_in_days":
			status.UptimeDays, _ = strconv.ParseInt(v, 10, 64)
		case "connected_clients":
			status.ConnectedClients, _ = strconv.ParseInt(v, 10, 64)
		case "blocked_clients":
			status.BlockedClients, _ = strconv.ParseInt(v, 10, 64)
		case "used_memory_human":
			status.UsedMemoryHuman = v
		case "used_memory_peak_human":
			status.UsedMemoryPeakHuman = v
		case "used_memory_lua_human":
			status.UsedMemoryLuaHuman = v
		case "mem_fragmentation_ratio":
			status.MemFragmentationRatio = v
		case "total_connections_received":
			status.TotalConnectionsReceived, _ = strconv.ParseInt(v, 10, 64)
		case "total_commands_processed":
			status.TotalCommandsProcessed, _ = strconv.ParseInt(v, 10, 64)
		case "instantaneous_ops_per_sec":
			status.InstantaneousOpsPerSec, _ = strconv.ParseInt(v, 10, 64)
		case "keyspace_hits":
			status.KeyspaceHits, _ = strconv.ParseInt(v, 10, 64)
		case "keyspace_misses":
			status.KeyspaceMisses, _ = strconv.ParseInt(v, 10, 64)
		case "role":
			status.Role = v
		case "connected_slaves":
			status.ConnectedSlaves, _ = strconv.ParseInt(v, 10, 64)
		default:
			if strings.HasPrefix(k, "db") {
				dbIdx, err := strconv.Atoi(strings.TrimPrefix(k, "db"))
				if err == nil {
					stat := parseKeyspaceStat(dbIdx, v)
					status.KeyspaceStats = append(status.KeyspaceStats, stat)
					dbCounts[dbIdx] = stat.Keys
				}
			}
		}
	}

	sort.Slice(status.KeyspaceStats, func(i, j int) bool {
		return status.KeyspaceStats[i].DBIndex < status.KeyspaceStats[j].DBIndex
	})

	totalLookups := status.KeyspaceHits + status.KeyspaceMisses
	if totalLookups > 0 {
		rate := float64(status.KeyspaceHits) * 100.0 / float64(totalLookups)
		status.HitRatePercent = fmt.Sprintf("%.2f%%", rate)
	} else {
		status.HitRatePercent = "0.00%"
	}

	return status, dbCounts
}

// parseKeyspaceStat 解析形如 keys=120,expires=15,avg_ttl=35000 的单库统计行
func parseKeyspaceStat(dbIdx int, val string) model.KeyspaceDBStat {
	stat := model.KeyspaceDBStat{DBIndex: dbIdx}
	for _, kv := range strings.Split(val, ",") {
		parts := strings.SplitN(strings.TrimSpace(kv), "=", 2)
		if len(parts) != 2 {
			continue
		}
		num, _ := strconv.ParseInt(parts[1], 10, 64)
		switch parts[0] {
		case "keys":
			stat.Keys = num
		case "expires":
			stat.Expires = num
		case "avg_ttl":
			stat.AvgTTL = num
		}
	}
	return stat
}

// ScanKeys 使用增量游标 SCAN 扫描匹配模式的键列表，防止海量键下阻塞 Redis 主线程
// 当 exactMatch 为 true 时直接检查单个键是否存在
func (cw *ClientWrapper) ScanKeys(ctx context.Context, pattern string, exactMatch bool, cursor uint64, count int64) ([]string, uint64, error) {
	if exactMatch && pattern != "" && !strings.ContainsAny(pattern, "*?[]") {
		exists, err := cw.client.Exists(ctx, pattern).Result()
		if err != nil {
			return nil, 0, err
		}
		if exists > 0 {
			return []string{pattern}, 0, nil
		}
		return []string{}, 0, nil
	}

	matchPattern := strings.TrimSpace(pattern)
	if matchPattern == "" {
		matchPattern = "*"
	} else if !strings.ContainsAny(matchPattern, "*?[]") {
		matchPattern = "*" + matchPattern + "*"
	}

	if count <= 0 {
		count = 500
	}

	// 每次至少推进到收集够一定数量或游标归零，避免空槽位导致单次返回 0 条
	var collected []string
	curr := cursor
	maxRounds := 8
	for round := 0; round < maxRounds; round++ {
		keys, nextCursor, err := cw.client.Scan(ctx, curr, matchPattern, count).Result()
		if err != nil {
			return collected, 0, err
		}
		collected = append(collected, keys...)
		curr = nextCursor
		if curr == 0 || int64(len(collected)) >= count/2 {
			break
		}
	}
	return collected, curr, nil
}

// LoadKeyDetail 加载指定键的完整元数据（类型、TTL、内存占用、长度）以及对应数据结构的内容
func (cw *ClientWrapper) LoadKeyDetail(ctx context.Context, key string, subFilter string) (*model.KeyDetail, error) {
	keyTypeStr, err := cw.client.Type(ctx, key).Result()
	if err != nil {
		return nil, err
	}
	kType := model.KeyType(strings.ToLower(keyTypeStr))
	if kType == model.KeyTypeNone {
		return nil, fmt.Errorf("键 [%s] 不存在或已过期", key)
	}

	ttlDur, _ := cw.client.TTL(ctx, key).Result()
	ttlSec := int64(-1)
	if ttlDur > 0 {
		ttlSec = int64(ttlDur.Seconds())
	} else if ttlDur == -2*time.Second {
		ttlSec = -2
	}

	memBytes, err := cw.client.MemoryUsage(ctx, key).Result()
	if err != nil {
		memBytes = -1
	}

	detail := &model.KeyDetail{
		Key:         key,
		Type:        kType,
		TTL:         ttlSec,
		MemoryBytes: memBytes,
		LoadedAt:    time.Now(),
	}

	matchPattern := strings.TrimSpace(subFilter)
	if matchPattern != "" && !strings.ContainsAny(matchPattern, "*?[]") {
		matchPattern = "*" + matchPattern + "*"
	}

	switch kType {
	case model.KeyTypeString:
		val, err := cw.client.Get(ctx, key).Result()
		if err != nil && err != goredis.Nil {
			return nil, err
		}
		detail.StringVal = val
		detail.Length = int64(len(val))

	case model.KeyTypeHash:
		hlen, _ := cw.client.HLen(ctx, key).Result()
		detail.Length = hlen
		var pairs []string
		if matchPattern != "" {
			pairs, _, err = cw.client.HScan(ctx, key, 0, matchPattern, 1000).Result()
		} else if hlen <= 1000 {
			allMap, e := cw.client.HGetAll(ctx, key).Result()
			err = e
			for fk, fv := range allMap {
				pairs = append(pairs, fk, fv)
			}
		} else {
			pairs, _, err = cw.client.HScan(ctx, key, 0, "*", 1000).Result()
		}
		if err != nil {
			return nil, err
		}

		fields := make([]string, 0, len(pairs)/2)
		items := make([]model.HashFieldItem, 0, len(pairs)/2)
		for i := 0; i+1 < len(pairs); i += 2 {
			fName := pairs[i]
			fVal := pairs[i+1]
			fields = append(fields, fName)
			items = append(items, model.HashFieldItem{
				Field: fName,
				Value: fVal,
				TTL:   -1,
			})
		}
		// 尝试通过 Redis 7.4+ HTTL 命令批量查询字段级过期时间（低版本 Redis 不支持时自动静默回退 -1）
		if len(fields) > 0 {
			args := make([]interface{}, 0, len(fields)+3)
			args = append(args, "HTTL", key, "FIELDS", len(fields))
			for _, f := range fields {
				args = append(args, f)
			}
			if res, err := cw.client.Do(ctx, args...).Int64Slice(); err == nil && len(res) == len(items) {
				for i := range items {
					items[i].TTL = res[i]
				}
			}
		}
		sort.Slice(items, func(i, j int) bool {
			return items[i].Field < items[j].Field
		})
		detail.HashItems = items

	case model.KeyTypeList:
		llen, _ := cw.client.LLen(ctx, key).Result()
		detail.Length = llen
		vals, err := cw.client.LRange(ctx, key, 0, 999).Result()
		if err != nil {
			return nil, err
		}
		items := make([]model.ListElementItem, 0, len(vals))
		for idx, v := range vals {
			if subFilter != "" && !strings.Contains(strings.ToLower(v), strings.ToLower(subFilter)) {
				continue
			}
			items = append(items, model.ListElementItem{
				Index: int64(idx),
				Value: v,
			})
		}
		detail.ListItems = items

	case model.KeyTypeSet:
		scard, _ := cw.client.SCard(ctx, key).Result()
		detail.Length = scard
		var members []string
		if matchPattern != "" {
			members, _, err = cw.client.SScan(ctx, key, 0, matchPattern, 1000).Result()
		} else if scard <= 1000 {
			members, err = cw.client.SMembers(ctx, key).Result()
		} else {
			members, _, err = cw.client.SScan(ctx, key, 0, "*", 1000).Result()
		}
		if err != nil {
			return nil, err
		}
		sort.Strings(members)
		detail.SetItems = members

	case model.KeyTypeZSet:
		zcard, _ := cw.client.ZCard(ctx, key).Result()
		detail.Length = zcard
		var zs []goredis.Z
		if matchPattern != "" {
			rawPairs, _, e := cw.client.ZScan(ctx, key, 0, matchPattern, 1000).Result()
			err = e
			for i := 0; i+1 < len(rawPairs); i += 2 {
				sc, _ := strconv.ParseFloat(rawPairs[i+1], 64)
				zs = append(zs, goredis.Z{Member: rawPairs[i], Score: sc})
			}
		} else {
			zs, err = cw.client.ZRangeWithScores(ctx, key, 0, 999).Result()
		}
		if err != nil {
			return nil, err
		}
		sort.SliceStable(zs, func(i, j int) bool {
			return zs[i].Score < zs[j].Score
		})
		items := make([]model.ZSetMemberItem, len(zs))
		for i, z := range zs {
			items[i] = model.ZSetMemberItem{
				Rank:   i + 1,
				Member: fmt.Sprintf("%v", z.Member),
				Score:  z.Score,
			}
		}
		detail.ZSetItems = items

	case model.KeyTypeStream:
		xlen, _ := cw.client.XLen(ctx, key).Result()
		detail.Length = xlen
		msgs, err := cw.client.XRevRangeN(ctx, key, "+", "-", 500).Result()
		if err != nil {
			return nil, err
		}
		items := make([]model.StreamEntryItem, 0, len(msgs))
		for _, m := range msgs {
			b, _ := json.Marshal(m.Values)
			jsonStr := string(b)
			if subFilter != "" && !strings.Contains(strings.ToLower(jsonStr), strings.ToLower(subFilter)) && !strings.Contains(m.ID, subFilter) {
				continue
			}
			items = append(items, model.StreamEntryItem{
				ID:         m.ID,
				FieldsJson: jsonStr,
				RawFields:  m.Values,
			})
		}
		detail.StreamItems = items

		// 加载 Stream 消费组信息（XINFO GROUPS）
		if groups, err := cw.client.XInfoGroups(ctx, key).Result(); err == nil {
			for _, g := range groups {
				detail.StreamGroups = append(detail.StreamGroups, model.StreamGroupInfo{
					Name:            g.Name,
					Consumers:       g.Consumers,
					Pending:         g.Pending,
					LastDeliveredID: g.LastDeliveredID,
				})
			}
		}
	}

	return detail, nil
}

// RenameKey 重命名指定的 Redis Key
func (cw *ClientWrapper) RenameKey(ctx context.Context, oldKey, newKey string) error {
	if err := cw.checkWritable(); err != nil {
		return err
	}
	return cw.client.Rename(ctx, oldKey, newKey).Err()
}

// UpdateKeyTTL 更新键的过期时间（ttlSeconds <= 0 表示执行 PERSIST 移除过期时间）
func (cw *ClientWrapper) UpdateKeyTTL(ctx context.Context, key string, ttlSeconds int64) error {
	if err := cw.checkWritable(); err != nil {
		return err
	}
	if ttlSeconds <= 0 {
		return cw.client.Persist(ctx, key).Err()
	}
	return cw.client.Expire(ctx, key, time.Duration(ttlSeconds)*time.Second).Err()
}

// DeleteKeys 批量删除一个或多个 Redis Key（优先使用非阻塞 UNLINK）
func (cw *ClientWrapper) DeleteKeys(ctx context.Context, keys ...string) (int64, error) {
	if err := cw.checkWritable(); err != nil {
		return 0, err
	}
	if len(keys) == 0 {
		return 0, nil
	}
	n, err := cw.client.Unlink(ctx, keys...).Result()
	if err != nil {
		return cw.client.Del(ctx, keys...).Result()
	}
	return n, nil
}

// CreateNewKey 根据选定的数据类型创建新键并初始化首条记录及可选的 TTL
func (cw *ClientWrapper) CreateNewKey(ctx context.Context, key string, kType model.KeyType, ttlSec int64, fieldOrScore string, val string) error {
	if err := cw.checkWritable(); err != nil {
		return err
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return fmt.Errorf("Key 名称不能为空")
	}
	if ttlSec < -1 || ttlSec > maxCreateKeyTTLSeconds {
		return fmt.Errorf("TTL 必须为 -1、0 或 Go time.Duration 可表示范围内的正整数秒数")
	}

	args := []interface{}{string(kType), ttlSec, fieldOrScore, val}
	switch kType {
	case model.KeyTypeString:
	case model.KeyTypeHash:
		if fieldOrScore == "" {
			fieldOrScore = "field1"
		}
		args[2] = fieldOrScore
	case model.KeyTypeList:
	case model.KeyTypeSet:
	case model.KeyTypeZSet:
		score, parseErr := strconv.ParseFloat(strings.TrimSpace(fieldOrScore), 64)
		if parseErr != nil || math.IsNaN(score) || math.IsInf(score, 0) {
			return fmt.Errorf("ZSet 分值需为有限数字")
		}
		args[2] = strconv.FormatFloat(score, 'g', -1, 64)
	case model.KeyTypeStream:
		fName := strings.TrimSpace(fieldOrScore)
		if fName == "" {
			fName = "message"
		}
		args[2] = fName
	default:
		return fmt.Errorf("不支持的数据类型: %s", kType)
	}

	// Lua 将名称冲突检查、类型初始化和过期时间设置作为一个原子操作，
	// 避免并发创建时覆盖已有数据；单键脚本兼容 Redis Cluster。
	created, err := cw.client.Eval(ctx, createNewKeyScript, []string{key}, args...).Int()
	if err != nil {
		return err
	}
	if created == 0 {
		return fmt.Errorf("Key [%s] 已存在，请更换名称", key)
	}
	return nil
}

const createNewKeyScript = `
if redis.call('EXISTS', KEYS[1]) == 1 then
  return 0
end

local ttl = tonumber(ARGV[2])
if ttl and ttl > 0 then
  -- 先对空键执行相同的 EXPIRE，提前检查权限和参数，避免建键后才失败。
  redis.call('EXPIRE', KEYS[1], ARGV[2])
end

local kind = ARGV[1]
if kind == 'string' then
  redis.call('SET', KEYS[1], ARGV[4])
elseif kind == 'hash' then
  redis.call('HSET', KEYS[1], ARGV[3], ARGV[4])
elseif kind == 'list' then
  redis.call('RPUSH', KEYS[1], ARGV[4])
elseif kind == 'set' then
  redis.call('SADD', KEYS[1], ARGV[4])
elseif kind == 'zset' then
  redis.call('ZADD', KEYS[1], ARGV[3], ARGV[4])
elseif kind == 'stream' then
  redis.call('XADD', KEYS[1], '*', ARGV[3], ARGV[4])
else
  return redis.error_reply('UNSUPPORTED_TYPE')
end

if ttl and ttl > 0 then
  redis.call('EXPIRE', KEYS[1], ARGV[2])
end
return 1
`

// CreateNewKey 的 TTL 最终会以 time.Duration 秒数参与应用其余 TTL 计算。
const maxCreateKeyTTLSeconds = int64(^uint64(0)>>1) / int64(time.Second)

// SetStringValue 保存修改后的 String 类型键值，并保持原有的剩余 TTL（KEEPTTL）
func (cw *ClientWrapper) SetStringValue(ctx context.Context, key, value string) error {
	if err := cw.checkWritable(); err != nil {
		return err
	}
	err := cw.client.SetArgs(ctx, key, value, goredis.SetArgs{KeepTTL: true}).Err()
	if err != nil {
		// 兼容旧版 Redis（不支持 KEEPTTL 时先读取 TTL 再设置）
		ttl, _ := cw.client.TTL(ctx, key).Result()
		if ttl < 0 {
			ttl = 0
		}
		return cw.client.Set(ctx, key, value, ttl).Err()
	}
	return nil
}

// HSetField 新增或更新 Hash 字段值，并支持设置 Redis 7.4+ 字段级 TTL（fieldTTL > 0 时调用 HEXPIRE，<= 0 时尝试 HPERSIST）
func (cw *ClientWrapper) HSetField(ctx context.Context, key, oldField, newField, value string, fieldTTL int64) error {
	if err := cw.checkWritable(); err != nil {
		return err
	}
	if oldField != "" && oldField != newField {
		_ = cw.client.HDel(ctx, key, oldField).Err()
	}
	if err := cw.client.HSet(ctx, key, newField, value).Err(); err != nil {
		return err
	}
	if fieldTTL > 0 {
		_ = cw.client.Do(ctx, "HEXPIRE", key, fieldTTL, "FIELDS", 1, newField).Err()
	} else if fieldTTL == -1 && oldField != "" {
		_ = cw.client.Do(ctx, "HPERSIST", key, "FIELDS", 1, newField).Err()
	}
	return nil
}

// HDelField 删除 Hash 中的指定字段
func (cw *ClientWrapper) HDelField(ctx context.Context, key, field string) error {
	if err := cw.checkWritable(); err != nil {
		return err
	}
	return cw.client.HDel(ctx, key, field).Err()
}

// PushListElement 向 List 头部（left=true）或尾部（left=false）插入新元素
func (cw *ClientWrapper) PushListElement(ctx context.Context, key, value string, left bool) error {
	if err := cw.checkWritable(); err != nil {
		return err
	}
	if left {
		return cw.client.LPush(ctx, key, value).Err()
	}
	return cw.client.RPush(ctx, key, value).Err()
}

// LSetElement 按索引位置修改 List 中的元素值
func (cw *ClientWrapper) LSetElement(ctx context.Context, key string, index int64, value string) error {
	if err := cw.checkWritable(); err != nil {
		return err
	}
	return cw.client.LSet(ctx, key, index, value).Err()
}

// LRemElement 从 List 中移除匹配值的元素
func (cw *ClientWrapper) LRemElement(ctx context.Context, key, value string) error {
	if err := cw.checkWritable(); err != nil {
		return err
	}
	return cw.client.LRem(ctx, key, 1, value).Err()
}

// SAddOrReplaceMember 向 Set 中添加成员，若提供 oldMember 则先移除旧成员实现编辑替换
func (cw *ClientWrapper) SAddOrReplaceMember(ctx context.Context, key, oldMember, newMember string) error {
	if err := cw.checkWritable(); err != nil {
		return err
	}
	if oldMember != "" && oldMember != newMember {
		_ = cw.client.SRem(ctx, key, oldMember).Err()
	}
	return cw.client.SAdd(ctx, key, newMember).Err()
}

// SRemMember 从 Set 中移除指定成员
func (cw *ClientWrapper) SRemMember(ctx context.Context, key, member string) error {
	if err := cw.checkWritable(); err != nil {
		return err
	}
	return cw.client.SRem(ctx, key, member).Err()
}

// ZAddOrReplaceMember 向 ZSet 中新增或更新成员与分值
func (cw *ClientWrapper) ZAddOrReplaceMember(ctx context.Context, key, oldMember, newMember string, score float64) error {
	if err := cw.checkWritable(); err != nil {
		return err
	}
	if oldMember != "" && oldMember != newMember {
		_ = cw.client.ZRem(ctx, key, oldMember).Err()
	}
	return cw.client.ZAdd(ctx, key, goredis.Z{Score: score, Member: newMember}).Err()
}

// ZRemMember 从 ZSet 中删除指定成员
func (cw *ClientWrapper) ZRemMember(ctx context.Context, key, member string) error {
	if err := cw.checkWritable(); err != nil {
		return err
	}
	return cw.client.ZRem(ctx, key, member).Err()
}

// XAddStreamEntry 向 Stream 追加一条新消息（支持 JSON 格式的多字段或单字段键值对）
func (cw *ClientWrapper) XAddStreamEntry(ctx context.Context, key, entryID, fieldOrJSON, value string) (string, error) {
	if err := cw.checkWritable(); err != nil {
		return "", err
	}
	if strings.TrimSpace(entryID) == "" {
		entryID = "*"
	}
	values := make(map[string]interface{})
	trimmed := strings.TrimSpace(fieldOrJSON)
	if strings.HasPrefix(trimmed, "{") && strings.HasSuffix(trimmed, "}") {
		if err := json.Unmarshal([]byte(trimmed), &values); err != nil {
			return "", fmt.Errorf("解析 Stream 消息 JSON 字段失败: %w", err)
		}
	} else {
		if trimmed == "" {
			trimmed = "data"
		}
		values[trimmed] = value
	}
	return cw.client.XAdd(ctx, &goredis.XAddArgs{
		Stream: key,
		ID:     entryID,
		Values: values,
	}).Result()
}

// XDelStreamEntry 从 Stream 中删除指定 ID 的消息
func (cw *ClientWrapper) XDelStreamEntry(ctx context.Context, key, entryID string) error {
	if err := cw.checkWritable(); err != nil {
		return err
	}
	return cw.client.XDel(ctx, key, entryID).Err()
}

// ExecuteRawCommand 在内置 CLI 控制台中解析并执行用户输入的任意原生 Redis 命令
func (cw *ClientWrapper) ExecuteRawCommand(ctx context.Context, cmdLine string) (string, error) {
	args, err := util.ParseCliArgs(cmdLine)
	if err != nil {
		return "", err
	}
	if len(args) == 0 {
		return "", nil
	}

	upperCmd := strings.ToUpper(args[0])
	// 处理 SELECT 切换当前会话数据库
	if upperCmd == "SELECT" && len(args) == 2 {
		dbIdx, err := strconv.Atoi(args[1])
		if err != nil {
			return "", fmt.Errorf("无效的 DB 索引: %s", args[1])
		}
		if err := cw.SelectDB(ctx, dbIdx); err != nil {
			return "", err
		}
		return "OK", nil
	}

	if cw.Config.ReadOnly && isMutatingCommand(upperCmd) {
		return "", cw.checkWritable()
	}

	ifaceArgs := make([]interface{}, len(args))
	for i, a := range args {
		ifaceArgs[i] = a
	}

	res, err := cw.client.Do(ctx, ifaceArgs...).Result()
	if err == goredis.Nil {
		return "(nil)", nil
	}
	if err != nil {
		return "", err
	}
	return util.FormatRedisReply(res, ""), nil
}

// isMutatingCommand 判断命令是否为可能修改数据的写入/删除指令
func isMutatingCommand(upperCmd string) bool {
	switch upperCmd {
	case "SET", "SETNX", "SETEX", "MSET", "DEL", "UNLINK", "FLUSHDB", "FLUSHALL",
		"HSET", "HDEL", "HMSET", "LPUSH", "RPUSH", "LPOP", "RPOP", "LSET", "LREM",
		"SADD", "SREM", "SPOP", "ZADD", "ZREM", "XADD", "XDEL", "XTRIM", "EXPIRE",
		"PEXPIRE", "PERSIST", "RENAME", "RENAMENX", "INCR", "DECR", "APPEND":
		return true
	default:
		return false
	}
}

// FetchSlowLogs 执行 SLOWLOG GET 获取服务端慢查询日志列表
func (cw *ClientWrapper) FetchSlowLogs(ctx context.Context, count int64) ([]model.SlowLogItem, error) {
	if count <= 0 {
		count = 100
	}
	logs, err := cw.client.SlowLogGet(ctx, count).Result()
	if err != nil {
		return nil, err
	}
	items := make([]model.SlowLogItem, len(logs))
	for i, l := range logs {
		items[i] = model.SlowLogItem{
			ID:             l.ID,
			Timestamp:      l.Time.Format("2006-01-02 15:04:05"),
			DurationMicros: l.Duration.Microseconds(),
			Command:        strings.Join(l.Args, " "),
			ClientAddr:     l.ClientAddr,
			ClientName:     l.ClientName,
		}
	}
	return items, nil
}

// SubscribePattern 启动后台模式订阅（PSUBSCRIBE），通过回调实时推送接收到的频道消息，直至 ctx 取消
func (cw *ClientWrapper) SubscribePattern(ctx context.Context, pattern string, onMessage func(model.PubSubMessage)) error {
	if strings.TrimSpace(pattern) == "" {
		pattern = "*"
	}
	pubsub := cw.client.PSubscribe(ctx, pattern)
	defer pubsub.Close()

	ch := pubsub.Channel()
	for {
		select {
		case <-ctx.Done():
			return nil
		case msg, ok := <-ch:
			if !ok {
				return nil
			}
			onMessage(model.PubSubMessage{
				Time:    time.Now().Format("15:04:05.000"),
				Channel: msg.Channel,
				Pattern: msg.Pattern,
				Payload: msg.Payload,
			})
		}
	}
}

// PublishMessage 向指定频道发送一条 Pub/Sub 消息并返回收到消息的订阅者数量
func (cw *ClientWrapper) PublishMessage(ctx context.Context, channel, payload string) (int64, error) {
	return cw.client.Publish(ctx, channel, payload).Result()
}
