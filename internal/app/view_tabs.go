package app

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"redis-mui/internal/model"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// connectionToolsKey 描述右侧实例工具栏随活动连接与在线状态重建的键值
type connectionToolsKey struct {
	connID      string
	connVersion uint64
	connected   bool
}

// infoRow 描述 INFO 指标检索表中的单条参数行
type infoRow struct {
	id      string
	section string
	key     string
	val     string
}

// indexedCLILine 为 CLI 输出虚拟列表提供带行号索引的值项
type indexedCLILine struct {
	index int
	line  string
}

// indexedPubSubMsg 为 Pub/Sub 消息表提供带行号索引的值项
type indexedPubSubMsg struct {
	index int
	msg   model.PubSubMessage
}

// indexedSlowLog 为慢查询日志表提供带行号索引的值项
type indexedSlowLog struct {
	index int
	item  model.SlowLogItem
}

// indexedExecLog 为命令执行审计表提供带行号索引的值项
type indexedExecLog struct {
	index int
	entry model.ExecLogEntry
}

// execLogWatchKey 作为命令执行日志选中同步的比较键，仅在版本号或筛选条件变化时触发重对齐
type execLogWatchKey struct {
	version uint64
	filter  string
}

// CloseTabByID 根据标签页 ID 关闭标签页，若标签页含活动的 Pub/Sub 订阅协程则自动终止
func (app *Application) CloseTabByID(tabID string) {
	tabs := app.Tabs.Peek()
	idx := -1
	for i, t := range tabs {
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
	next := make([]*WorkspaceTab, 0, len(tabs)-1)
	next = append(next, tabs[:idx]...)
	next = append(next, tabs[idx+1:]...)

	active := app.ActiveTabIdx.Peek()
	if idx < active {
		active--
	}
	if active >= len(next) {
		active = len(next) - 1
	}
	if active < 0 {
		active = 0
	}
	app.Tabs.Set(next)
	if len(next) == 0 {
		app.ActiveTabIdx.Set(0)
		return
	}
	app.activateTab(active)
}

// activateTab 将标签内容与其连接工具上下文同步。
func (app *Application) activateTab(index int) {
	tabs := app.Tabs.Peek()
	if index < 0 || index >= len(tabs) {
		return
	}
	app.ActiveTabIdx.Set(index)
	if id := tabs[index].ConnID; id != "" {
		if _, ok := app.findConnectionConfig(id); ok {
			app.ActiveConnID.Set(id)
		}
	}
}

// replaceActiveTab 使用新视图替换当前右侧工作区内容，并自动释放旧视图上的 Pub/Sub 订阅协程
func (app *Application) replaceActiveTab(tab *WorkspaceTab) {
	if tab == nil {
		return
	}
	for _, existing := range app.Tabs.Peek() {
		if existing != tab && existing.CancelPubSub != nil {
			existing.CancelPubSub()
			existing.CancelPubSub = nil
		}
	}
	app.Tabs.Set([]*WorkspaceTab{tab})
	app.activateTab(0)
}

// OpenOrUpdateStatusTab 打开或更新指定连接的 Server Status 监控仪表盘视图
func (app *Application) OpenOrUpdateStatusTab(cfg model.ConnectionConfig, status *model.ServerStatus) {
	app.updateStatusTab(cfg, status, true)
}

// updateStatusTab 更新监控数据；后台响应不得抢走用户后来选择的页面。
func (app *Application) updateStatusTab(cfg model.ConnectionConfig, status *model.ServerStatus, activate bool) {
	tabID := "status:" + cfg.ID
	for i, t := range app.Tabs.Peek() {
		if t.ID == tabID {
			t.Status.Set(status)
			if activate {
				app.activateTab(i)
			}
			return
		}
	}
	if !activate {
		return
	}
	tab := NewWorkspaceTab(tabID, "Status: "+cfg.Name, TabKindStatus, cfg.ID, cfg.Name)
	tab.Status.Set(status)
	app.replaceActiveTab(tab)
}

// RefreshServerStatusAsync 异步刷新指定连接的 INFO 状态并替换显示 Status 监控视图
func (app *Application) RefreshServerStatusAsync(connID string) {
	cfg, ok := app.findConnectionConfig(connID)
	if !ok {
		return
	}
	rt := app.ensureRuntime(connID)
	if !rt.Connected.Peek() || rt.Client == nil {
		return
	}
	tabs := app.Tabs.Peek()
	activeIdx := app.ActiveTabIdx.Peek()
	requestedTabID := ""
	if activeIdx >= 0 && activeIdx < len(tabs) {
		requestedTabID = tabs[activeIdx].ID
	}
	requestedConnID := app.ActiveConnID.Peek()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		status, dbMap, err := rt.Client.FetchServerStatus(ctx)
		app.RunUI(func() {
			if err != nil {
				app.SetStatus("刷新服务器状态失败: %v", err)
				return
			}
			rt.DBCounts.Set(dbMap)
			curTabs := app.Tabs.Peek()
			curIdx := app.ActiveTabIdx.Peek()
			currentTabID := ""
			if curIdx >= 0 && curIdx < len(curTabs) {
				currentTabID = curTabs[curIdx].ID
			}
			app.updateStatusTab(cfg, status, app.ActiveConnID.Peek() == requestedConnID && currentTabID == requestedTabID)
			app.SetStatus("已刷新 [%s] 服务器监控指标", cfg.Name)
		})
	}()
}

