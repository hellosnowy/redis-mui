package app

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"redis-mui/internal/model"
)

func TestUtilityViewsAcrossThemesAndWindowSizes(t *testing.T) {
	themes := []struct {
		name string
		dark bool
	}{
		{name: "dark", dark: true},
		{name: "light", dark: false},
	}
	sizes := [][2]int{{1400, 880}, {980, 640}}

	for _, theme := range themes {
		for _, size := range sizes {
			t.Run(fmt.Sprintf("%s_%dx%d", theme.name, size[0], size[1]), func(t *testing.T) {
				app := newKeyEditorTestApp(t, theme.dark, nil)
				conn := app.Store.Config.Connections[0]
				connID := conn.ID
				rt := app.ensureRuntime(connID)
				rt.Connected.Set(true)
				rt.Client = nil

				// All fixtures use a connected runtime with no Client. Rendering and
				// the local actions below cannot contact Redis or write remote data.
				prefix := fmt.Sprintf("utility_%s_%dx%d_", theme.name, size[0], size[1])

				// 1. CLI 控制台（替换模式打开）
				app.OpenCLITab(connID)
				if len(app.Tabs.Peek()) != 1 {
					t.Fatalf("替换模式下预期仅有 1 个活动视图，实际 %d", len(app.Tabs.Peek()))
				}
				cli := app.Tabs.Peek()[0]
				cli.CLIOutputLines.Set([]string{"# fixture output", "> PING", "PONG"})
				app.executeCLICommandAsync(cli, "GET fixture:missing")
				if !strings.Contains(strings.Join(cli.CLIOutputLines.Peek(), "\n"), "(error) Redis 连接未就绪") {
					t.Fatal("nil-client fixture did not produce the local CLI error output")
				}

				tester := ui.NewTester(app.View, float32(size[0]), float32(size[1]))
				if !tester.HasText("CLI 控制台") || !tester.HasText("(error) Redis 连接未就绪") || !tester.HasText("PONG") {
					t.Fatal("CLI heading, simulated output, or local error was not rendered")
				}
				requireNamedTextField(t, tester, "Redis 命令 / DB0", "")
				saveTestScreenshot(t, tester, prefix+"cli.png")

				clickNamedButtonContaining(t, tester, "上一条")
				if cli.CLICommandInput.Peek() != "GET fixture:missing" {
					t.Fatalf("CLI history recall returned %q", cli.CLICommandInput.Peek())
				}
				requireNamedTextField(t, tester, "Redis 命令 / DB0", "GET fixture:missing")
				clickNamedButtonContaining(t, tester, "清空", "输出")
				if len(cli.CLIOutputLines.Peek()) != 0 {
					t.Fatalf("CLI local clear left output lines: %v", cli.CLIOutputLines.Peek())
				}

				// 2. Pub/Sub（替换 CLI 视图）
				app.OpenPubSubTab(connID)
				if len(app.Tabs.Peek()) != 1 {
					t.Fatalf("打开 Pub/Sub 后未替换旧视图，当前数量=%d", len(app.Tabs.Peek()))
				}
				pubsub := app.Tabs.Peek()[0]
				pubsub.PubSubPattern.Set("fixture:*")
				pubsub.PublishChannel.Set("fixture:events")
				pubsub.PublishPayload.Set(`{"event":"ready"}`)
				pubsub.PubSubMessages.Set([]model.PubSubMessage{{
					Time: "09:30:00.001", Channel: "fixture:events", Pattern: "fixture:*", Payload: `{"event":"ready"}`,
				}})
				pubsub.PubSubSelectedRow.Set(0)
				tester.Frame()

				if !tester.HasText("Pub/Sub") || !tester.HasText("fixture:events") {
					t.Fatal("Pub/Sub heading or simulated message was not rendered")
				}
				requireNamedTextField(t, tester, "订阅模式", "fixture:*")
				requireNamedTextField(t, tester, "目标频道", "fixture:events")
				requireNamedTextField(t, tester, "消息正文", `{"event":"ready"}`)
				requireNamedTextField(t, tester, "消息详情", `{"event":"ready"}`)
				saveTestScreenshot(t, tester, prefix+"pubsub.png")

				clickNamedButtonContaining(t, tester, "清空", "消息")
				if len(pubsub.PubSubMessages.Peek()) != 0 || pubsub.PubSubSelectedRow.Peek() != -1 {
					t.Fatalf("Pub/Sub clear left messages=%d selected=%d", len(pubsub.PubSubMessages.Peek()), pubsub.PubSubSelectedRow.Peek())
				}

				// 3. 慢查询日志（替换 Pub/Sub 视图）
				app.OpenSlowLogTab(connID)
				if len(app.Tabs.Peek()) != 1 {
					t.Fatalf("打开 SlowLog 后未替换旧视图，当前数量=%d", len(app.Tabs.Peek()))
				}
				slowlog := app.Tabs.Peek()[0]
				slowlog.SlowLogCountInput.Set("16")
				slowlog.SlowLogs.Set([]model.SlowLogItem{{
					ID: 42, Timestamp: "2026-11-15 09:29:58", DurationMicros: 125000,
					Command: "HGETALL fixture:slow", ClientAddr: "127.0.0.1:50000", ClientName: "ui-fixture",
				}})
				slowlog.SelectedRow.Set(0)
				tester.Frame()

				if !tester.HasText("慢查询日志") || !tester.HasText("HGETALL fixture:slow") {
					t.Fatal("SlowLog heading or simulated record was not rendered")
				}
				requireNamedTextField(t, tester, "读取条数", "16")
				requireNamedTextField(t, tester, "命令详情", "HGETALL fixture:slow")
				saveTestScreenshot(t, tester, prefix+"slowlog.png")

				// 4. 命令日志（替换 SlowLog 视图）
				app.LogCollector.Append(model.ExecLogEntry{
					Time: "09:29:59.000", ConnName: conn.Name, DB: 0, Command: "PING", DurationMs: 0.25,
				})
				app.LogCollector.Append(model.ExecLogEntry{
					Time: "09:30:00.000", ConnName: conn.Name, DB: 1, Command: "SET fixture:key value", DurationMs: 1.75,
					Error: "ERR simulated fixture failure",
				})
				app.OpenExecLogTab()
				if len(app.Tabs.Peek()) != 1 {
					t.Fatalf("打开 ExecLog 后未替换旧视图，当前数量=%d", len(app.Tabs.Peek()))
				}
				execLog := app.Tabs.Peek()[0]
				execLog.SelectedRow.Set(0)
				tester.Frame()

				if !tester.HasText("命令日志") {
					t.Fatal("execution log heading was not rendered")
				}
				requireNamedTextField(t, tester, "筛选命令或连接", "")
				requireNamedTextField(t, tester, "日志详情", "SET fixture:key value\n错误: ERR simulated fixture failure")
				saveTestScreenshot(t, tester, prefix+"execlog.png")

				field, ok := tester.AccessByRole(ui.RoleTextField, "筛选命令或连接")
				if !ok {
					t.Fatal("execution log filter was not accessible")
				}
				tester.ClickAt(ui.Point{X: field.Bounds.X + field.Bounds.W/2, Y: field.Bounds.Y + field.Bounds.H/2})
				tester.Type("SET")
				tester.Frame()
				requireNamedTextField(t, tester, "筛选命令或连接", "SET")
				if !tester.HasText("SET fixture:key value") || tester.HasText("PING") {
					t.Fatal("execution log filter did not limit visible rows to the matching command")
				}
				clickNamedButtonContaining(t, tester, "清除", "筛选")
				if execLog.ExecLogFilter.Peek() != "" || !tester.HasText("PING") {
					t.Fatal("execution log clear-filter action did not restore all rows")
				}
				clickNamedButtonContaining(t, tester, "清空", "日志")
				if len(app.LogCollector.Snapshot()) != 0 {
					t.Fatal("execution log clear action left collector entries")
				}
				assertNoReactiveIssues(t, tester)
			})
		}
	}
}

