package app

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"redis-mui/internal/model"
)

// CloseTabByID 根据标签页 ID 关闭标签页，若标签页含活动的 Pub/Sub 订阅协程则自动终止
func (app *Application) CloseTabByID(tabID string) {
	idx := -1
	for i, t := range app.Tabs {
		if t.ID == tabID {
			idx = i
			if t.CancelPubSub != nil {
				t.CancelPubSub()
				t.CancelPubSub = nil
			}
			break
		}
	}
	if idx < 0 {
		return
	}
	app.Tabs = append(app.Tabs[:idx], app.Tabs[idx+1:]...)
	if app.ActiveTabIdx >= len(app.Tabs) {
		app.ActiveTabIdx = len(app.Tabs) - 1
	}
	if app.ActiveTabIdx < 0 {
		app.ActiveTabIdx = 0
	}
}

// OpenOrUpdateStatusTab 打开或更新指定连接的 Server Status 监控仪表盘标签页
func (app *Application) OpenOrUpdateStatusTab(cfg model.ConnectionConfig, status *model.ServerStatus) {
	tabID := "status:" + cfg.ID
	for i, t := range app.Tabs {
		if t.ID == tabID {
			t.Status = status
			app.ActiveTabIdx = i
			return
		}
	}
	tab := &WorkspaceTab{
		ID:       tabID,
		Title:    "📊 " + cfg.Name,
		Kind:     TabKindStatus,
		ConnID:   cfg.ID,
		ConnName: cfg.Name,
		Status:   status,
	}
	app.Tabs = append(app.Tabs, tab)
	app.ActiveTabIdx = len(app.Tabs) - 1
}

// RefreshServerStatusAsync 异步刷新指定连接的 INFO 状态并激活 Status 监控标签页
func (app *Application) RefreshServerStatusAsync(connID string) {
	cfg, ok := app.findConnectionConfig(connID)
	if !ok {
		return
	}
	rt := app.ensureRuntime(connID)
	if !rt.Connected || rt.Client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		status, dbMap, err := rt.Client.FetchServerStatus(ctx)
		app.RunUI(func() {
			if err != nil {
				app.SetStatus("刷新服务器状态失败: %v", err)
				return
			}
			rt.DBCounts = dbMap
			app.OpenOrUpdateStatusTab(cfg, status)
			app.SetStatus("已刷新 [%s] 服务器监控指标", cfg.Name)
		})
	}()
}

// OpenCLITab 打开或切换到指定连接的交互式 Redis CLI 控制台标签页
func (app *Application) OpenCLITab(connID string) {
	cfg, ok := app.findConnectionConfig(connID)
	if !ok {
		return
	}
	rt := app.ensureRuntime(connID)
	tabID := "cli:" + connID
	for i, t := range app.Tabs {
		if t.ID == tabID {
			app.ActiveTabIdx = i
			return
		}
	}
	dbIdx := 0
	if rt.Client != nil {
		dbIdx = rt.Client.CurrentDB
	}
	tab := &WorkspaceTab{
		ID:       tabID,
		Title:    "💻 CLI: " + cfg.Name,
		Kind:     TabKindCLI,
		ConnID:   connID,
		ConnName: cfg.Name,
		DB:       dbIdx,
		CLIOutputLines: []string{
			fmt.Sprintf("# 已连接至 %s (%s:%d) [DB%d]", cfg.Name, cfg.Host, cfg.Port, dbIdx),
			"# 输入任意 Redis 命令并回车执行（例如: PING, INFO server, SET k v, HGETALL h）",
		},
	}
	tab.CLIListState.FollowEnd = true
	app.Tabs = append(app.Tabs, tab)
	app.ActiveTabIdx = len(app.Tabs) - 1
}