// OpenCLITab 替换打开指定连接的交互式 Redis CLI 控制台视图
func (app *Application) OpenCLITab(connID string) {
	cfg, ok := app.findConnectionConfig(connID)
	if !ok {
		return
	}
	rt := app.ensureRuntime(connID)
	tabID := "cli:" + connID
	for i, t := range app.Tabs.Peek() {
		if t.ID == tabID {
			app.activateTab(i)
			return
		}
	}
	dbIdx := 0
	if rt.Client != nil {
		dbIdx = rt.Client.CurrentDB
	}
	tab := NewWorkspaceTab(tabID, "CLI: "+cfg.Name, TabKindCLI, connID, cfg.Name)
	tab.DB.Set(dbIdx)
	tab.CLIOutputLines.Set([]string{
		fmt.Sprintf("# 已连接至 %s (%s:%d) [DB%d]", cfg.Name, cfg.Host, cfg.Port, dbIdx),
		"# 输入任意 Redis 命令并回车执行（例如: PING, INFO server, SET k v, HGETALL h）",
	})
	app.replaceActiveTab(tab)
}

// OpenPubSubTab 替换打开指定连接的 Pub/Sub 消息订阅与发布视图
func (app *Application) OpenPubSubTab(connID string) {
	cfg, ok := app.findConnectionConfig(connID)
	if !ok {
		return
	}
	tabID := "pubsub:" + connID
	for i, t := range app.Tabs.Peek() {
		if t.ID == tabID {
			app.activateTab(i)
			return
		}
	}
	tab := NewWorkspaceTab(tabID, "PubSub: "+cfg.Name, TabKindPubSub, connID, cfg.Name)
	tab.PubSubPattern.Set("*")
	tab.PublishChannel.Set("channel:test")
	tab.PublishPayload.Set(`{"msg":"hello from redis-mui"}`)
	tab.PubSubSelectedRow.Set(-1)
	app.replaceActiveTab(tab)
}

// OpenSlowLogTab 替换打开指定连接的慢查询日志视图并异步拉取最新记录
func (app *Application) OpenSlowLogTab(connID string) {
	cfg, ok := app.findConnectionConfig(connID)
	if !ok {
		return
	}
	tabID := "slowlog:" + connID
	var target *WorkspaceTab
	for i, t := range app.Tabs.Peek() {
		if t.ID == tabID {
			target = t
			app.activateTab(i)
			break
		}
	}
	if target == nil {
		target = NewWorkspaceTab(tabID, "SlowLog: "+cfg.Name, TabKindSlowLog, connID, cfg.Name)
		target.SlowLogCountInput.Set("128")
		app.replaceActiveTab(target)
	}
	app.reloadSlowLogAsync(target)
}

// OpenExecLogTab 替换打开全局 GUI 命令执行审计流水视图
func (app *Application) OpenExecLogTab() {
	tabID := "execlog:global"
	for i, t := range app.Tabs.Peek() {
		if t.ID == tabID {
			app.activateTab(i)
			return
		}
	}
	tab := NewWorkspaceTab(tabID, "命令执行日志", TabKindExecLog, "", "")
	tab.SelectedRow.Set(-1)
	app.replaceActiveTab(tab)
}

// renderRightWorkspace 绘制右侧工作区：顶部保留横跨的当前连接实例工具栏，下方为键空间与键详情/工具视图左右分栏
func (app *Application) renderRightWorkspace() {
	hasConnectedTools := ui.NewMemo(func() bool {
		_ = app.ConnectionsVersion.Get()
		id := app.ActiveConnID.Get()
		if id == "" {
			return false
		}
		rt := app.ensureRuntime(id)
		_, ok := app.findConnectionConfig(id)
		return ok && rt.Connected.Get()
	})

	ui.Column().
		Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(colWindowBg)).
		Children(func() {
			// 顶部横跨区：仅保留当前连接的实例工具栏（Status/CLI/PubSub/慢查询），移除多标签栏
			ui.Show(hasConnectedTools, func() {
				ui.Column().
					Style(s.Width(s.Fill), s.Background(colHeaderBg), s.Padding(8, 12, 8, 12)).
					Children(func() {
						app.renderConnectionTools()
					})
				ui.Divider()
			})

			// 下方左右分栏：第二栏键空间数据 + 第三栏当前替换展示的键详情或实例工具视图
			ui.Row().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
				ui.Split(app.KeyspacePaneWidth, app.renderKeyspacePane, app.renderDetailWorkspace).
					Reset(defaultKeyspacePaneWidth).
					Limits(ui.SplitLimits{FirstMin: minKeyspacePaneWidth, FirstMax: maxKeyspacePaneWidth, SecondMin: minDetailPaneWidth}).
					Style(s.Width(s.Fill), s.Height(s.Fill))
			})
		})
}

// renderDetailWorkspace 绘制第三栏（键详情及当前激活工具页正文，无标签时显示欢迎页）
func (app *Application) renderDetailWorkspace() {
	hasTabs := ui.NewMemo(func() bool { return len(app.Tabs.Get()) > 0 })
	ui.Column().
		Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(colWindowBg), s.Padding(10)).
		Children(func() {
			ui.Show(
				hasTabs,
				func() {
					ui.DynamicOn(
						func() *WorkspaceTab {
							tabs := app.Tabs.Get()
							idx := app.ActiveTabIdx.Get()
							if idx < 0 || idx >= len(tabs) {
								return nil
							}
							return tabs[idx]
						},
						func(activeTab *WorkspaceTab) {
							if activeTab == nil {
								return
							}
							switch activeTab.Kind {
							case TabKindStatus:
								app.renderStatusDashboardTab(activeTab)
							case TabKindKeyDetail:
								app.renderKeyDetailTab(activeTab)
							case TabKindCLI:
								app.renderCLIConsoleTab(activeTab)
							case TabKindPubSub:
								app.renderPubSubTab(activeTab)
							case TabKindSlowLog:
								app.renderSlowLogTab(activeTab)
							case TabKindExecLog:
								app.renderExecLogTab(activeTab)
							}
						},
					)
				},
				app.renderEmptyWorkspaceWelcome,
			)
		})
}

