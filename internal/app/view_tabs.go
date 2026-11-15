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
	if idx < app.ActiveTabIdx {
		app.ActiveTabIdx--
	}
	if app.ActiveTabIdx >= len(app.Tabs) {
		app.ActiveTabIdx = len(app.Tabs) - 1
	}
	if app.ActiveTabIdx < 0 {
		app.ActiveTabIdx = 0
	}
	app.activateTab(app.ActiveTabIdx)
}

// activateTab 将标签内容与其连接工具上下文同步。
func (app *Application) activateTab(index int) {
	if index < 0 || index >= len(app.Tabs) {
		return
	}
	app.ActiveTabIdx = index
	if id := app.Tabs[index].ConnID; id != "" {
		if _, ok := app.findConnectionConfig(id); ok {
			app.ActiveConnID = id
		}
	}
}

// OpenOrUpdateStatusTab 打开或更新指定连接的 Server Status 监控仪表盘标签页
func (app *Application) OpenOrUpdateStatusTab(cfg model.ConnectionConfig, status *model.ServerStatus) {
	app.updateStatusTab(cfg, status, true)
}

// updateStatusTab 更新监控数据；后台响应不得抢走用户后来选择的页面。
func (app *Application) updateStatusTab(cfg model.ConnectionConfig, status *model.ServerStatus, activate bool) {
	tabID := "status:" + cfg.ID
	for i, t := range app.Tabs {
		if t.ID == tabID {
			t.Status = status
			if activate {
				app.activateTab(i)
			}
			return
		}
	}
	if !activate {
		return
	}
	tab := &WorkspaceTab{
		ID:       tabID,
		Title:    "Status: " + cfg.Name,
		Kind:     TabKindStatus,
		ConnID:   cfg.ID,
		ConnName: cfg.Name,
		Status:   status,
	}
	app.Tabs = append(app.Tabs, tab)
	app.activateTab(len(app.Tabs) - 1)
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
	requestedTabID := ""
	if app.ActiveTabIdx >= 0 && app.ActiveTabIdx < len(app.Tabs) {
		requestedTabID = app.Tabs[app.ActiveTabIdx].ID
	}
	requestedConnID := app.ActiveConnID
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
			currentTabID := ""
			if app.ActiveTabIdx >= 0 && app.ActiveTabIdx < len(app.Tabs) {
				currentTabID = app.Tabs[app.ActiveTabIdx].ID
			}
			app.updateStatusTab(cfg, status, app.ActiveConnID == requestedConnID && currentTabID == requestedTabID)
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
			app.activateTab(i)
			return
		}
	}
	dbIdx := 0
	if rt.Client != nil {
		dbIdx = rt.Client.CurrentDB
	}
	tab := &WorkspaceTab{
		ID:       tabID,
		Title:    "CLI: " + cfg.Name,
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
	app.activateTab(len(app.Tabs) - 1)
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
			app.activateTab(i)
			return
		}
	}
	tab := &WorkspaceTab{
		ID:                tabID,
		Title:             "PubSub: " + cfg.Name,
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
	app.activateTab(len(app.Tabs) - 1)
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
			app.activateTab(i)
			break
		}
	}
	if target == nil {
		target = &WorkspaceTab{
			ID:                tabID,
			Title:             "SlowLog: " + cfg.Name,
			Kind:              TabKindSlowLog,
			ConnID:            connID,
			ConnName:          cfg.Name,
			SlowLogCountInput: "128",
		}
		app.Tabs = append(app.Tabs, target)
		app.activateTab(len(app.Tabs) - 1)
	}
	app.reloadSlowLogAsync(target)
}

// OpenExecLogTab 打开或切换到全局 GUI 命令执行审计流水标签页
func (app *Application) OpenExecLogTab() {
	tabID := "execlog:global"
	for i, t := range app.Tabs {
		if t.ID == tabID {
			app.activateTab(i)
			return
		}
	}
	tab := &WorkspaceTab{
		ID:          tabID,
		Title:       "命令执行日志",
		Kind:        TabKindExecLog,
		SelectedRow: -1,
	}
	app.Tabs = append(app.Tabs, tab)
	app.activateTab(len(app.Tabs) - 1)
}

