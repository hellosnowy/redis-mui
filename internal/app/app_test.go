package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"redis-mui/internal/config"
	"redis-mui/internal/model"
)

// assertNoReactiveIssues 校验测试渲染过程中不存在未跟踪读取、静态效应或所有权外写入
func assertNoReactiveIssues(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
	if s := tt.StaticEffects(); len(s) > 0 {
		t.Errorf("static effects: %v", s)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("owned writes: %v", w)
	}
}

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

// TestNativeWorkspaceStates 检查双主题和最小窗口下的入口、标签关闭及原生弹窗。
func TestNativeWorkspaceStates(t *testing.T) {
	for _, dark := range []bool{true, false} {
		for _, size := range [][2]int{{1400, 880}, {980, 640}} {
			t.Run(fmt.Sprintf("dark_%v_%d", dark, size[0]), func(t *testing.T) {
				store, err := config.NewStoreWithPath(filepath.Join(t.TempDir(), "config.json"))
				if err != nil {
					t.Fatal(err)
				}
				app := NewApplicationWithStore(store)
				app.DarkMode.Set(dark)
				tester := ui.NewTester(app.View, float32(size[0]), float32(size[1]))
				if tester.HasText("Another Redis Desktop Manager") || !tester.HasText("开始管理 Redis") {
					t.Fatal("欢迎页应显示连接引导且不包含旧说明")
				}
				prefix := fmt.Sprintf("%v_%d_", dark, size[0])
				saveTestScreenshot(t, tester, prefix+"welcome.png")
				connID := store.Config.Connections[0].ID
				app.ensureRuntime(connID).Connected.Set(true)
				app.OpenExecLogTab()
				app.CloseTabByID(app.Tabs.Peek()[0].ID)
				tester.Frame()
				for _, label := range []string{"Status 监控", "CLI 控制台", "Pub/Sub", "慢查询日志"} {
					if !tester.HasText(label) {
						t.Fatalf("关闭全部标签后工具入口不可用: %s", label)
					}
				}
				if err := tester.Click("CLI 控制台"); err != nil {
					t.Fatal(err)
				}
				tabs := app.Tabs.Peek()
				if len(tabs) != 1 || tabs[0].Kind != TabKindCLI {
					t.Fatal("CLI 工具未打开标签页")
				}
				saveTestScreenshot(t, tester, prefix+"cli.png")
				app.OpenNewConnectionModal()
				tester.Frame()
				saveTestScreenshot(t, tester, prefix+"connection.png")
				if err := tester.Click("取消"); err != nil {
					t.Fatal(err)
				}
				if app.ShowConnModal.Peek() {
					t.Fatal("取消应关闭连接弹窗")
				}
				assertNoReactiveIssues(t, tester)
			})
		}
	}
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
	rt.Connected.Set(true)
	rt.DBCounts.Set(map[int]int64{0: 5})
	rt.Keys.Set([]string{
		"user:1001:profile",
		"user:1002:profile",
		"session:token:abc",
		"queue:jobs",
		"leaderboard:global",
	})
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
	if tester.HasText("REDIS-MUI") {
		t.Fatal("顶部 logo 工具栏应已移除")
	}
	if !tester.HasText("v7.4.1") {
		t.Fatal("Status 监控大盘中的 Redis 版本号未成功渲染")
	}
	saveTestScreenshot(t, tester, "1_status_dashboard.png")
	tester.Resize(980, 640)
	tester.Frame()
	saveTestScreenshot(t, tester, "1_status_compact.png")
	tester.Scroll(ui.Point{X: 950, Y: 400}, 0, 400)
	tester.Frame()
	saveTestScreenshot(t, tester, "1_status_compact_scrolled.png")
	tester.Resize(1400, 880)
	tester.Frame()

	// 验证模拟打开 Hash 类型 Key 详情编辑器并渲染
	hashTab := NewWorkspaceTab("key:test:hash", "🔑 user:1001:profile", TabKindKeyDetail, connID, "Local Redis (127.0.0.1:6379)")
	hashTab.KeyRenameInput.Set("user:1001:profile")
	hashTab.KeyTTLInput.Set("3600")
	hashTab.StringFormatMode.Set("Text")
	hashTab.SelectedRow.Set(0)
	hashTab.EditFieldKey.Set("username")
	hashTab.EditFieldVal.Set("{\n  \"name\": \"Alice\",\n  \"vip\": true,\n  \"level\": 9\n}")
	hashTab.EditFieldTTL.Set("1800")
	hashTab.Detail.Set(&model.KeyDetail{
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
	})
	tabs := append(slices.Clone(app.Tabs.Peek()), hashTab)
	app.Tabs.Set(tabs)
	app.ActiveTabIdx.Set(len(tabs) - 1)
	tester.Frame()

	if !tester.HasText("HASH") {
		t.Fatal("Hash Key 详情页的类型徽章未渲染")
	}
	saveTestScreenshot(t, tester, "2_hash_key_editor.png")

	// 验证打开 CLI 控制台标签页
	app.OpenCLITab(connID)
	cliTab := app.Tabs.Peek()[app.ActiveTabIdx.Peek()]
	cliTab.CLIOutputLines.Set(append(slices.Clone(cliTab.CLIOutputLines.Peek()),
		"> PING",
		"\"PONG\"",
		"> HGETALL user:1001:profile",
		"1) \"username\"",
		"2) \"{\\\"name\\\":\\\"Alice\\\",\\\"vip\\\":true}\"",
		"3) \"email\"",
		"4) \"alice@example.com\"",
	))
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
	assertNoReactiveIssues(t, tester)
}