func TestConnectionModalTabsKeepFieldsAndExposeFooter(t *testing.T) {
	themes := []struct {
		name string
		dark bool
	}{
		{name: "dark", dark: true},
		{name: "light", dark: false},
	}
	sizes := [][2]int{{1400, 880}, {980, 640}}
	tabs := []struct {
		index int
		name  string
		field string
	}{
		{index: 0, name: "general", field: "名称"},
		{index: 1, name: "ssh", field: "SSH 主机"},
		{index: 2, name: "tls", field: "CA 根证书路径 (可选)"},
		{index: 3, name: "cluster", field: "节点地址列表 (逗号分隔；留空使用主机地址)"},
	}

	for _, theme := range themes {
		for _, size := range sizes {
			t.Run(fmt.Sprintf("%s_%dx%d", theme.name, size[0], size[1]), func(t *testing.T) {
				app := newKeyEditorTestApp(t, theme.dark, nil)
				storedBefore := app.Store.Config.Connections[0].Clone()
				form := storedBefore.Clone()
				form.Name = "Modal fixture"
				form.Host = "redis.fixture"
				form.Username = "fixture-user"
				form.Password = "main-fixture-secret"
				form.SSH = model.SSHConfig{
					Enabled: true, Host: "bastion.fixture", Port: 2222, Username: "ssh-fixture-user",
					Password: "ssh-fixture-secret", PrivateKeyPath: "C:/fixture/id_ed25519", Passphrase: "fixture-passphrase",
				}
				form.TLS = model.TLSConfig{
					Enabled: true, CACertPath: "C:/fixture/ca.pem", CertPath: "C:/fixture/client.pem", KeyPath: "C:/fixture/client.key",
				}
				form.ClusterAddrs = "127.0.0.1:7000,127.0.0.1:7001"
				form.SentinelMaster = "fixture-master"
				form.SentinelPassword = "sentinel-fixture-secret"
				app.OpenEditConnectionModal(form)

				tester := ui.NewTester(app.View, float32(size[0]), float32(size[1]))
				prefix := fmt.Sprintf("connection_%s_%dx%d_", theme.name, size[0], size[1])
				for _, tab := range tabs {
					app.ConnFormModalTab.Set(tab.index)
					tester.Frame()
					field, ok := tester.AccessByRole(ui.RoleTextField, tab.field)
					if !ok || field.Bounds.W <= 0 || field.Bounds.H <= 0 {
						t.Fatalf("connection %s tab field %q is not accessible", tab.name, tab.field)
					}
					if !reflect.DeepEqual(app.buildConnFormFromSignals(), form) {
						t.Fatalf("switching to connection tab %q changed form values", tab.name)
					}
					saveTestScreenshot(t, tester, prefix+tab.name+".png")
				}

				app.ConnFormModalTab.Set(0)
				tester.Frame()
				password, ok := tester.AccessByRole(ui.RoleTextField, "认证密码 (AUTH)")
				if !ok || !password.Password {
					t.Fatal("Redis authentication password is missing its accessible password field role")
				}
				if tester.HasText(form.Password) {
					t.Fatal("Redis authentication password appears as visible text")
				}

				app.ConnFormModalTab.Set(1)
				tester.Frame()
				sshPassword, ok := tester.AccessByRole(ui.RoleTextField, "登录密码")
				if !ok || !sshPassword.Password || tester.HasText(form.SSH.Password) {
					t.Fatal("SSH password is not accessible as a masked password field")
				}

				app.ConnFormModalTab.Set(3)
				tester.Frame()
				sentinelPassword, ok := tester.AccessByRole(ui.RoleTextField, "Sentinel 节点密码 (可选)")
				if !ok || !sentinelPassword.Password || tester.HasText(form.SentinelPassword) {
					t.Fatal("Sentinel password is not accessible as a masked password field")
				}

				cancel, ok := tester.AccessByRole(ui.RoleButton, "取消")
				if !ok || cancel.Bounds.W <= 0 || cancel.Bounds.H <= 0 || cancel.Bounds.Y+cancel.Bounds.H > float32(size[1]) {
					t.Fatalf("connection modal cancel footer is not reachable within %dx%d: %+v", size[0], size[1], cancel.Bounds)
				}
				clickNamedButtonContaining(t, tester, "取消")
				if app.ShowConnModal.Peek() {
					t.Fatal("cancel left the connection modal open")
				}
				if !reflect.DeepEqual(app.buildConnFormFromSignals(), form) {
					t.Fatal("cancel discarded connection form values")
				}
				if !reflect.DeepEqual(app.Store.Config.Connections[0], storedBefore) {
					t.Fatal("cancel modified the persisted connection configuration")
				}
				assertNoReactiveIssues(t, tester)
			})
		}
	}
}