// renderWorkspace 绘制右侧多标签页栏与当前激活标签页的主视图
func (app *Application) renderWorkspace(c *ui.Context, pal Palette) {
	windowWidth, _ := c.Size()
	workspaceWidth := max(0, windowWidth-app.SidebarWidth)
	ui.Column(c).
		Fill().
		Background(pal.WindowBg).
		Padding(16).
		Gap(12).
		Children(func() {
			app.renderConnectionTools(c, pal)

			if len(app.Tabs) == 0 {
				app.renderEmptyWorkspaceWelcome(c, pal)
				return
			}

			// 顶部多标签页切换栏
			ui.Row(c).
				FillWidth().
				Background(pal.WindowBg).
				PaddingY(4).
				Gap(6).
				AlignItems(ui.Center).
				Justify(ui.SpaceBetween).
				Children(func() {
					ui.ScrollHorizontal(c).Grow(1).TrackScroll(&app.TabBarScroll).Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							for idx, tab := range app.Tabs {
								tIdx := idx
								tObj := tab
								isSelected := tIdx == app.ActiveTabIdx
								tabBg := pal.WindowBg
								tabBorder := pal.WindowBg
								if isSelected {
									tabBg = pal.AccentSoft
									tabBorder = pal.Accent
								}
								tab := ui.Row(c).Key(tObj.ID)
								widthChanged := app.LastTabBarRevealWorkspaceWidth != workspaceWidth
								if isSelected && (app.LastTabBarRevealID != tObj.ID || widthChanged) {
									// 只在活动标签变化或工作区可用宽度变化时请求一次滚入视野，保留用户之后的手动滚动位置。
									tab.ScrollIntoView()
									app.LastTabBarRevealID = tObj.ID
									app.LastTabBarRevealWorkspaceWidth = workspaceWidth
									if widthChanged {
										// Split 调整后的滚动位置在本帧布局后更新，再请求一帧让原生绘制缓存采用新几何。
										c.Invalidate()
									}
								}
								tab.
									Background(tabBg).
									Border(1, tabBorder).
									Radius(5).
									PaddingX(4).
									PaddingY(3).
									Gap(2).
									AlignItems(ui.Center).
									Children(func() {
										if actionButton(c, tObj.Title).MaxWidth(230).Background(tabBg).Border(0, tabBg).Tooltip(tObj.Title).Clicked() {
											app.activateTab(tIdx)
										}
										if actionButton(c, "×").Background(tabBg).Border(0, tabBg).Label("关闭标签页").Tooltip("关闭标签页").Clicked() {
											app.CloseTabByID(tObj.ID)
										}
									})
							}
						})
					})

					if len(app.Tabs) > 1 {
						if actionButton(c, "关闭全部").Clicked() {
							app.closeAllTabs()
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
	ui.Column(c).Fill().Center().Padding(32).Children(func() {
		ui.Column(c).Width(460).MaxWidthPercent(100).Gap(20).Children(func() {
			ui.Row(c).Gap(16).AlignItems(ui.Center).Children(func() {
				ui.Image(c, AppLogoSVG).Size(64, 64).Label("Redis-MUI Logo")
				ui.Column(c).Gap(6).Grow(1).Children(func() {
					ui.Text(c, "开始管理 Redis").FontSize(26).Bold().TextColor(pal.TextPrimary)
					ui.Text(c, "从左侧选择连接，或通过菜单「连接」添加实例。").FontSize(13).TextColor(pal.TextSecondary)
				})
			})
			ui.Divider(c)
			ui.Column(c).Gap(12).Children(func() {
				ui.Text(c, "连接后可以").FontSize(12).Bold().TextColor(pal.TextSecondary)
				ui.Text(c, "浏览键空间，查看和编辑数据").FontSize(13).TextColor(pal.TextPrimary)
				ui.Text(c, "查看实例状态、执行命令与订阅频道").FontSize(13).TextColor(pal.TextPrimary)
			})
			ui.Row(c).Gap(20).PaddingY(8).Children(func() {
				ui.Text(c, "Ctrl+N  新建连接").FontSize(11).TextColor(pal.TextSecondary)
				ui.Text(c, "Ctrl+T  切换主题").FontSize(11).TextColor(pal.TextSecondary)
			})
		})
	})
}

// renderConnectionTools 仅对当前已连接的实例展示工具，避免全局工具栏拥挤。
func (app *Application) renderConnectionTools(c *ui.Context, pal Palette) {
	rt, ok := app.Runtimes[app.ActiveConnID]
	if !ok || !rt.Connected {
		return
	}
	cfg, ok := app.findConnectionConfig(app.ActiveConnID)
	if !ok {
		return
	}
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, cfg.Name).Grow(1).FontSize(13).Bold().TextColor(pal.TextPrimary).SingleLine().Tooltip(cfg.Name)
			if cfg.ReadOnly {
				ui.Text(c, "只读连接").FontSize(11).TextColor(pal.Warning)
			}
		})
		ui.Toolbar(c, func() {
			for _, tool := range []struct {
				label string
				kind  TabKind
				tip   string
			}{
				{"Status 监控", TabKindStatus, "实例监控 (Ctrl+1)"},
				{"CLI 控制台", TabKindCLI, "CLI 控制台 (Ctrl+2)"},
				{"Pub/Sub", TabKindPubSub, "Pub/Sub (Ctrl+3)"},
				{"慢查询日志", TabKindSlowLog, "慢查询日志 (Ctrl+4)"},
			} {
				if actionButton(c, tool.label).Tooltip(tool.tip).Clicked() {
					app.openInstanceTool(tool.kind)
				}
			}
		}).FillWidth().Label("实例工具栏")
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

	// 小窗口保留完整监控面板的高度，通过外层滚动访问下方表格。
	_, windowHeight := c.Size()
	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).FillWidth().Height(max(620, windowHeight-205)).Gap(10).Children(func() {
			// 顶部标题与手动刷新栏
			ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Wrap().Gap(8).Children(func() {
				ui.Text(c, fmt.Sprintf("实例监控: %s (更新于 %s)", tab.ConnName, st.UpdatedAt.Format("15:04:05"))).
					FontSize(14).
					Bold().
					TextColor(pal.TextPrimary)
				ui.Row(c).Gap(8).Children(func() {
					if primaryActionButton(c, "立即刷新 INFO").Clicked() {
						app.RefreshServerStatusAsync(tab.ConnID)
					}
					if actionButton(c, "打开 CLI 终端").Clicked() {
						app.OpenCLITab(tab.ConnID)
					}
					if actionButton(c, "查看慢查询日志").Clicked() {
						app.OpenSlowLogTab(tab.ConnID)
					}
				})
			})

			// 4 张核心指标大卡片
			ui.Row(c).FillWidth().Gap(10).Wrap().Children(func() {
				RenderMetricCard(
					c, pal,
					"Redis 服务端",
					"v"+st.RedisVersion,
					fmt.Sprintf("模式: %s | 角色: %s", st.RedisMode, st.Role),
					fmt.Sprintf("运行时间: %d 天 (%d 秒)", st.UptimeDays, st.UptimeSeconds),
					pal.Accent,
				)
				RenderMetricCard(
					c, pal,
					"内存占用",
					st.UsedMemoryHuman,
					fmt.Sprintf("历史峰值: %s", st.UsedMemoryPeakHuman),
					fmt.Sprintf("碎片率: %s | Lua: %s", st.MemFragmentationRatio, st.UsedMemoryLuaHuman),
					pal.Warning,
				)
				RenderMetricCard(
					c, pal,
					"客户端连接",
					strconv.FormatInt(st.ConnectedClients, 10),
					fmt.Sprintf("阻塞客户端: %d | 从节点: %d", st.BlockedClients, st.ConnectedSlaves),
					fmt.Sprintf("累计连接数: %d", st.TotalConnectionsReceived),
					pal.Success,
				)
				RenderMetricCard(
					c, pal,
					"吞吐与命中",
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
					Width(300).
					FillHeight().
					Background(pal.CardBg).
					Border(1, pal.Border).
					Radius(8).
					Padding(10).
					Gap(8).
					Children(func() {
						ui.Text(c, "Keyspace (各数据库键数量统计)").FontSize(13).Bold().TextColor(pal.TextPrimary)
						cols := []ui.TableColumn{
							{Title: "DB", Width: 45, Fixed: true},
							{Title: "Keys", Width: 65, Align: ui.End},
							{Title: "Expires", Width: 65, Align: ui.End},
							{Title: "TTL (ms)", Width: 0, Align: ui.End},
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
						ui.Column(c).FillWidth().Gap(8).Children(func() {
							ui.Text(c, "INFO 全量配置与运行指标").FontSize(13).Bold().TextColor(pal.TextPrimary)
							ui.TextInput(c, &tab.InfoSearchInput).Label("搜索 INFO 指标").
								Placeholder("搜索参数名或值 (如 memory / replication)...").
								Width(190)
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
							{Title: "Section", Width: 90},
							{Title: "Parameter", Width: 0},
							{Title: "Value", Width: 110},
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
	})
}

// renderCLIConsoleTab 绘制内置交互式 Redis CLI 命令行终端
func (app *Application) renderCLIConsoleTab(c *ui.Context, pal Palette, tab *WorkspaceTab) {
	utilityPanel(c, pal, tab).Children(func() {
		utilityHeading(c, pal, "CLI 控制台", fmt.Sprintf("%s / DB%d", tab.ConnName, tab.DB))
		ui.Toolbar(c, func() {
			for _, cmd := range []string{"PING", "DBSIZE", "INFO server", "CLIENT LIST", "SLOWLOG GET 10", "TIME"} {
				if actionButton(c, cmd).Tooltip("执行 " + cmd).Clicked() {
					app.executeCLICommandAsync(tab, cmd)
				}
			}
			ui.Spacer(c)
			if actionButton(c, "清空输出").Clicked() {
				tab.CLIOutputLines = nil
			}
		}).FillWidth().Label("CLI 快捷命令")
		ui.Column(c).Grow(1).MinHeight(100).FillWidth().Background(pal.TerminalBg).Border(1, pal.Border).Radius(6).Padding(12).Children(func() {
			if len(tab.CLIOutputLines) == 0 {
				ui.Text(c, "暂无输出，输入命令或使用上方快捷命令开始。").FontSize(12).TextColor(pal.TextSecondary)
			}
			ui.List(c, &tab.CLIListState, len(tab.CLIOutputLines), func(i int) {
				line := tab.CLIOutputLines[i]
				color := pal.TerminalFg
				if strings.HasPrefix(line, "> ") {
					color = pal.Accent
				} else if strings.HasPrefix(line, "(error)") {
					color = pal.Danger
				} else if strings.HasPrefix(line, "#") {
					color = pal.TextSecondary
				}
				ui.Text(c, line).Font("Consolas").FontSize(13).TextColor(color).Selectable()
			}).Grow(1).FillWidth()
		})
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.End).Wrap().Children(func() {
			ui.Field(c, fmt.Sprintf("Redis 命令 / DB%d", tab.DB), func() {
				if ui.TextInput(c, &tab.CLICommandInput).Font("Consolas").Placeholder(`例如 PING 或 GET "my key"`).FillWidth().Submitted() {
					app.submitCLIInput(tab)
				}
			}).Grow(1).MinWidth(200)
			if actionButton(c, "上一条").Disabled(len(tab.CLIHistory) == 0).Clicked() {
				if tab.CLIHistoryIdx > 0 {
					tab.CLIHistoryIdx--
				}
				if tab.CLIHistoryIdx >= 0 && tab.CLIHistoryIdx < len(tab.CLIHistory) {
					tab.CLICommandInput = tab.CLIHistory[tab.CLIHistoryIdx]
				}
			}
			if primaryActionButton(c, "执行").Disabled(strings.TrimSpace(tab.CLICommandInput) == "").Clicked() {
				app.submitCLIInput(tab)
			}
		})
	})
}

// submitCLIInput 为按钮与回车共用输入提交行为。
func (app *Application) submitCLIInput(tab *WorkspaceTab) {
	command := strings.TrimSpace(tab.CLICommandInput)
	if command == "" {
		return
	}
	tab.CLICommandInput = ""
	app.executeCLICommandAsync(tab, command)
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
	_, height := c.Size()
	minimum := float32(640)
	if tab.PubSubSelectedRow >= 0 && tab.PubSubSelectedRow < len(tab.PubSubMessages) {
		minimum = 760
	}
	ui.Scroll(c).Key("pubsub:" + tab.ID).Fill().Children(func() {
		utilityPanel(c, pal, tab).Height(max(minimum, height-240)).Children(func() {
			utilityHeading(c, pal, "Pub/Sub", fmt.Sprintf("%s / 已收 %d 条消息", tab.ConnName, len(tab.PubSubMessages)))
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.End).Wrap().Children(func() {
				ui.Field(c, "订阅模式", func() {
					ui.TextInput(c, &tab.PubSubPattern).Placeholder("例如 order:* 或 *").FillWidth().Disabled(tab.Subscribing)
				}).Grow(1).MinWidth(200)
				label := "开始订阅"
				if tab.Subscribing {
					label = "停止订阅"
				}
				if actionButton(c, label).Width(100).Clicked() {
					if tab.Subscribing {
						if tab.CancelPubSub != nil {
							tab.CancelPubSub()
							tab.CancelPubSub = nil
						}
						tab.Subscribing = false
					} else {
						app.startPubSubSubscription(tab)
					}
				}
				if actionButton(c, "清空消息").Disabled(len(tab.PubSubMessages) == 0).Clicked() {
					tab.PubSubMessages = nil
					tab.PubSubSelectedRow = -1
				}
			})
			state := "尚未订阅，输入频道模式后开始监听。"
			color := pal.TextSecondary
			if tab.Subscribing {
				state = "正在监听匹配频道的新消息"
				color = pal.Success
			}
			ui.Text(c, state).FontSize(12).TextColor(color)
			utilityError(c, pal, tab.ErrorMsg)
			cols := []ui.TableColumn{{Title: "时间", Width: 100, Fixed: true}, {Title: "频道", Width: 140, Sortable: true}, {Title: "模式", Width: 85}, {Title: "消息内容", Width: 0}}
			tab.PubSubTableState.Selected = &tab.PubSubSelectedRow
			ui.Table(c, &tab.PubSubTableState, cols, len(tab.PubSubMessages), func(row, col int) {
				m := tab.PubSubMessages[row]
				text := ""
				color := pal.TextPrimary
				switch col {
				case 0:
					text = m.Time
					color = pal.TextSecondary
				case 1:
					text = m.Channel
				case 2:
					text = m.Pattern
					color = pal.TextSecondary
				case 3:
					text = m.Payload
				}
				ui.Text(c, text).FontSize(12).TextColor(utilityCellColor(c, row == tab.PubSubSelectedRow, color)).SingleLine()
			}).Grow(1).MinHeight(120).FillWidth()
			if tab.PubSubSelectedRow >= 0 && tab.PubSubSelectedRow < len(tab.PubSubMessages) {
				utilityDetail(c, pal, "消息详情", tab.PubSubMessages[tab.PubSubSelectedRow].Payload)
			} else if len(tab.PubSubMessages) == 0 {
				ui.Text(c, "暂无消息，开始订阅后等待发布。").FontSize(12).TextColor(pal.TextSecondary)
			}
			ui.Divider(c)
			ui.Text(c, "发布消息").FontSize(13).Bold().TextColor(pal.TextPrimary)
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.End).Children(func() {
				ui.Field(c, "目标频道", func() { ui.TextInput(c, &tab.PublishChannel).Placeholder("channel:name").FillWidth() }).Grow(1)
				if primaryActionButton(c, "发布").Disabled(app.keyDetailReadOnly(tab) || tab.Loading || strings.TrimSpace(tab.PublishChannel) == "").Clicked() {
					app.publishMessageAsync(tab)
				}
			})
			ui.Field(c, "消息正文", func() { ui.TextArea(c, &tab.PublishPayload).Font("Consolas").Height(80).FillWidth() }).FillWidth()
			if app.keyDetailReadOnly(tab) {
				ui.Text(c, "只读连接，消息发布不可用").FontSize(11).TextColor(pal.Warning)
			}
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
	tab.ErrorMsg = ""
	tab.Subscribing = true
	pattern := tab.PubSubPattern

	go func() {
		err := rt.Client.SubscribePattern(ctx, pattern, func(msg model.PubSubMessage) {
			app.RunUI(func() {
				if ctx.Err() != nil {
					return
				}
				tab.PubSubMessages = append(tab.PubSubMessages, msg)
			})
		})
		app.RunUI(func() {
			// 主动停止或被后一次订阅取代时，不覆盖新订阅的状态。
			if ctx.Err() != nil {
				return
			}
			tab.Subscribing = false
			if err != nil {
				tab.ErrorMsg = err.Error()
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
	if ch == "" || tab.Loading {
		return
	}
	tab.Loading = true
	tab.ErrorMsg = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		receivers, err := rt.Client.PublishMessage(ctx, ch, payload)
		app.RunUI(func() {
			tab.Loading = false
			if err != nil {
				tab.ErrorMsg = err.Error()
				app.SetStatus("发布消息失败: %v", err)
				return
			}
			app.SetStatus("已向频道 [%s] 发布消息，收到该消息的订阅者数: %d", ch, receivers)
		})
	}()
}

// renderSlowLogTab 绘制 Redis 慢查询日志分析页
func (app *Application) renderSlowLogTab(c *ui.Context, pal Palette, tab *WorkspaceTab) {
	utilityScrollablePanel(c, pal, tab, 560, func() {
		utilityHeading(c, pal, "慢查询日志", fmt.Sprintf("%s / %d 条记录", tab.ConnName, len(tab.SlowLogs)))
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.End).Children(func() {
			ui.Field(c, "读取条数", func() { ui.TextInput(c, &tab.SlowLogCountInput).Width(110) })
			if actionButton(c, "刷新慢日志").Disabled(tab.Loading).Clicked() {
				app.reloadSlowLogAsync(tab)
			}
			if tab.Loading {
				ui.Text(c, "正在读取…").FontSize(12).TextColor(pal.TextSecondary)
			}
		})
		utilityError(c, pal, tab.ErrorMsg)
		cols := []ui.TableColumn{{Title: "ID", Width: 45, Fixed: true}, {Title: "时间", Width: 135}, {Title: "耗时 μs", Width: 85, Align: ui.End, Sortable: true}, {Title: "命令", Width: 0}, {Title: "客户端", Width: 110}}
		tab.SlowLogTableState.Selected = &tab.SelectedRow
		ui.Table(c, &tab.SlowLogTableState, cols, len(tab.SlowLogs), func(row, col int) {
			item := tab.SlowLogs[row]
			text := ""
			color := pal.TextPrimary
			switch col {
			case 0:
				text = strconv.FormatInt(item.ID, 10)
				color = pal.TextSecondary
			case 1:
				text = item.Timestamp
			case 2:
				text = strconv.FormatInt(item.DurationMicros, 10)
				color = pal.Warning
			case 3:
				text = item.Command
			case 4:
				text = item.ClientAddr
				color = pal.TextSecondary
			}
			ui.Text(c, text).Font("Consolas").FontSize(12).TextColor(utilityCellColor(c, row == tab.SelectedRow, color)).SingleLine()
		}).Grow(1).MinHeight(90).FillWidth()
		if len(tab.SlowLogs) == 0 && !tab.Loading {
			ui.Text(c, "暂无慢查询记录，刷新以读取服务器日志。").FontSize(12).TextColor(pal.TextSecondary)
		}
		if tab.SelectedRow >= 0 && tab.SelectedRow < len(tab.SlowLogs) {
			utilityDetail(c, pal, "命令详情", tab.SlowLogs[tab.SelectedRow].Command)
		}
	})
}

// reloadSlowLogAsync 异步拉取指定连接的慢查询日志
func (app *Application) reloadSlowLogAsync(tab *WorkspaceTab) {
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected || rt.Client == nil || tab.Loading {
		return
	}
	cnt, _ := strconv.ParseInt(strings.TrimSpace(tab.SlowLogCountInput), 10, 64)
	if cnt <= 0 {
		cnt = 128
	}
	tab.Loading = true
	tab.ErrorMsg = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		items, err := rt.Client.FetchSlowLogs(ctx, cnt)
		app.RunUI(func() {
			tab.Loading = false
			if err != nil {
				tab.ErrorMsg = err.Error()
				app.SetStatus("拉取慢日志失败: %v", err)
				return
			}
			tab.SlowLogs = items
			tab.SelectedRow = -1
			app.SetStatus("已刷新慢查询日志 (%d 条)", len(items))
		})
	}()
}

// renderExecLogTab 绘制 GUI 内部执行的底层 Redis 命令审计日志表
func (app *Application) renderExecLogTab(c *ui.Context, pal Palette, tab *WorkspaceTab) {
	all := app.LogCollector.Snapshot()
	q := strings.ToLower(strings.TrimSpace(tab.ExecLogFilter))
	rows := make([]model.ExecLogEntry, 0, len(all))
	for _, item := range all {
		if q == "" || strings.Contains(strings.ToLower(item.Command), q) || strings.Contains(strings.ToLower(item.ConnName), q) {
			rows = append(rows, item)
		}
	}
	if tab.ExecLogSelected != nil {
		tab.SelectedRow = -1
		for i, item := range rows {
			if item == *tab.ExecLogSelected {
				tab.SelectedRow = i
				break
			}
		}
		if tab.SelectedRow < 0 {
			tab.ExecLogSelected = nil
		}
	} else if tab.SelectedRow >= 0 && tab.SelectedRow < len(rows) {
		selected := rows[tab.SelectedRow]
		tab.ExecLogSelected = &selected
	}
	utilityScrollablePanel(c, pal, tab, 560, func() {
		utilityHeading(c, pal, "命令日志", fmt.Sprintf("显示 %d / %d 条", len(rows), len(all)))
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.End).Children(func() {
			ui.Field(c, "筛选命令或连接", func() {
				if ui.TextInput(c, &tab.ExecLogFilter).Placeholder("输入命令或连接名称").FillWidth().Changed() {
					tab.SelectedRow = -1
					tab.ExecLogSelected = nil
				}
			}).Grow(1)
			if actionButton(c, "清除筛选").Disabled(tab.ExecLogFilter == "").Clicked() {
				tab.ExecLogFilter = ""
				tab.SelectedRow = -1
				tab.ExecLogSelected = nil
			}
			if actionButton(c, "清空日志").Disabled(len(all) == 0).Clicked() {
				app.LogCollector.Clear()
				tab.SelectedRow = -1
				tab.ExecLogSelected = nil
			}
		})
		cols := []ui.TableColumn{{Title: "时间", Width: 90, Fixed: true}, {Title: "连接", Width: 100}, {Title: "DB", Width: 40, Fixed: true}, {Title: "耗时 ms", Width: 70, Align: ui.End}, {Title: "命令", Width: 0}, {Title: "状态", Width: 90}}
		tab.ExecLogTableState.Selected = &tab.SelectedRow
		if ui.Table(c, &tab.ExecLogTableState, cols, len(rows), func(row, col int) {
			item := rows[row]
			text := ""
			color := pal.TextPrimary
			switch col {
			case 0:
				text = item.Time
				color = pal.TextSecondary
			case 1:
				text = item.ConnName
			case 2:
				text = strconv.Itoa(item.DB)
			case 3:
				text = fmt.Sprintf("%.2f", item.DurationMs)
			case 4:
				text = item.Command
			case 5:
				if item.Error == "" {
					text = "成功"
					color = pal.Success
				} else {
					text = "失败"
					color = pal.Danger
				}
			}
			ui.Text(c, text).FontSize(12).TextColor(utilityCellColor(c, row == tab.SelectedRow, color)).SingleLine()
		}).Grow(1).MinHeight(90).FillWidth().Changed() {
			if tab.SelectedRow >= 0 && tab.SelectedRow < len(rows) {
				selected := rows[tab.SelectedRow]
				tab.ExecLogSelected = &selected
			}
		}
		if len(rows) == 0 {
			empty := "暂无命令日志，执行 Redis 操作后将在此记录。"
			if q != "" {
				empty = "没有匹配的日志，可清除筛选后重试。"
			}
			ui.Text(c, empty).FontSize(12).TextColor(pal.TextSecondary)
		}
		if tab.SelectedRow >= 0 && tab.SelectedRow < len(rows) {
			item := rows[tab.SelectedRow]
			detail := item.Command
			if item.Error != "" {
				detail += "\n错误: " + item.Error
			}
			utilityDetail(c, pal, "日志详情", detail)
		}
	})
}