// renderEmptyWorkspaceWelcome 当第三栏没有任何打开标签页时渲染快捷工作台欢迎页
func (app *Application) renderEmptyWorkspaceWelcome() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(24)).Children(func() {
		ui.Column().Style(s.Width(440), s.MaxWidth(s.Percent(100)), s.Gap(18)).Children(func() {
			ui.Row().Style(s.Gap(16), s.Align(s.Center)).Children(func() {
				ui.Image(AppLogoSVG).Style(s.Width(64), s.Height(64)).Label("Redis-MUI Logo")
				ui.Column().Style(s.Gap(6), s.Grow(1)).Children(func() {
					ui.Text("开始管理 Redis").Style(s.FontSize(26), s.FontWeight(s.Bold), s.TextColor(colTextPrimary))
					ui.Text("第一栏选择连接，第二栏浏览键空间，第三栏查看与编辑键详情。").Style(s.FontSize(13), s.TextColor(colTextSecondary))
				})
			})
			ui.Divider()
			ui.Column().Style(s.Gap(12)).Children(func() {
				ui.Text("在连接栏切换实例与数据库，键空间栏即时同步对应数据").Style(s.FontSize(13), s.TextColor(colTextPrimary))
				ui.Text("点击任意键名或顶部工具即可在右侧内容区即时切换查看与编辑").Style(s.FontSize(13), s.TextColor(colTextPrimary))
			})
			ui.Row().Style(s.Gap(20), s.Padding(8, 0, 8, 0)).Children(func() {
				ui.Text("Ctrl+N  新建连接").Style(s.FontSize(11), s.TextColor(colTextSecondary))
				ui.Text("Ctrl+T  切换主题").Style(s.FontSize(11), s.TextColor(colTextSecondary))
			})
		})
	})
}

// renderConnectionTools 仅对当前已连接的实例展示工具，与连接标题同一横排以保持顶部横跨区紧凑。
func (app *Application) renderConnectionTools() {
	ui.DynamicOn(
		func() connectionToolsKey {
			id := app.ActiveConnID.Get()
			ver := app.ConnectionsVersion.Get()
			if id == "" {
				return connectionToolsKey{connVersion: ver}
			}
			rt := app.ensureRuntime(id)
			return connectionToolsKey{
				connID:      id,
				connVersion: ver,
				connected:   rt.Connected.Get(),
			}
		},
		func(state connectionToolsKey) {
			if state.connID == "" || !state.connected {
				return
			}
			cfg, ok := app.findConnectionConfig(state.connID)
			if !ok {
				return
			}
			ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center), s.Wrap(true)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					ui.Text(cfg.Name).
						Style(s.MaxWidth(200), s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(colTextPrimary), s.SingleLine(true)).
						Tooltip(cfg.Name)
					if cfg.ReadOnly {
						ui.Text("只读连接").Style(s.FontSize(11), s.TextColor(colWarning))
					}
				})
				ui.Toolbar(func() {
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
						t := tool
						isActiveTool := func() bool {
							tabs := app.Tabs.Get()
							idx := app.ActiveTabIdx.Get()
							return idx >= 0 && idx < len(tabs) && tabs[idx].Kind == t.kind && tabs[idx].ConnID == state.connID
						}
						btnBg := func() s.Color {
							if isActiveTool() {
								return colAccentSoft
							}
							return s.Transparent
						}
						btnBorder := func() s.Color {
							if isActiveTool() {
								return colAccent
							}
							return s.Transparent
						}
						actionButton(t.label).
							Tooltip(t.tip).
							Style(
								s.Background(btnBg),
								s.BorderWidth(1),
								s.BorderColor(btnBorder),
								s.Hover(s.Background(colElevatedBg)),
							).
							OnClick(func() {
								app.openInstanceTool(t.kind)
							})
					}
				}).Style(s.Grow(1), s.MinWidth(430), s.Padding(0)).Label("实例工具栏")
			})
		},
	)
}