// OpenPubSubTab 打开或切换到指定连接的 Pub/Sub 消息订阅与发布标签页
func (app *Application) OpenPubSubTab(connID string) {
	cfg, ok := app.findConnectionConfig(connID)
	if !ok {
		return
	}
	tabID := "pubsub:" + connID
	for i, t := range app.Tabs {
		if t.ID == tabID {
			app.ActiveTabIdx = i
			return
		}
	}
	tab := &WorkspaceTab{
		ID:                tabID,
		Title:             "📡 PubSub: " + cfg.Name,
		Kind:              TabKindPubSub,
		ConnID:            connID,
		ConnName:          cfg.Name,
		PubSubPattern:     "*",
		PublishChannel:    "channel:test",
		PublishPayload:    `{"msg":"hello from redis-mui"}`,
		PubSubSelectedRow: -1,
	}
	tab.PubSubTableState.FollowEnd = true
	app.Tabs = append(app.Tabs, tab)
	app.ActiveTabIdx = len(app.Tabs) - 1
}

// OpenSlowLogTab 打开或切换到指定连接的慢查询日志标签页并异步拉取最新记录
func (app *Application) OpenSlowLogTab(connID string) {
	cfg, ok := app.findConnectionConfig(connID)
	if !ok {
		return
	}
	tabID := "slowlog:" + connID
	var target *WorkspaceTab
	for i, t := range app.Tabs {
		if t.ID == tabID {
			target = t
			app.ActiveTabIdx = i
			break
		}
	}
	if target == nil {
		target = &WorkspaceTab{
			ID:                tabID,
			Title:             "🐢 SlowLog: " + cfg.Name,
			Kind:              TabKindSlowLog,
			ConnID:            connID,
			ConnName:          cfg.Name,
			SlowLogCountInput: "128",
		}
		app.Tabs = append(app.Tabs, target)
		app.ActiveTabIdx = len(app.Tabs) - 1
	}
	app.reloadSlowLogAsync(target)
}

// OpenExecLogTab 打开或切换到全局 GUI 命令执行审计流水标签页
func (app *Application) OpenExecLogTab() {
	tabID := "execlog:global"
	for i, t := range app.Tabs {
		if t.ID == tabID {
			app.ActiveTabIdx = i
			return
		}
	}
	tab := &WorkspaceTab{
		ID:    tabID,
		Title: "📜 命令执行日志",
		Kind:  TabKindExecLog,
	}
	app.Tabs = append(app.Tabs, tab)
	app.ActiveTabIdx = len(app.Tabs) - 1
}

// renderWorkspace 绘制右侧多标签页栏与当前激活标签页的主视图
func (app *Application) renderWorkspace(c *ui.Context, pal Palette) {
	ui.Column(c).
		Fill().
		Background(pal.WindowBg).
		Padding(10).
		Gap(10).
		Children(func() {
			if len(app.Tabs) == 0 {
				app.renderEmptyWorkspaceWelcome(c, pal)
				return
			}

			// 顶部多标签页切换栏
			ui.Row(c).
				FillWidth().
				Background(pal.HeaderBg).
				Border(1, pal.Border).
				Radius(6).
				Padding(6).
				Gap(6).
				AlignItems(ui.Center).
				Justify(ui.SpaceBetween).
				Children(func() {
					ui.ScrollHorizontal(c).Grow(1).Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							for idx, tab := range app.Tabs {
								tIdx := idx
								tObj := tab
								isSelected := tIdx == app.ActiveTabIdx
								tabBg := pal.ElevatedBg
								tabBorder := pal.Border
								if isSelected {
									tabBg = pal.AccentSoft
									tabBorder = pal.Accent
								}
								ui.Row(c).
									Key(tObj.ID).
									Background(tabBg).
									Border(1, tabBorder).
									Radius(5).
									PaddingX(10).
									PaddingY(5).
									Gap(8).
									AlignItems(ui.Center).
									Children(func() {
										if ui.Text(c, tObj.Title).
											FontSize(12).
											Bold().
											TextColor(pal.TextPrimary).
											SingleLine().
											Clicked() {
											app.ActiveTabIdx = tIdx
										}
										if ui.Text(c, "✕").
											FontSize(11).
											TextColor(pal.TextSecondary).
											Clicked() {
											app.CloseTabByID(tObj.ID)
										}
									})
							}
						})
					})

					if len(app.Tabs) > 1 {
						if ui.Button(c, "关闭全部").Clicked() {
							for _, t := range app.Tabs {
								if t.CancelPubSub != nil {
									t.CancelPubSub()
								}
							}
							app.Tabs = nil
							app.ActiveTabIdx = 0
						}
					}
				})

			// 渲染当前选中标签页的正文区域
			if app.ActiveTabIdx >= 0 && app.ActiveTabIdx < len(app.Tabs) {
				activeTab := app.Tabs[app.ActiveTabIdx]
				switch activeTab.Kind {
				case TabKindStatus:
					app.renderStatusDashboardTab(c, pal, activeTab)
				case TabKindKeyDetail:
					app.renderKeyDetailTab(c, pal, activeTab)
				case TabKindCLI:
					app.renderCLIConsoleTab(c, pal, activeTab)
				case TabKindPubSub:
					app.renderPubSubTab(c, pal, activeTab)
				case TabKindSlowLog:
					app.renderSlowLogTab(c, pal, activeTab)
				case TabKindExecLog:
					app.renderExecLogTab(c, pal, activeTab)
				}
			}
		})
}

