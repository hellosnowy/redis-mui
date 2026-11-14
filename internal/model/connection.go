package model

// ConnectionMode 表示 Redis 连接的拓扑模式
type ConnectionMode string

const (
	// ModeStandalone 表示单机 Redis 连接模式
	ModeStandalone ConnectionMode = "standalone"
	// ModeCluster 表示 Redis Cluster 集群连接模式
	ModeCluster ConnectionMode = "cluster"
	// ModeSentinel 表示 Redis Sentinel 哨兵连接模式
	ModeSentinel ConnectionMode = "sentinel"
)

// SSHConfig 表示 SSH 隧道跳板机连接配置
type SSHConfig struct {
	// Enabled 是否启用 SSH 隧道
	Enabled bool `json:"enabled"`
	// Host SSH 服务器主机地址
	Host string `json:"host"`
	// Port SSH 服务器端口，默认 22
	Port int `json:"port"`
	// Username SSH 登录用户名
	Username string `json:"username"`
	// Password SSH 登录密码（使用密码认证时填写）
	Password string `json:"password"`
	// PrivateKeyPath PEM 私钥文件路径（使用密钥认证时填写）
	PrivateKeyPath string `json:"private_key_path"`
	// Passphrase 私钥文件的解密口令（可选）
	Passphrase string `json:"passphrase"`
}

// TLSConfig 表示 SSL/TLS 加密连接配置
type TLSConfig struct {
	// Enabled 是否启用 TLS 加密连接
	Enabled bool `json:"enabled"`
	// InsecureSkipVerify 是否跳过服务端证书链和主机名校验
	InsecureSkipVerify bool `json:"insecure_skip_verify"`
	// CACertPath CA 根证书文件路径（可选）
	CACertPath string `json:"ca_cert_path"`
	// CertPath 客户端证书文件路径（可选）
	CertPath string `json:"cert_path"`
	// KeyPath 客户端私钥文件路径（可选）
	KeyPath string `json:"key_path"`
}

// ConnectionConfig 表示单个 Redis 连接的完整持久化配置
type ConnectionConfig struct {
	// ID 连接唯一标识符
	ID string `json:"id"`
	// Name 连接显示名称
	Name string `json:"name"`
	// Group 连接所属分组名称（为空表示未分组）
	Group string `json:"group"`
	// Mode 连接拓扑模式（standalone / cluster / sentinel）
	Mode ConnectionMode `json:"mode"`
	// Host 主节点或单机地址
	Host string `json:"host"`
	// Port 主节点或单机端口，默认 6379
	Port int `json:"port"`
	// Username Redis 6.0+ ACL 用户名（可选）
	Username string `json:"username"`
	// Password Redis 认证密码
	Password string `json:"password"`
	// DefaultDB 默认选中的数据库索引（0~15）
	DefaultDB int `json:"default_db"`
	// Separator 键命名空间树形分隔符，默认 ":"
	Separator string `json:"separator"`
	// ReadOnly 是否开启只读安全保护模式（禁止写入和删除）
	ReadOnly bool `json:"read_only"`
	// ClusterAddrs 集群或哨兵模式下的附加节点列表（格式 host:port，逗号分隔）
	ClusterAddrs string `json:"cluster_addrs"`
	// SentinelMaster 哨兵模式下的主节点名称（Master Name）
	SentinelMaster string `json:"sentinel_master"`
	// SentinelPassword 哨兵节点认证密码（可选）
	SentinelPassword string `json:"sentinel_password"`
	// ScanCount 每次增量 SCAN 的键数量步长，默认 500
	ScanCount int `json:"scan_count"`
	// SSH SSH 隧道配置
	SSH SSHConfig `json:"ssh"`
	// TLS SSL/TLS 证书配置
	TLS TLSConfig `json:"tls"`
}

// Clone 深拷贝一份连接配置结构体，用于编辑或克隆连接
func (c ConnectionConfig) Clone() ConnectionConfig {
	return c
}

// EffectiveSeparator 返回有效的命名空间分隔符，若未配置则回退为 ":"
func (c ConnectionConfig) EffectiveSeparator() string {
	if c.Separator == "" {
		return ":"
	}
	return c.Separator
}

// EffectiveScanCount 返回有效的单次 SCAN 步长，若未配置或非法则回退为 500
func (c ConnectionConfig) EffectiveScanCount() int64 {
	if c.ScanCount <= 0 {
		return 500
	}
	return int64(c.ScanCount)
}