// renderStatusDashboardTab 绘制 Server Status 实时监控仪表盘（复刻 ARDM 状态监控大盘）
func (app *Application) renderStatusDashboardTab(tab *WorkspaceTab) {
	windowSize := ui.Current().Size()
	ui.DynamicOn(tab.Status.Get, func(st *model.ServerStatus) {
		if st == nil {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text("暂无监控数据").Style(s.TextColor(colTextSecondary))
			})
			return
		}

		// 小窗口保留完整监控面板的高度，通过外层滚动访问下方表格。
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Column().
				Style(
					s.Width(s.Fill),
					s.Height(func() float32 {
						size := windowSize.Get()
						minHeight := float32(620)
						if app.workspaceWidth(size.Width) < 680 {
							minHeight = 760
						}
						return max(minHeight, size.Height-205)
					}),
					s.Gap(10),
				).
				Children(func() {
					// 顶部标题与手动刷新栏
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Wrap(true), s.Gap(8)).Children(func() {
						ui.Text(fmt.Sprintf("实例监控: %s (更新于 %s)", tab.ConnName, st.UpdatedAt.Format("15:04:05"))).
							Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(colTextPrimary))
						ui.Row().Style(s.Gap(8)).Children(func() {
							primaryActionButton("立即刷新 INFO").OnClick(func() {
								app.RefreshServerStatusAsync(tab.ConnID)
							})
							actionButton("打开 CLI 终端").OnClick(func() {
								app.OpenCLITab(tab.ConnID)
							})
							actionButton("查看慢查询日志").OnClick(func() {
								app.OpenSlowLogTab(tab.ConnID)
							})
						})
					})

					// 4 张核心指标大卡片
					ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Wrap(true)).Children(func() {
						RenderMetricCard(
							"Redis 服务端",
							func() string { return "v" + st.RedisVersion },
							func() string { return fmt.Sprintf("模式: %s | 角色: %s", st.RedisMode, st.Role) },
							func() string { return fmt.Sprintf("运行时间: %d 天 (%d 秒)", st.UptimeDays, st.UptimeSeconds) },
						)
						RenderMetricCard(
							"内存占用",
							func() string { return st.UsedMemoryHuman },
							func() string { return fmt.Sprintf("历史峰值: %s", st.UsedMemoryPeakHuman) },
							func() string {
								return fmt.Sprintf("碎片率: %s | Lua: %s", st.MemFragmentationRatio, st.UsedMemoryLuaHuman)
							},
						)
						RenderMetricCard(
							"客户端连接",
							func() string { return strconv.FormatInt(st.ConnectedClients, 10) },
							func() string {
								return fmt.Sprintf("阻塞客户端: %d | 从节点: %d", st.BlockedClients, st.ConnectedSlaves)
							},
							func() string { return fmt.Sprintf("累计连接数: %d", st.TotalConnectionsReceived) },
						)
						RenderMetricCard(
							"吞吐与命中",
							func() string { return fmt.Sprintf("%d ops/s", st.InstantaneousOpsPerSec) },
							func() string {
								return fmt.Sprintf("缓存命中率: %s (Hits: %d)", st.HitRatePercent, st.KeyspaceHits)
							},
							func() string { return fmt.Sprintf("累计执行命令: %d", st.TotalCommandsProcessed) },
						)
					})

					// 下半部分：宽工作区左右分栏，窄工作区上下堆叠防止表格被挤压
					renderKeyspaceStatsCard := func(compact bool) {
						cardStyle := s.Of(s.Width(260), s.Height(s.Fill), s.Background(colCardBg), s.BorderWidth(1), s.BorderColor(colBorder), s.Radius(8), s.Padding(10), s.Gap(8))
						if compact {
							cardStyle = s.Of(s.Width(s.Fill), s.Height(180), s.Background(colCardBg), s.BorderWidth(1), s.BorderColor(colBorder), s.Radius(8), s.Padding(10), s.Gap(8))
						}
						ui.Column().
							Style(cardStyle).
							Children(func() {
								ui.Text("Keyspace (各数据库键数量统计)").Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(colTextPrimary))
								cols := []ui.TableColumn{
									{Title: "DB", Width: 45, Fixed: true},
									{Title: "Keys", Width: 65, Align: s.End},
									{Title: "Expires", Width: 65, Align: s.End},
									{Title: "TTL (ms)", Width: 0, Align: s.End},
								}
								ui.Table(
									st.KeyspaceStats,
									func(it model.KeyspaceDBStat) int { return it.DBIndex },
									cols,
									func(item model.KeyspaceDBStat, col int) {
										switch col {
										case 0:
											ui.Text(fmt.Sprintf("db%d", item.DBIndex)).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(colAccent))
										case 1:
											ui.Text(strconv.FormatInt(item.Keys, 10)).Style(s.FontSize(12))
										case 2:
											ui.Text(strconv.FormatInt(item.Expires, 10)).Style(s.FontSize(12))
										case 3:
											ui.Text(strconv.FormatInt(item.AvgTTL, 10)).Style(s.FontSize(12), s.TextColor(colTextSecondary))
										}
									},
								).Style(s.Grow(1), s.Width(s.Fill))
							})
					}

					renderInfoParamsCard := func(compact bool) {
						cardStyle := s.Of(s.Grow(1), s.Height(s.Fill), s.Background(colCardBg), s.BorderWidth(1), s.BorderColor(colBorder), s.Radius(8), s.Padding(10), s.Gap(8))
						if compact {
							cardStyle = s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(240), s.Background(colCardBg), s.BorderWidth(1), s.BorderColor(colBorder), s.Radius(8), s.Padding(10), s.Gap(8))
						}
						ui.Column().
							Style(cardStyle).
							Children(func() {
								ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
									ui.Text("INFO 全量配置与运行指标").Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(colTextPrimary))
									ui.TextInput(tab.InfoSearchInput).
										Placeholder("搜索参数名或值 (如 memory / replication)...").
										Label("搜索 INFO 指标").
										Style(s.Width(s.Fill))
								})

								flatInfo := ui.NewMemoFunc(func() []infoRow {
									var out []infoRow
									q := strings.ToLower(strings.TrimSpace(tab.InfoSearchInput.Get()))
									for sec, kvMap := range st.RawSections {
										for k, v := range kvMap {
											if q != "" && !strings.Contains(strings.ToLower(sec), q) && !strings.Contains(strings.ToLower(k), q) && !strings.Contains(strings.ToLower(v), q) {
												continue
											}
											out = append(out, infoRow{
												id:      sec + "\x00" + k,
												section: sec,
												key:     k,
												val:     v,
											})
										}
									}
									sort.Slice(out, func(i, j int) bool {
										if out[i].section != out[j].section {
											return out[i].section < out[j].section
										}
										return out[i].key < out[j].key
									})
									return out
								}, slices.Equal)

								cols := []ui.TableColumn{
									{Title: "Section", Width: 90},
									{Title: "Parameter", Width: 0},
									{Title: "Value", Width: 110},
								}
								ui.Table(
									flatInfo,
									func(r infoRow) string { return r.id },
									cols,
									func(r infoRow, col int) {
										switch col {
										case 0:
											ui.Text(r.section).Style(s.FontSize(12), s.TextColor(colAccent))
										case 1:
											ui.Text(r.key).Style(s.FontSize(12), s.FontWeight(s.Bold), s.SingleLine(true))
										case 2:
											ui.Text(r.val).Style(s.FontSize(12), s.SingleLine(true))
										}
									},
								).Style(s.Grow(1), s.Width(s.Fill))
							})
					}

					ui.DynamicOn(
						func() bool { return app.workspaceWidth(windowSize.Get().Width) < 680 },
						func(compact bool) {
							if compact {
								ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Gap(10)).Children(func() {
									renderKeyspaceStatsCard(true)
									renderInfoParamsCard(true)
								})
								return
							}
							ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.Gap(10)).Children(func() {
								renderKeyspaceStatsCard(false)
								renderInfoParamsCard(false)
							})
						},
					)
				})
		})
	})
}