// renderEmptyWorkspaceWelcome 当右侧没有任何打开标签页时渲染快捷工作台欢迎页
func (app *Application) renderEmptyWorkspaceWelcome(c *ui.Context, pal Palette) {
	ui.Column(c).
		Fill().
		Background(pal.CardBg).
		Border(1, pal.Border).
		Radius(8).
		Center().
		Gap(14).
		Padding(24).
		Children(func() {
			ui.Text(c, "Redis-MUI · 纯 Go 原生高性能 Redis 桌面管理客户端").
				FontSize(20).
				Bold().
				TextColor(pal.TextPrimary)
			ui.Text(c, "基于 github.com/egoist/mygo/ui 原生 GPU 渲染，完整复刻 AnotherRedisDesktopManager 核心能力").
				FontSize(13).
				TextColor(pal.TextSecondary)

			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				if ui.PrimaryButton(c, "+ 新建 Redis 连接").Clicked() {
					app.OpenNewConnectionModal()
				}
				if app.ActiveConnID != "" {
					if ui.Button(c, "连接当前选中实例").Clicked() {
						app.ConnectAndLoad(app.ActiveConnID)
					}
				}
				if ui.Button(c, "查看命令执行日志").Clicked() {
					app.OpenExecLogTab()
				}
			})
		})
}

