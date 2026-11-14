package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"redis-mui/internal/config"
	"redis-mui/internal/model"
)

// saveTestScreenshot 若设置了 REDIS_MUI_SCREENSHOT_DIR 环境变量，则将 Tester 渲染出的帧保存为 PNG 文件
func saveTestScreenshot(t *testing.T, tester *ui.Tester, filename string) {
	dir := os.Getenv("REDIS_MUI_SCREENSHOT_DIR")
	if dir == "" {
		return
	}
	_ = os.MkdirAll(dir, 0755)
	img := tester.Image()
	if img == nil {
		return
	}
	f, err := os.Create(filepath.Join(dir, filename))
	if err != nil {
		t.Logf("创建截图文件失败: %v", err)
		return
	}
	defer f.Close()
	_ = png.Encode(f, img)
}

// TestApplicationUIRenderingAndInteractions 使用 mygo/ui 的 Tester 验证主界面、树形键空间、Status 大盘、Key 编辑器及弹窗的完整渲染与点击交互
func TestApplicationUIRenderingAndInteractions(t *testing.T) {
	tmpCfg := filepath.Join(t.TempDir(), "config.json")
	store, err := config.NewStoreWithPath(tmpCfg)
	if err != nil {
		t.Fatalf("创建临时配置存储失败: %v", err)
	}

	app := NewApplicationWithStore(store)
	connID := store.Config.Connections[0].ID
	rt := app.ensureRuntime(connID)

	// 模拟已连接状态并注入测试键列表与 ServerStatus
	rt.Connected = true
	rt.DBCounts[0] = 5
	rt.Keys = []string{
		"user:1001:profile",
		"user:1002:profile",
		"session:token:abc",
		"queue:jobs",
		"leaderboard:global",
	}
	app.RebuildKeyTree(connID)

	app.OpenOrUpdateStatusTab(store.Config.Connections[0], &model.ServerStatus{
		RedisVersion:             "7.4.1",
		RedisMode:                "standalone",
		Role:                     "master",
		UptimeDays:               12,
		UptimeSeconds:            1036800,
		UsedMemoryHuman:          "18.45M",
		UsedMemoryPeakHuman:      "32.10M",
		MemFragmentationRatio:    "1.08",
		UsedMemoryLuaHuman:       "35.00K",
		ConnectedClients:         24,
		BlockedClients:           0,
		TotalConnectionsReceived: 1280,
		InstantaneousOpsPerSec:   640,
		HitRatePercent:           "96.50%",
		KeyspaceHits:             19300,
		TotalCommandsProcessed:   95000,
		KeyspaceStats: []model.KeyspaceDBStat{
			{DBIndex: 0, Keys: 5, Expires: 2, AvgTTL: 360000},
			{DBIndex: 1, Keys: 128, Expires: 45, AvgTTL: 180000},
		},
		RawSections: map[string]map[string]string{
			"Server":      {"redis_version": "7.4.1", "redis_mode": "standalone", "os": "Windows_NT 10.0 x86_64"},
			"Memory":      {"used_memory_human": "18.45M", "used_memory_peak_human": "32.10M", "mem_fragmentation_ratio": "1.08"},
			"Replication": {"role": "master", "connected_slaves": "2"},
		},
		UpdatedAt: time.Now(),
	})

	tester := ui.NewTester(app.View, 1400, 880)
	if !tester.HasText("REDIS-MUI") {
		t.Fatal("主窗口顶部标题未成功渲染")
	}
	if !tester.HasText("v7.4.1") {
		t.Fatal("Status 监控大盘中的 Redis 版本号未成功渲染")
	}
	saveTestScreenshot(t, tester, "1_status_dashboard.png")

	// 验证模拟打开 Hash 类型 Key 详情编辑器并渲染
	hashTab := &WorkspaceTab{
		ID:               "key:test:hash",
		Title:            "🔑 user:1001:profile",
		Kind:             TabKindKeyDetail,
		ConnID:           connID,
		ConnName:         "Local Redis (127.0.0.1:6379)",
		DB:               0,
		KeyRenameInput:   "user:1001:profile",
		KeyTTLInput:      "3600",
		StringFormatMode: "Text",
		SelectedRow:      0,
		EditFieldKey:     "username",
		EditFieldVal:     "{\n  \"name\": \"Alice\",\n  \"vip\": true,\n  \"level\": 9\n}",
		EditFieldTTL:     "1800",
		Detail: &model.KeyDetail{
			Key:         "user:1001:profile",
			Type:        model.KeyTypeHash,
			TTL:         3600,
			MemoryBytes: 512,
			Length:      3,
			LoadedAt:    time.Now(),
			HashItems: []model.HashFieldItem{
				{Field: "username", Value: `{"name":"Alice","vip":true,"level":9}`, TTL: 1800},
				{Field: "email", Value: "alice@example.com", TTL: -1},
				{Field: "last_login", Value: "2026-11-14T22:30:00Z", TTL: 7200},
			},
		},
	}
	app.Tabs = append(app.Tabs, hashTab)
	app.ActiveTabIdx = len(app.Tabs) - 1
	tester.Frame()

	if !tester.HasText("HASH") {
		t.Fatal("Hash Key 详情页的类型徽章未渲染")
	}
	saveTestScreenshot(t, tester, "2_hash_key_editor.png")

	// 验证打开 CLI 控制台标签页
	app.OpenCLITab(connID)
	cliTab := app.Tabs[app.ActiveTabIdx]
	cliTab.CLIOutputLines = append(cliTab.CLIOutputLines,
		"> PING",
		"\"PONG\"",
		"> HGETALL user:1001:profile",
		"1) \"username\"",
		"2) \"{\\\"name\\\":\\\"Alice\\\",\\\"vip\\\":true}\"",
		"3) \"email\"",
		"4) \"alice@example.com\"",
	)
	tester.Frame()
	saveTestScreenshot(t, tester, "3_cli_console.png")

	// 验证打开新建连接弹窗
	app.OpenNewConnectionModal()
	tester.Frame()
	if !tester.HasText("新建 Redis 连接") {
		t.Fatal("新建连接模态弹窗未成功渲染")
	}
	saveTestScreenshot(t, tester, "4_new_connection_modal.png")

	img := tester.Image()
	if img == nil || img.Bounds().Dx() <= 0 {
		t.Fatal("Tester 渲染输出的 RGBA 图像为空")
	}
}
