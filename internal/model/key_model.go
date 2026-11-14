package model

import "time"

// KeyType 表示 Redis 键的数据结构类型
type KeyType string

const (
	// KeyTypeString 字符串类型
	KeyTypeString KeyType = "string"
	// KeyTypeHash 哈希表类型
	KeyTypeHash KeyType = "hash"
	// KeyTypeList 列表类型
	KeyTypeList KeyType = "list"
	// KeyTypeSet 无序集合类型
	KeyTypeSet KeyType = "set"
	// KeyTypeZSet 有序集合类型
	KeyTypeZSet KeyType = "zset"
	// KeyTypeStream 消息流类型
	KeyTypeStream KeyType = "stream"
	// KeyTypeNone 键不存在
	KeyTypeNone KeyType = "none"
)

// HashFieldItem 表示 Hash 结构中的单个字段条目（包含 Redis 7.4+ 字段级 TTL）
type HashFieldItem struct {
	// Field 哈希字段名
	Field string
	// Value 哈希字段值
	Value string
	// TTL 字段剩余存活秒数（-1 表示永不过期，-2 表示不支持或已过期）
	TTL int64
}

// ListElementItem 表示 List 结构中的单个索引元素条目
type ListElementItem struct {
	// Index 列表中的绝对下标索引
	Index int64
	// Value 元素字符串内容
	Value string
}

// ZSetMemberItem 表示 Sorted Set (ZSet) 结构中的成员与分值条目
type ZSetMemberItem struct {
	// Rank 当前排序序号（从 1 开始）
	Rank int
	// Member 成员字符串内容
	Member string
	// Score 成员浮点分值
	Score float64
}

// StreamEntryItem 表示 Stream 消息流中的单条记录条目
type StreamEntryItem struct {
	// ID 消息唯一 ID（例如 1700000000000-0）
	ID string
	// FieldsJson 序列化为 JSON 字符串的消息键值对映射
	FieldsJson string
	// RawFields 原始键值对映射
	RawFields map[string]interface{}
}

// StreamGroupInfo 表示 Stream 消费组的摘要信息
type StreamGroupInfo struct {
	// Name 消费组名称
	Name string
	// Consumers 消费者数量
	Consumers int64
	// Pending 待确认消息数（PEL）
	Pending int64
	// LastDeliveredID 最后投递的消息 ID
	LastDeliveredID string
}

// KeyDetail 表示右侧详情编辑器加载的完整键元数据与内容载体
type KeyDetail struct {
	// Key 键名全称
	Key string
	// Type Redis 数据类型
	Type KeyType
	// TTL 剩余过期时间（秒），-1 表示永不过期
	TTL int64
	// MemoryBytes 内存占用字节数（来自 MEMORY USAGE 命令）
	MemoryBytes int64
	// Length 元素数量或字符串字节长度
	Length int64
	// StringVal 当 Type 为 string 时的原始字符串内容
	StringVal string
	// HashItems 当 Type 为 hash 时当前加载的字段列表
	HashItems []HashFieldItem
	// ListItems 当 Type 为 list 时当前分页的元素列表
	ListItems []ListElementItem
	// SetItems 当 Type 为 set 时当前加载的成员列表
	SetItems []string
	// ZSetItems 当 Type 为 zset 时当前加载的分值成员列表
	ZSetItems []ZSetMemberItem
	// StreamItems 当 Type 为 stream 时当前加载的消息列表
	StreamItems []StreamEntryItem
	// StreamGroups 当 Type 为 stream 时关联的消费组信息
	StreamGroups []StreamGroupInfo
	// LoadedAt 数据最后加载刷新时间戳
	LoadedAt time.Time
}

// KeyspaceDBStat 表示 INFO keyspace 中单个逻辑数据库的统计指标
type KeyspaceDBStat struct {
	// DBIndex 数据库编号（如 0~15）
	DBIndex int
	// Keys 键总数
	Keys int64
	// Expires 带有过期时间的键数量
	Expires int64
	// AvgTTL 平均 TTL（毫秒）
	AvgTTL int64
}

// ServerStatus 表示 Server Status 监控面板展示的解析后指标集合
type ServerStatus struct {
	// RedisVersion Redis 服务端版本号
	RedisVersion string
	// RedisMode 运行模式（standalone / cluster / sentinel）
	RedisMode string
	// OS 宿主操作系统信息
	OS string
	// ProcessID 服务端进程 PID
	ProcessID string
	// UptimeSeconds 运行总秒数
	UptimeSeconds int64
	// UptimeDays 运行总天数
	UptimeDays int64
	// ConnectedClients 当前已连接客户端数量
	ConnectedClients int64
	// BlockedClients 当前阻塞等待中的客户端数量
	BlockedClients int64
	// UsedMemoryHuman 人类可读的已用内存大小
	UsedMemoryHuman string
	// UsedMemoryPeakHuman 人类可读的内存占用峰值
	UsedMemoryPeakHuman string
	// UsedMemoryLuaHuman Lua 引擎占用内存
	UsedMemoryLuaHuman string
	// MemFragmentationRatio 内存碎片率
	MemFragmentationRatio string
	// TotalConnectionsReceived 累计接收连接总数
	TotalConnectionsReceived int64
	// TotalCommandsProcessed 累计处理命令总数
	TotalCommandsProcessed int64
	// InstantaneousOpsPerSec 实时每秒执行命令数（QPS）
	InstantaneousOpsPerSec int64
	// KeyspaceHits 键命中次数
	KeyspaceHits int64
	// KeyspaceMisses 键未命中次数
	KeyspaceMisses int64
	// HitRatePercent 计算得出的缓存命中率百分比字符串
	HitRatePercent string
	// Role 主从角色（master / slave）
	Role string
	// ConnectedSlaves 已连接从节点数量
	ConnectedSlaves int64
	// KeyspaceStats 各数据库键空间统计列表
	KeyspaceStats []KeyspaceDBStat
	// RawSections 按分类组织的原始 INFO 键值对映射（section -> key -> val）
	RawSections map[string]map[string]string
	// UpdatedAt 指标采集时间
	UpdatedAt time.Time
}

// SlowLogItem 表示 Redis 慢查询日志条目
type SlowLogItem struct {
	// ID 慢日志自增唯一编号
	ID int64
	// Timestamp 发生时间格式化字符串
	Timestamp string
	// DurationMicros 执行耗时（微秒）
	DurationMicros int64
	// Command 完整命令字符串
	Command string
	// ClientAddr 发起命令的客户端地址
	ClientAddr string
	// ClientName 发起命令的客户端名称
	ClientName string
}

// PubSubMessage 表示 Pub/Sub 监控器接收到的实时订阅消息
type PubSubMessage struct {
	// Time 接收时间字符串（HH:MM:SS.mmm）
	Time string
	// Channel 消息所属频道名称
	Channel string
	// Pattern 匹配的模式（若使用 PSUBSCRIBE）
	Pattern string
	// Payload 消息正文内容
	Payload string
}

// ExecLogEntry 表示 GUI 内部拦截器记录的底层 Redis 命令执行审计日志
type ExecLogEntry struct {
	// Time 执行时间字符串
	Time string
	// ConnName 所属连接名称
	ConnName string
	// DB 数据库编号
	DB int
	// Command 执行的命令与参数摘要
	Command string
	// DurationMs 执行耗时（毫秒）
	DurationMs float64
	// Error 错误信息（成功则为空）
	Error string
}