// renderStatusDashboardTab 绘制 Server Status 实时监控仪表盘（复刻 ARDM 状态监控大盘）
func (app *Application) renderStatusDashboardTab(c *ui.Context, pal Palette, tab *WorkspaceTab) {
	st := tab.Status
	if st == nil {
		ui.Column(c).Fill().Center().Children(func() {
			ui.Text(c, "暂无监控数据").TextColor(pal.TextSecondary)
		})
		return
	}

	ui.Column(c).Fill().Gap(10).Children(func() {
		// 顶部标题与手动刷新栏
		ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
			ui.Text(c, fmt.Sprintf("实例监控: %s (更新于 %s)", tab.ConnName, st.UpdatedAt.Format("15:04:05"))).
				FontSize(14).
				Bold().
				TextColor(pal.TextPrimary)
			ui.Row(c).Gap(8).Children(func() {
				if ui.PrimaryButton(c, "立即刷新 INFO").Clicked() {
					app.RefreshServerStatusAsync(tab.ConnID)
				}
				if ui.Button(c, "打开 CLI 终端").Clicked() {
					app.OpenCLITab(tab.ConnID)
				}
				if ui.Button(c, "查看慢查询日志").Clicked() {
					app.OpenSlowLogTab(tab.ConnID)
				}
			})
		})

		// 4 张核心指标大卡片
		ui.Row(c).FillWidth().Gap(10).Wrap().Children(func() {
			RenderMetricCard(
				c, pal,
				"Redis Server (服务端)",
				"v"+st.RedisVersion,
				fmt.Sprintf("模式: %s | 角色: %s", st.RedisMode, st.Role),
				fmt.Sprintf("运行时间: %d 天 (%d 秒)", st.UptimeDays, st.UptimeSeconds),
				pal.Accent,
			)
			RenderMetricCard(
				c, pal,
				"Memory (内存占用)",
				st.UsedMemoryHuman,
				fmt.Sprintf("历史峰值: %s", st.UsedMemoryPeakHuman),
				fmt.Sprintf("碎片率: %s | Lua: %s", st.MemFragmentationRatio, st.UsedMemoryLuaHuman),
				pal.Warning,
			)
			RenderMetricCard(
				c, pal,
				"Clients (客户端连接)",
				strconv.FormatInt(st.ConnectedClients, 10),
				fmt.Sprintf("阻塞客户端: %d | 从节点: %d", st.BlockedClients, st.ConnectedSlaves),
				fmt.Sprintf("累计连接数: %d", st.TotalConnectionsReceived),
				pal.Success,
			)
			RenderMetricCard(
				c, pal,
				"Stats & Throughput (吞吐与命中)",
				fmt.Sprintf("%d ops/s", st.InstantaneousOpsPerSec),
				fmt.Sprintf("缓存命中率: %s (Hits: %d)", st.HitRatePercent, st.KeyspaceHits),
				fmt.Sprintf("累计执行命令: %d", st.TotalCommandsProcessed),
				ui.RGB(155, 89, 182),
			)
		})

		// 下半部分左右分栏：左侧 Keyspace 各库统计表，右侧完整 INFO 参数搜索表
		ui.Row(c).Grow(1).FillWidth().Gap(10).Children(func() {
			// 左侧 Keyspace 表
			ui.Column(c).
				Width(380).
				FillHeight().
				Background(pal.CardBg).
				Border(1, pal.Border).
				Radius(8).
				Padding(10).
				Gap(8).
				Children(func() {
					ui.Text(c, "Keyspace (各数据库键数量统计)").FontSize(13).Bold().TextColor(pal.TextPrimary)
					cols := []ui.TableColumn{
						{Title: "DB", Width: 70, Fixed: true},
						{Title: "Keys (键总数)", Width: 95, Align: ui.End},
						{Title: "Expires (含过期)", Width: 105, Align: ui.End},
						{Title: "Avg TTL (ms)", Width: 0, Align: ui.End},
					}
					stats := st.KeyspaceStats
					ui.Table(c, &tab.KeyspaceTableState, cols, len(stats), func(row, col int) {
						if row < 0 || row >= len(stats) {
							return
						}
						item := stats[row]
						switch col {
						case 0:
							ui.Text(c, fmt.Sprintf("db%d", item.DBIndex)).FontSize(12).Bold().TextColor(pal.Accent)
						case 1:
							ui.Text(c, strconv.FormatInt(item.Keys, 10)).FontSize(12)
						case 2:
							ui.Text(c, strconv.FormatInt(item.Expires, 10)).FontSize(12)
						case 3:
							ui.Text(c, strconv.FormatInt(item.AvgTTL, 10)).FontSize(12).TextColor(pal.TextSecondary)
						}
					}).Grow(1).FillWidth()
				})

			// 右侧完整 INFO 参数检索表
			ui.Column(c).
				Grow(1).
				FillHeight().
				Background(pal.CardBg).
				Border(1, pal.Border).
				Radius(8).
				Padding(10).
				Gap(8).
				Children(func() {
					ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "INFO 全量配置与运行指标").FontSize(13).Bold().TextColor(pal.TextPrimary)
						ui.TextInput(c, &tab.InfoSearchInput).
							Placeholder("搜索参数名或值 (如 memory / replication)...").
							Width(260)
					})

					type infoRow struct {
						section string
						key     string
						val     string
					}
					var flatInfo []infoRow
					q := strings.ToLower(strings.TrimSpace(tab.InfoSearchInput))
					for sec, kvMap := range st.RawSections {
						for k, v := range kvMap {
							if q != "" && !strings.Contains(strings.ToLower(sec), q) && !strings.Contains(strings.ToLower(k), q) && !strings.Contains(strings.ToLower(v), q) {
								continue
							}
							flatInfo = append(flatInfo, infoRow{section: sec, key: k, val: v})
						}
					}
					sort.Slice(flatInfo, func(i, j int) bool {
						if flatInfo[i].section != flatInfo[j].section {
							return flatInfo[i].section < flatInfo[j].section
						}
						return flatInfo[i].key < flatInfo[j].key
					})

					cols := []ui.TableColumn{
						{Title: "Section (分类)", Width: 130},
						{Title: "Parameter (指标名)", Width: 230},
						{Title: "Value (指标值)", Width: 0},
					}
					ui.Table(c, &tab.InfoTableState, cols, len(flatInfo), func(row, col int) {
						if row < 0 || row >= len(flatInfo) {
							return
						}
						r := flatInfo[row]
						switch col {
						case 0:
							ui.Text(c, r.section).FontSize(12).TextColor(pal.Accent)
						case 1:
							ui.Text(c, r.key).FontSize(12).Bold().SingleLine()
						case 2:
							ui.Text(c, r.val).FontSize(12).SingleLine()
						}
					}).Grow(1).FillWidth()
				})
		})
	})
}