// renderCLIConsoleTab 绘制内置交互式 Redis CLI 命令行终端
func (app *Application) renderCLIConsoleTab(tab *WorkspaceTab) {
	utilityPanel(tab).Children(func() {
		utilityHeading("CLI 控制台", func() string {
			return fmt.Sprintf("%s / DB%d", tab.ConnName, tab.DB.Get())
		})
		ui.Toolbar(func() {
			for _, cmd := range []string{"PING", "DBSIZE", "INFO server", "CLIENT LIST", "SLOWLOG GET 10", "TIME"} {
				c := cmd
				actionButton(c).Tooltip("执行 " + c).OnClick(func() {
					app.executeCLICommandAsync(tab, c)
				})
			}
			ui.Spacer()
			actionButton("清空输出").OnClick(func() {
				tab.CLIOutputLines.Set(nil)
			})
		}).Style(s.Width(s.Fill)).Label("CLI 快捷命令")

		ui.Column().
			Style(s.Grow(1), s.MinHeight(100), s.Width(s.Fill), s.Background(colTerminalBg), s.BorderWidth(1), s.BorderColor(colBorder), s.Radius(6), s.Padding(12)).
			Children(func() {
				ui.Show(func() bool { return len(tab.CLIOutputLines.Get()) == 0 }, func() {
					ui.Text("暂无输出，输入命令或使用上方快捷命令开始。").Style(s.FontSize(12), s.TextColor(colTextSecondary))
				})
				cliItems := ui.NewMemoFunc(func() []indexedCLILine {
					lines := tab.CLIOutputLines.Get()
					out := make([]indexedCLILine, len(lines))
					for i, line := range lines {
						out[i] = indexedCLILine{index: i, line: line}
					}
					return out
				}, slices.Equal)
				ui.List(
					cliItems,
					func(it indexedCLILine) int { return it.index },
					func(it indexedCLILine, _ ui.ListRow) {
						color := colTerminalFg
						if strings.HasPrefix(it.line, "> ") {
							color = colAccent
						} else if strings.HasPrefix(it.line, "(error)") {
							color = colDanger
						} else if strings.HasPrefix(it.line, "#") {
							color = colTextSecondary
						}
						ui.Text(it.line).Style(s.Font("Consolas"), s.FontSize(13), s.TextColor(color)).Selectable()
					},
				).FollowEnd().Style(s.Grow(1), s.Width(s.Fill))
			})

		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.End), s.Wrap(true)).Children(func() {
			ui.DynamicOn(tab.DB.Get, func(db int) {
				ui.Field(fmt.Sprintf("Redis 命令 / DB%d", db), func() {
					ui.TextInput(tab.CLICommandInput).
						Placeholder(`例如 PING 或 GET "my key"`).
						OnSubmit(func() {
							app.submitCLIInput(tab)
						}).
						Style(s.Font("Consolas"), s.Width(s.Fill))
				}).Style(s.Grow(1), s.MinWidth(200))
			})

			actionButton("上一条").
				Disabled(func() bool { return len(tab.CLIHistory.Get()) == 0 }).
				OnClick(func() {
					history := tab.CLIHistory.Peek()
					if tab.CLIHistoryIdx > 0 {
						tab.CLIHistoryIdx--
					}
					if tab.CLIHistoryIdx >= 0 && tab.CLIHistoryIdx < len(history) {
						tab.CLICommandInput.Set(history[tab.CLIHistoryIdx])
					}
				})
			primaryActionButton("执行").
				Disabled(func() bool { return strings.TrimSpace(tab.CLICommandInput.Get()) == "" }).
				OnClick(func() {
					app.submitCLIInput(tab)
				})
		})
	})
}

// submitCLIInput 为按钮与回车共用输入提交行为。
func (app *Application) submitCLIInput(tab *WorkspaceTab) {
	command := strings.TrimSpace(tab.CLICommandInput.Peek())
	if command == "" {
		return
	}
	tab.CLICommandInput.Set("")
	app.executeCLICommandAsync(tab, command)
}

// appendCLILines 追加一行或多行 CLI 输出并写入新切片以触发信号刷新
func appendCLILines(tab *WorkspaceTab, extra ...string) {
	cur := tab.CLIOutputLines.Peek()
	next := make([]string, 0, len(cur)+len(extra))
	next = append(next, cur...)
	next = append(next, extra...)
	tab.CLIOutputLines.Set(next)
}

// executeCLICommandAsync 在后台协程执行 CLI 命令并将结果追加到终端输出流
func (app *Application) executeCLICommandAsync(tab *WorkspaceTab, cmdLine string) {
	if strings.EqualFold(strings.TrimSpace(cmdLine), "CLEAR") {
		tab.CLIOutputLines.Set(nil)
		return
	}
	history := append(slices.Clone(tab.CLIHistory.Peek()), cmdLine)
	tab.CLIHistory.Set(history)
	tab.CLIHistoryIdx = len(history)
	appendCLILines(tab, fmt.Sprintf("> %s", cmdLine))

	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected.Peek() || rt.Client == nil {
		appendCLILines(tab, "(error) Redis 连接未就绪")
		return
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		out, err := rt.Client.ExecuteRawCommand(ctx, cmdLine)
		app.RunUI(func() {
			if rt.Client != nil {
				tab.DB.Set(rt.Client.CurrentDB)
			}
			if err != nil {
				appendCLILines(tab, "(error) "+err.Error())
				return
			}
			appendCLILines(tab, strings.Split(out, "\n")...)
		})
	}()
}

