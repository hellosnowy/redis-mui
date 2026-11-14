package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"redis-mui/internal/model"
)

// AppConfig 表示整个应用的持久化配置结构
type AppConfig struct {
	// DarkMode 是否启用深色主题模式
	DarkMode bool `json:"dark_mode"`
	// Connections 已保存的 Redis 连接配置列表
	Connections []model.ConnectionConfig `json:"connections"`
}

// Store 负责管理本地配置文件的线程安全读写与导入导出
type Store struct {
	// mu 保护并发读写的互斥锁
	mu sync.Mutex
	// filePath 本地配置文件的绝对路径
	filePath string
	// Config 当前内存中的配置数据
	Config AppConfig
}

// NewStore 初始化配置管理器，若配置文件不存在则创建默认配置
func NewStore() (*Store, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil || homeDir == "" {
		homeDir = "."
	}
	dir := filepath.Join(homeDir, ".redis-mui")
	_ = os.MkdirAll(dir, 0755)
	cfgPath := filepath.Join(dir, "config.json")

	s := &Store{
		filePath: cfgPath,
		Config: AppConfig{
			DarkMode:    true,
			Connections: defaultConnections(),
		},
	}
	_ = s.Load()
	return s, nil
}

// NewStoreWithPath 使用指定路径初始化配置管理器（常用于单元测试）
func NewStoreWithPath(cfgPath string) (*Store, error) {
	_ = os.MkdirAll(filepath.Dir(cfgPath), 0755)
	s := &Store{
		filePath: cfgPath,
		Config: AppConfig{
			DarkMode:    true,
			Connections: defaultConnections(),
		},
	}
	_ = s.Load()
	return s, nil
}

// defaultConnections 生成初始默认的本地 Redis 连接示例
func defaultConnections() []model.ConnectionConfig {
	return []model.ConnectionConfig{
		{
			ID:        "conn-local-default",
			Name:      "Local Redis (127.0.0.1:6379)",
			Group:     "Default",
			Mode:      model.ModeStandalone,
			Host:      "127.0.0.1",
			Port:      6379,
			DefaultDB: 0,
			Separator: ":",
			ScanCount: 500,
		},
	}
}

// Load 从磁盘读取 JSON 配置文件并反序列化到内存
func (s *Store) Load() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := os.ReadFile(s.filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return s.saveUnlocked()
		}
		return err
	}

	var cfg AppConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return err
	}
	if cfg.Connections == nil {
		cfg.Connections = []model.ConnectionConfig{}
	}
	s.Config = cfg
	return nil
}

// Save 将当前内存中的配置持久化写入磁盘文件
func (s *Store) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveUnlocked()
}

// saveUnlocked 在已持有锁的情况下执行原子写入
func (s *Store) saveUnlocked() error {
	data, err := json.MarshalIndent(s.Config, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.filePath, data, 0600)
}

// UpsertConnection 新增或更新一条 Redis 连接配置并保存
func (s *Store) UpsertConnection(conn model.ConnectionConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if conn.ID == "" {
		conn.ID = fmt.Sprintf("conn-%d", time.Now().UnixNano())
	}
	if conn.Port <= 0 {
		conn.Port = 6379
	}
	if conn.Separator == "" {
		conn.Separator = ":"
	}
	if conn.ScanCount <= 0 {
		conn.ScanCount = 500
	}
	if conn.Mode == "" {
		conn.Mode = model.ModeStandalone
	}

	updated := false
	for i := range s.Config.Connections {
		if s.Config.Connections[i].ID == conn.ID {
			s.Config.Connections[i] = conn
			updated = true
			break
		}
	}
	if !updated {
		s.Config.Connections = append(s.Config.Connections, conn)
	}
	return s.saveUnlocked()
}

// DeleteConnection 根据连接 ID 删除对应的连接配置并保存
func (s *Store) DeleteConnection(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	filtered := make([]model.ConnectionConfig, 0, len(s.Config.Connections))
	for _, c := range s.Config.Connections {
		if c.ID != id {
			filtered = append(filtered, c)
		}
	}
	s.Config.Connections = filtered
	return s.saveUnlocked()
}

// ExportConnectionsJSON 将所有连接配置序列化为美化的 JSON 字符串以便导出备份
func (s *Store) ExportConnectionsJSON() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := json.MarshalIndent(s.Config.Connections, "", "  ")
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// ImportConnectionsJSON 从 JSON 字符串导入连接列表并与现有连接按 ID 合并
func (s *Store) ImportConnectionsJSON(rawJSON string) (int, error) {
	var imported []model.ConnectionConfig
	if err := json.Unmarshal([]byte(rawJSON), &imported); err != nil {
		return 0, fmt.Errorf("解析连接 JSON 失败: %w", err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	count := 0
	for _, conn := range imported {
		if conn.Host == "" && conn.ClusterAddrs == "" {
			continue
		}
		if conn.ID == "" {
			conn.ID = fmt.Sprintf("conn-imp-%d-%d", time.Now().UnixNano(), count)
		}
		if conn.Port <= 0 {
			conn.Port = 6379
		}
		if conn.Separator == "" {
			conn.Separator = ":"
		}
		if conn.ScanCount <= 0 {
			conn.ScanCount = 500
		}
		if conn.Mode == "" {
			conn.Mode = model.ModeStandalone
		}

		replaced := false
		for i := range s.Config.Connections {
			if s.Config.Connections[i].ID == conn.ID {
				s.Config.Connections[i] = conn
				replaced = true
				break
			}
		}
		if !replaced {
			s.Config.Connections = append(s.Config.Connections, conn)
		}
		count++
	}

	if err := s.saveUnlocked(); err != nil {
		return count, err
	}
	return count, nil
}