// renderCLIConsoleTab 绘制内置交互式 Redis CLI 命令行终端
func (app *Application) renderCLIConsoleTab(c *ui.Context, pal Palette, tab *WorkspaceTab) {
	ui.Column(c).
		Fill().
		Background(pal.CardBg).
		Border(1, pal.Border).
		Radius(8).
		Padding(10).
		Gap(8).
		Children(func() {
			// 顶部快捷命令栏
			ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Wrap().Gap(6).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, fmt.Sprintf("快捷指令 (%s [DB%d]):", tab.ConnName, tab.DB)).
						FontSize(12).
						Bold().
						TextColor(pal.TextSecondary)
					for _, quickCmd := range []string{"PING", "DBSIZE", "INFO server", "CLIENT LIST", "SLOWLOG GET 10", "TIME"} {
						cmdStr := quickCmd
						if ui.Button(c, cmdStr).Clicked() {
							app.executeCLICommandAsync(tab, cmdStr)
						}
					}
				})
				if ui.Button(c, "清空屏幕 (CLEAR)").Clicked() {
					tab.CLIOutputLines = nil
				}
			})

			// 中间深色终端滚动历史输出区
			ui.Column(c).
				Grow(1).
				FillWidth().
				Background(pal.TerminalBg).
				Border(1, pal.Border).
				Radius(6).
				Padding(10).
				Children(func() {
					lines := tab.CLIOutputLines
					ui.List(c, &tab.CLIListState, len(lines), func(i int) {
						if i < 0 || i >= len(lines) {
							return
						}
						line := lines[i]
						txtColor := pal.TerminalFg
						if strings.HasPrefix(line, "> ") {
							txtColor = ui.RGB(255, 214, 102)
						} else if strings.HasPrefix(line, "(error)") {
							txtColor = pal.Danger
						} else if strings.HasPrefix(line, "#") {
							txtColor = pal.TextSecondary
						}
						ui.Text(c, line).
							Font("Consolas").
							FontSize(13).
							TextColor(txtColor).
							Selectable()
					}).Grow(1).FillWidth()
				})

			// 底部命令输入行
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, fmt.Sprintf("redis[%d]>", tab.DB)).
					Font("Consolas").
					FontSize(13).
					Bold().
					TextColor(pal.Accent)

				if ui.TextInput(c, &tab.CLICommandInput).
					Placeholder(`输入 Redis 命令并按 Enter (支持引号参数，如 SET "my key" "hello")`).
					Font("Consolas").
					Grow(1).
					Submitted() {
					cmdLine := strings.TrimSpace(tab.CLICommandInput)
					tab.CLICommandInput = ""
					if cmdLine != "" {
						app.executeCLICommandAsync(tab, cmdLine)
					}
				}

				if len(tab.CLIHistory) > 0 {
					if ui.Button(c, "↑ 上一条").Clicked() {
						if tab.CLIHistoryIdx > 0 {
							tab.CLIHistoryIdx--
						}
						if tab.CLIHistoryIdx >= 0 && tab.CLIHistoryIdx < len(tab.CLIHistory) {
							tab.CLICommandInput = tab.CLIHistory[tab.CLIHistoryIdx]
						}
					}
				}

				if ui.PrimaryButton(c, "发送执行").Clicked() {
					cmdLine := strings.TrimSpace(tab.CLICommandInput)
					tab.CLICommandInput = ""
					if cmdLine != "" {
						app.executeCLICommandAsync(tab, cmdLine)
					}
				}
			})
		})
}