// renderPubSubTab 绘制 Pub/Sub 频道实时订阅监控与消息发布器
func (app *Application) renderPubSubTab(tab *WorkspaceTab) {
	windowSize := ui.Current().Size()
	ui.ScrollView().Key("pubsub:"+tab.ID).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		utilityPanel(tab).
			Style(s.Height(func() float32 {
				minimum := float32(640)
				sel := tab.PubSubSelectedRow.Get()
				msgs := tab.PubSubMessages.Get()
				if sel >= 0 && sel < len(msgs) {
					minimum = 760
				}
				return max(minimum, windowSize.Get().Height-240)
			})).
			Children(func() {
				utilityHeading("Pub/Sub", func() string {
					return fmt.Sprintf("%s / 已收 %d 条消息", tab.ConnName, len(tab.PubSubMessages.Get()))
				})
				ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.End), s.Wrap(true)).Children(func() {
					ui.Field("订阅模式", func() {
						ui.TextInput(tab.PubSubPattern).
							Placeholder("例如 order:* 或 *").
							Disabled(tab.Subscribing).
							Style(s.Width(s.Fill))
					}).Style(s.Grow(1), s.MinWidth(200))

					dynamicActionButton(func() string {
						if tab.Subscribing.Get() {
							return "停止订阅"
						}
						return "开始订阅"
					}).Style(s.Width(100)).OnClick(func() {
						if tab.Subscribing.Peek() {
							if tab.CancelPubSub != nil {
								tab.CancelPubSub()
								tab.CancelPubSub = nil
							}
							tab.Subscribing.Set(false)
						} else {
							app.startPubSubSubscription(tab)
						}
					})

					actionButton("清空消息").
						Disabled(func() bool { return len(tab.PubSubMessages.Get()) == 0 }).
						OnClick(func() {
							tab.PubSubMessages.Set(nil)
							tab.PubSubSelectedRow.Set(-1)
						})
				})

				ui.Text(func() string {
					if tab.Subscribing.Get() {
						return "正在监听匹配频道的新消息"
					}
					return "尚未订阅，输入频道模式后开始监听。"
				}).Style(
					s.FontSize(12),
					s.TextColor(func() s.Color {
						if tab.Subscribing.Get() {
							return colSuccess
						}
						return colTextSecondary
					}),
				)

				utilityError(tab.ErrorMsg)

				cols := []ui.TableColumn{
					{Title: "时间", Width: 100, Fixed: true},
					{Title: "频道", Width: 140, Sortable: true},
					{Title: "模式", Width: 85},
					{Title: "消息内容", Width: 0},
				}
				msgItems := ui.NewMemoFunc(func() []indexedPubSubMsg {
					msgs := tab.PubSubMessages.Get()
					out := make([]indexedPubSubMsg, len(msgs))
					for i, m := range msgs {
						out[i] = indexedPubSubMsg{index: i, msg: m}
					}
					return out
				}, slices.Equal)
				sel := ui.NewSelector(tab.PubSubSelectedRow)
				tb := ui.Table(
					msgItems,
					func(it indexedPubSubMsg) int { return it.index },
					cols,
					func(it indexedPubSubMsg, col int) {
						text := ""
						baseColor := colTextPrimary
						switch col {
						case 0:
							text = it.msg.Time
							baseColor = colTextSecondary
						case 1:
							text = it.msg.Channel
						case 2:
							text = it.msg.Pattern
							baseColor = colTextSecondary
						case 3:
							text = it.msg.Payload
						}
						ui.Text(text).Style(
							s.FontSize(12),
							s.TextColor(func() s.Color { return utilityCellColor(sel.Is(it.index), baseColor) }),
							s.SingleLine(true),
						)
					},
				).Select(tab.PubSubSelectedRow)
				tb.Rows.FollowEnd()
				tb.Style(s.Grow(1), s.MinHeight(120), s.Width(s.Fill))

				hasSelectedMsg := ui.NewMemo(func() bool {
					idx := tab.PubSubSelectedRow.Get()
					msgs := tab.PubSubMessages.Get()
					return idx >= 0 && idx < len(msgs)
				})
				ui.Show(
					hasSelectedMsg,
					func() {
						utilityDetail("消息详情", func() string {
							idx := tab.PubSubSelectedRow.Get()
							msgs := tab.PubSubMessages.Get()
							if idx < 0 || idx >= len(msgs) {
								return ""
							}
							return msgs[idx].Payload
						})
					},
					func() {
						ui.Show(func() bool { return len(tab.PubSubMessages.Get()) == 0 }, func() {
							ui.Text("暂无消息，开始订阅后等待发布。").Style(s.FontSize(12), s.TextColor(colTextSecondary))
						})
					},
				)

				ui.Divider()
				ui.Text("发布消息").Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(colTextPrimary))
				ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.End)).Children(func() {
					ui.Field("目标频道", func() {
						ui.TextInput(tab.PublishChannel).Placeholder("channel:name").Style(s.Width(s.Fill))
					}).Style(s.Grow(1))
					primaryActionButton("发布").
						Disabled(func() bool {
							return app.keyDetailReadOnly(tab) || tab.Loading.Get() || strings.TrimSpace(tab.PublishChannel.Get()) == ""
						}).
						OnClick(func() {
							app.publishMessageAsync(tab)
						})
				})
				ui.Field("消息正文", func() {
					ui.TextArea(tab.PublishPayload).Style(s.Font("Consolas"), s.Height(80), s.Width(s.Fill))
				}).Style(s.Width(s.Fill))
				ui.Show(func() bool { return app.keyDetailReadOnly(tab) }, func() {
					ui.Text("只读连接，消息发布不可用").Style(s.FontSize(11), s.TextColor(colWarning))
				})
			})
	})
}