// executeCLICommandAsync 在后台协程执行 CLI 命令并将结果追加到终端输出流
func (app *Application) executeCLICommandAsync(tab *WorkspaceTab, cmdLine string) {
	if strings.EqualFold(strings.TrimSpace(cmdLine), "CLEAR") {
		tab.CLIOutputLines = nil
		return
	}
	tab.CLIHistory = append(tab.CLIHistory, cmdLine)
	tab.CLIHistoryIdx = len(tab.CLIHistory)
	tab.CLIOutputLines = append(tab.CLIOutputLines, fmt.Sprintf("> %s", cmdLine))

	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected || rt.Client == nil {
		tab.CLIOutputLines = append(tab.CLIOutputLines, "(error) Redis 连接未就绪")
		return
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		out, err := rt.Client.ExecuteRawCommand(ctx, cmdLine)
		app.RunUI(func() {
			if rt.Client != nil {
				tab.DB = rt.Client.CurrentDB
			}
			if err != nil {
				tab.CLIOutputLines = append(tab.CLIOutputLines, "(error) "+err.Error())
				return
			}
			for _, l := range strings.Split(out, "\n") {
				tab.CLIOutputLines = append(tab.CLIOutputLines, l)
			}
		})
	}()
}

// renderPubSubTab 绘制 Pub/Sub 频道实时订阅监控与消息发布器
func (app *Application) renderPubSubTab(c *ui.Context, pal Palette, tab *WorkspaceTab) {
	ui.Column(c).
		Fill().
		Background(pal.CardBg).
		Border(1, pal.Border).
		Radius(8).
		Padding(10).
		Gap(10).
		Children(func() {
			// 顶部订阅控制栏
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Grow(1).Children(func() {
					ui.Text(c, "订阅频道模式 (PSUBSCRIBE):").FontSize(12).Bold().TextColor(pal.TextSecondary)
					ui.TextInput(c, &tab.PubSubPattern).
						Placeholder("例如 * 或 order:*").
						Width(220).
						Disabled(tab.Subscribing)

					if !tab.Subscribing {
						if ui.PrimaryButton(c, "▶ 开始订阅监听").Clicked() {
							app.startPubSubSubscription(tab)
						}
					} else {
						if ui.Button(c, "⏹ 停止订阅").Clicked() {
							if tab.CancelPubSub != nil {
								tab.CancelPubSub()
								tab.CancelPubSub = nil
							}
							tab.Subscribing = false
						}
						ui.Text(c, "● 正在实时监听频道消息...").FontSize(12).Bold().TextColor(pal.Success)
					}
				})

				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, fmt.Sprintf("已收消息: %d 条", len(tab.PubSubMessages))).FontSize(12).TextColor(pal.TextSecondary)
					if ui.Button(c, "清空消息").Clicked() {
						tab.PubSubMessages = nil
						tab.PubSubSelectedRow = -1
					}
				})
			})

			// 中间实时消息流表格
			cols := []ui.TableColumn{
				{Title: "时间 (Time)", Width: 120, Fixed: true},
				{Title: "频道 (Channel)", Width: 200, Sortable: true},
				{Title: "匹配模式 (Pattern)", Width: 140},
				{Title: "消息内容 (Payload)", Width: 0},
			}
			msgs := tab.PubSubMessages
			tab.PubSubTableState.Selected = &tab.PubSubSelectedRow

			ui.Table(c, &tab.PubSubTableState, cols, len(msgs), func(row, col int) {
				if row < 0 || row >= len(msgs) {
					return
				}
				m := msgs[row]
				switch col {
				case 0:
					ui.Text(c, m.Time).FontSize(12).TextColor(pal.TextSecondary)
				case 1:
					ui.Text(c, m.Channel).FontSize(12).Bold().TextColor(pal.Accent)
				case 2:
					ui.Text(c, m.Pattern).FontSize(12).TextColor(pal.TextSecondary)
				case 3:
					ui.Text(c, m.Payload).FontSize(12).SingleLine()
				}
			}).Grow(1).FillWidth()

			// 底部消息发布器（PUBLISH）
			ui.Column(c).
				FillWidth().
				Background(pal.ElevatedBg).
				Border(1, pal.Border).
				Radius(6).
				Padding(10).
				Gap(8).
				Children(func() {
					ui.Text(c, "发送测试消息 (PUBLISH)").FontSize(12).Bold().TextColor(pal.TextPrimary)
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "目标频道:").FontSize(12).TextColor(pal.TextSecondary)
						ui.TextInput(c, &tab.PublishChannel).Placeholder("channel:name").Width(200)
						ui.Text(c, "消息正文:").FontSize(12).TextColor(pal.TextSecondary)
						ui.TextInput(c, &tab.PublishPayload).Placeholder("输入要发布的字符串或 JSON").Grow(1)
						if ui.PrimaryButton(c, "立即发布 (PUBLISH)").Clicked() {
							app.publishMessageAsync(tab)
						}
					})
				})
		})
}

// startPubSubSubscription 启动后台协程监听 Pub/Sub 消息流
func (app *Application) startPubSubSubscription(tab *WorkspaceTab) {
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected || rt.Client == nil {
		return
	}
	if tab.CancelPubSub != nil {
		tab.CancelPubSub()
	}
	ctx, cancel := context.WithCancel(context.Background())
	tab.CancelPubSub = cancel
	tab.Subscribing = true
	pattern := tab.PubSubPattern

	go func() {
		err := rt.Client.SubscribePattern(ctx, pattern, func(msg model.PubSubMessage) {
			app.RunUI(func() {
				tab.PubSubMessages = append(tab.PubSubMessages, msg)
			})
		})
		app.RunUI(func() {
			tab.Subscribing = false
			if err != nil {
				app.SetStatus("Pub/Sub 订阅中断: %v", err)
			}
		})
	}()
}

// publishMessageAsync 异步向目标频道发布一条消息
func (app *Application) publishMessageAsync(tab *WorkspaceTab) {
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected || rt.Client == nil {
		return
	}
	ch := strings.TrimSpace(tab.PublishChannel)
	payload := tab.PublishPayload
	if ch == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		receivers, err := rt.Client.PublishMessage(ctx, ch, payload)
		app.RunUI(func() {
			if err != nil {
				app.SetStatus("发布消息失败: %v", err)
				return
			}
			app.SetStatus("已向频道 [%s] 发布消息，收到该消息的订阅者数: %d", ch, receivers)
		})
	}()
}

// renderSlowLogTab 绘制 Redis 慢查询日志分析页
func (app *Application) renderSlowLogTab(c *ui.Context, pal Palette, tab *WorkspaceTab) {
	ui.Column(c).
		Fill().
		Background(pal.CardBg).
		Border(1, pal.Border).
		Radius(8).
		Padding(10).
		Gap(10).
		Children(func() {
			ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, fmt.Sprintf("慢查询日志 (SLOWLOG GET) — %s", tab.ConnName)).
						FontSize(14).
						Bold().
						TextColor(pal.TextPrimary)
					ui.Text(c, "最大拉取条数:").FontSize(12).TextColor(pal.TextSecondary)
					ui.TextInput(c, &tab.SlowLogCountInput).Width(80)
					if ui.PrimaryButton(c, "刷新慢日志").Clicked() {
						app.reloadSlowLogAsync(tab)
					}
				})
				ui.Text(c, fmt.Sprintf("共 %d 条慢查询记录", len(tab.SlowLogs))).
					FontSize(12).
					TextColor(pal.TextSecondary)
			})

			cols := []ui.TableColumn{
				{Title: "ID", Width: 75, Fixed: true},
				{Title: "发生时间 (Timestamp)", Width: 165},
				{Title: "执行耗时 (μs)", Width: 130, Align: ui.End, Sortable: true},
				{Title: "完整命令 (Command)", Width: 0},
				{Title: "客户端地址 (Client)", Width: 170},
			}
			logs := tab.SlowLogs
			ui.Table(c, &tab.SlowLogTableState, cols, len(logs), func(row, col int) {
				if row < 0 || row >= len(logs) {
					return
				}
				item := logs[row]
				switch col {
				case 0:
					ui.Text(c, strconv.FormatInt(item.ID, 10)).FontSize(12).TextColor(pal.TextSecondary)
				case 1:
					ui.Text(c, item.Timestamp).FontSize(12)
				case 2:
					ui.Text(c, fmt.Sprintf("%d μs", item.DurationMicros)).FontSize(12).Bold().TextColor(pal.Warning)
				case 3:
					ui.Text(c, item.Command).Font("Consolas").FontSize(12).SingleLine()
				case 4:
					ui.Text(c, item.ClientAddr).FontSize(12).TextColor(pal.TextSecondary)
				}
			}).Grow(1).FillWidth()
		})
}