// startPubSubSubscription 启动后台协程监听 Pub/Sub 消息流
func (app *Application) startPubSubSubscription(tab *WorkspaceTab) {
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected.Peek() || rt.Client == nil {
		return
	}
	if tab.CancelPubSub != nil {
		tab.CancelPubSub()
	}
	ctx, cancel := context.WithCancel(context.Background())
	tab.CancelPubSub = cancel
	tab.ErrorMsg.Set("")
	tab.Subscribing.Set(true)
	pattern := tab.PubSubPattern.Peek()

	go func() {
		err := rt.Client.SubscribePattern(ctx, pattern, func(msg model.PubSubMessage) {
			app.RunUI(func() {
				if ctx.Err() != nil {
					return
				}
				next := append(slices.Clone(tab.PubSubMessages.Peek()), msg)
				tab.PubSubMessages.Set(next)
			})
		})
		app.RunUI(func() {
			// 主动停止或被后一次订阅取代时，不覆盖新订阅的状态。
			if ctx.Err() != nil {
				return
			}
			tab.Subscribing.Set(false)
			if err != nil {
				tab.ErrorMsg.Set(err.Error())
				app.SetStatus("Pub/Sub 订阅中断: %v", err)
			}
		})
	}()
}

// publishMessageAsync 异步向目标频道发布一条消息
func (app *Application) publishMessageAsync(tab *WorkspaceTab) {
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected.Peek() || rt.Client == nil {
		return
	}
	ch := strings.TrimSpace(tab.PublishChannel.Peek())
	payload := tab.PublishPayload.Peek()
	if ch == "" || tab.Loading.Peek() {
		return
	}
	tab.Loading.Set(true)
	tab.ErrorMsg.Set("")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		receivers, err := rt.Client.PublishMessage(ctx, ch, payload)
		app.RunUI(func() {
			tab.Loading.Set(false)
			if err != nil {
				tab.ErrorMsg.Set(err.Error())
				app.SetStatus("发布消息失败: %v", err)
				return
			}
			app.SetStatus("已向频道 [%s] 发布消息，收到该消息的订阅者数: %d", ch, receivers)
		})
	}()
}

// renderSlowLogTab 绘制 Redis 慢查询日志分析页
func (app *Application) renderSlowLogTab(tab *WorkspaceTab) {
	utilityScrollablePanel(tab, 560, func() {
		utilityHeading("慢查询日志", func() string {
			return fmt.Sprintf("%s / %d 条记录", tab.ConnName, len(tab.SlowLogs.Get()))
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.End)).Children(func() {
			ui.Field("读取条数", func() {
				ui.TextInput(tab.SlowLogCountInput).Style(s.Width(110))
			})
			actionButton("刷新慢日志").Disabled(tab.Loading).OnClick(func() {
				app.reloadSlowLogAsync(tab)
			})
			ui.Show(tab.Loading, func() {
				ui.Text("正在读取…").Style(s.FontSize(12), s.TextColor(colTextSecondary))
			})
		})
		utilityError(tab.ErrorMsg)

		cols := []ui.TableColumn{
			{Title: "ID", Width: 45, Fixed: true},
			{Title: "时间", Width: 135},
			{Title: "耗时 μs", Width: 85, Align: s.End, Sortable: true},
			{Title: "命令", Width: 0},
			{Title: "客户端", Width: 110},
		}
		slowItems := ui.NewMemoFunc(func() []indexedSlowLog {
			logs := tab.SlowLogs.Get()
			out := make([]indexedSlowLog, len(logs))
			for i, item := range logs {
				out[i] = indexedSlowLog{index: i, item: item}
			}
			return out
		}, slices.Equal)
		sel := ui.NewSelector(tab.SelectedRow)
		ui.Table(
			slowItems,
			func(it indexedSlowLog) int { return it.index },
			cols,
			func(it indexedSlowLog, col int) {
				text := ""
				baseColor := colTextPrimary
				switch col {
				case 0:
					text = strconv.FormatInt(it.item.ID, 10)
					baseColor = colTextSecondary
				case 1:
					text = it.item.Timestamp
				case 2:
					text = strconv.FormatInt(it.item.DurationMicros, 10)
					baseColor = colWarning
				case 3:
					text = it.item.Command
				case 4:
					text = it.item.ClientAddr
					baseColor = colTextSecondary
				}
				ui.Text(text).Style(
					s.Font("Consolas"),
					s.FontSize(12),
					s.TextColor(func() s.Color { return utilityCellColor(sel.Is(it.index), baseColor) }),
					s.SingleLine(true),
				)
			},
		).Select(tab.SelectedRow).Style(s.Grow(1), s.MinHeight(90), s.Width(s.Fill))

		ui.Show(func() bool { return len(tab.SlowLogs.Get()) == 0 && !tab.Loading.Get() }, func() {
			ui.Text("暂无慢查询记录，刷新以读取服务器日志。").Style(s.FontSize(12), s.TextColor(colTextSecondary))
		})

		hasSelectedSlowLog := ui.NewMemo(func() bool {
			idx := tab.SelectedRow.Get()
			logs := tab.SlowLogs.Get()
			return idx >= 0 && idx < len(logs)
		})
		ui.Show(hasSelectedSlowLog, func() {
			utilityDetail("命令详情", func() string {
				idx := tab.SelectedRow.Get()
				logs := tab.SlowLogs.Get()
				if idx < 0 || idx >= len(logs) {
					return ""
				}
				return logs[idx].Command
			})
		})
	})
}

// reloadSlowLogAsync 异步拉取指定连接的慢查询日志
func (app *Application) reloadSlowLogAsync(tab *WorkspaceTab) {
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected.Peek() || rt.Client == nil || tab.Loading.Peek() {
		return
	}
	cnt, _ := strconv.ParseInt(strings.TrimSpace(tab.SlowLogCountInput.Peek()), 10, 64)
	if cnt <= 0 {
		cnt = 128
	}
	tab.Loading.Set(true)
	tab.ErrorMsg.Set("")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		items, err := rt.Client.FetchSlowLogs(ctx, cnt)
		app.RunUI(func() {
			tab.Loading.Set(false)
			if err != nil {
				tab.ErrorMsg.Set(err.Error())
				app.SetStatus("拉取慢日志失败: %v", err)
				return
			}
			tab.SlowLogs.Set(items)
			tab.SelectedRow.Set(-1)
			app.SetStatus("已刷新慢查询日志 (%d 条)", len(items))
		})
	}()
}