// reloadSlowLogAsync 异步拉取指定连接的慢查询日志
func (app *Application) reloadSlowLogAsync(tab *WorkspaceTab) {
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected || rt.Client == nil {
		return
	}
	cnt, _ := strconv.ParseInt(strings.TrimSpace(tab.SlowLogCountInput), 10, 64)
	if cnt <= 0 {
		cnt = 128
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		items, err := rt.Client.FetchSlowLogs(ctx, cnt)
		app.RunUI(func() {
			if err != nil {
				app.SetStatus("拉取慢日志失败: %v", err)
				return
			}
			tab.SlowLogs = items
			app.SetStatus("已刷新慢查询日志 (%d 条)", len(items))
		})
	}()
}

// renderExecLogTab 绘制 GUI 内部执行的底层 Redis 命令审计日志表
func (app *Application) renderExecLogTab(c *ui.Context, pal Palette, tab *WorkspaceTab) {
	allLogs := app.LogCollector.Snapshot()
	q := strings.ToLower(strings.TrimSpace(tab.ExecLogFilter))
	var filtered []model.ExecLogEntry
	if q == "" {
		filtered = allLogs
	} else {
		for _, e := range allLogs {
			if strings.Contains(strings.ToLower(e.Command), q) || strings.Contains(strings.ToLower(e.ConnName), q) {
				filtered = append(filtered, e)
			}
		}
	}

	ui.Column(c).
		Fill().
		Background(pal.CardBg).
		Border(1, pal.Border).
		Radius(8).
		Padding(10).
		Gap(10).
		Children(func() {
			ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "GUI 命令执行审计日志 (Execution Logs)").FontSize(14).Bold().TextColor(pal.TextPrimary)
					ui.TextInput(c, &tab.ExecLogFilter).Placeholder("过滤命令或连接名...").Width(240)
				})
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, fmt.Sprintf("显示 %d / %d 条", len(filtered), len(allLogs))).FontSize(12).TextColor(pal.TextSecondary)
					if ui.Button(c, "清空日志").Clicked() {
						app.LogCollector.Clear()
					}
				})
			})

			cols := []ui.TableColumn{
				{Title: "时间 (Time)", Width: 110, Fixed: true},
				{Title: "连接名称 (Connection)", Width: 170},
				{Title: "DB", Width: 55, Fixed: true},
				{Title: "耗时 (ms)", Width: 95, Align: ui.End},
				{Title: "执行命令与参数 (Command)", Width: 0},
				{Title: "状态 / 错误", Width: 160},
			}
			ui.Table(c, &tab.ExecLogTableState, cols, len(filtered), func(row, col int) {
				if row < 0 || row >= len(filtered) {
					return
				}
				e := filtered[row]
				switch col {
				case 0:
					ui.Text(c, e.Time).FontSize(12).TextColor(pal.TextSecondary)
				case 1:
					ui.Text(c, e.ConnName).FontSize(12).SingleLine()
				case 2:
					ui.Text(c, fmt.Sprintf("DB%d", e.DB)).FontSize(12).TextColor(pal.Accent)
				case 3:
					ui.Text(c, fmt.Sprintf("%.2f ms", e.DurationMs)).FontSize(12)
				case 4:
					ui.Text(c, e.Command).Font("Consolas").FontSize(12).SingleLine()
				case 5:
					if e.Error == "" {
						ui.Text(c, "OK").FontSize(12).TextColor(pal.Success)
					} else {
						ui.Text(c, e.Error).FontSize(12).TextColor(pal.Danger).SingleLine()
					}
				}
			}).Grow(1).FillWidth()
		})
}