// renderExecLogTab 绘制 GUI 内部执行的底层 Redis 命令审计日志表
func (app *Application) renderExecLogTab(tab *WorkspaceTab) {
	allLogs := ui.NewMemoFunc(func() []model.ExecLogEntry {
		_ = app.ExecLogVersion.Get()
		return app.LogCollector.Snapshot()
	}, slices.Equal)
	filteredRows := ui.NewMemoFunc(func() []indexedExecLog {
		all := allLogs.Get()
		q := strings.ToLower(strings.TrimSpace(tab.ExecLogFilter.Get()))
		out := make([]indexedExecLog, 0, len(all))
		for _, item := range all {
			if q == "" || strings.Contains(strings.ToLower(item.Command), q) || strings.Contains(strings.ToLower(item.ConnName), q) {
				out = append(out, indexedExecLog{index: len(out), entry: item})
			}
		}
		return out
	}, slices.Equal)

	// 保持选中记录在日志插入或筛选重算后仍指向同一条目，不漂移到新日志
	ui.Watch(
		func() execLogWatchKey {
			return execLogWatchKey{
				version: app.ExecLogVersion.Get(),
				filter:  tab.ExecLogFilter.Get(),
			}
		},
		func(_, _ execLogWatchKey) {
			rows := filteredRows.Peek()
			if tab.ExecLogSelected != nil {
				nextRow := -1
				for _, it := range rows {
					if it.entry == *tab.ExecLogSelected {
						nextRow = it.index
						break
					}
				}
				tab.SelectedRow.Set(nextRow)
				if nextRow < 0 {
					tab.ExecLogSelected = nil
				}
			} else {
				sel := tab.SelectedRow.Peek()
				if sel >= 0 && sel < len(rows) {
					selected := rows[sel].entry
					tab.ExecLogSelected = &selected
				}
			}
		},
	)

	utilityScrollablePanel(tab, 560, func() {
		utilityHeading("命令日志", func() string {
			return fmt.Sprintf("显示 %d / %d 条", len(filteredRows.Get()), len(allLogs.Get()))
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.End)).Children(func() {
			ui.Field("筛选命令或连接", func() {
				ui.TextInput(tab.ExecLogFilter).
					Placeholder("输入命令或连接名称").
					OnChange(func() {
						tab.ExecLogSelected = nil
						tab.SelectedRow.Set(-1)
					}).
					Style(s.Width(s.Fill))
			}).Style(s.Grow(1))

			actionButton("清除筛选").
				Disabled(func() bool { return tab.ExecLogFilter.Get() == "" }).
				OnClick(func() {
					tab.ExecLogSelected = nil
					tab.SelectedRow.Set(-1)
					tab.ExecLogFilter.Set("")
				})
			actionButton("清空日志").
				Disabled(func() bool { return len(allLogs.Get()) == 0 }).
				OnClick(func() {
					tab.ExecLogSelected = nil
					tab.SelectedRow.Set(-1)
					app.LogCollector.Clear()
				})
		})

		cols := []ui.TableColumn{
			{Title: "时间", Width: 90, Fixed: true},
			{Title: "连接", Width: 100},
			{Title: "DB", Width: 40, Fixed: true},
			{Title: "耗时 ms", Width: 70, Align: s.End},
			{Title: "命令", Width: 0},
			{Title: "状态", Width: 90},
		}
		sel := ui.NewSelector(tab.SelectedRow)
		ui.Table(
			filteredRows,
			func(it indexedExecLog) int { return it.index },
			cols,
			func(it indexedExecLog, col int) {
				item := it.entry
				text := ""
				baseColor := colTextPrimary
				switch col {
				case 0:
					text = item.Time
					baseColor = colTextSecondary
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
						baseColor = colSuccess
					} else {
						text = "失败"
						baseColor = colDanger
					}
				}
				ui.Text(text).Style(
					s.FontSize(12),
					s.TextColor(func() s.Color { return utilityCellColor(sel.Is(it.index), baseColor) }),
					s.SingleLine(true),
				)
			},
		).
			Select(tab.SelectedRow).
			OnChange(func() {
				rows := filteredRows.Peek()
				idx := tab.SelectedRow.Peek()
				if idx >= 0 && idx < len(rows) {
					selected := rows[idx].entry
					tab.ExecLogSelected = &selected
				} else {
					tab.ExecLogSelected = nil
				}
			}).
			Style(s.Grow(1), s.MinHeight(90), s.Width(s.Fill))

		ui.Show(func() bool { return len(filteredRows.Get()) == 0 }, func() {
			ui.Text(func() string {
				if strings.TrimSpace(tab.ExecLogFilter.Get()) != "" {
					return "没有匹配的日志，可清除筛选后重试。"
				}
				return "暂无命令日志，执行 Redis 操作后将在此记录。"
			}).Style(s.FontSize(12), s.TextColor(colTextSecondary))
		})

		hasSelectedExec := ui.NewMemo(func() bool {
			rows := filteredRows.Get()
			idx := tab.SelectedRow.Get()
			return idx >= 0 && idx < len(rows)
		})
		ui.Show(hasSelectedExec, func() {
			utilityDetail("日志详情", func() string {
				rows := filteredRows.Get()
				idx := tab.SelectedRow.Get()
				if idx < 0 || idx >= len(rows) {
					return ""
				}
				item := rows[idx].entry
				detail := item.Command
				if item.Error != "" {
					detail += "\n错误: " + item.Error
				}
				return detail
			})
		})
	})
}
