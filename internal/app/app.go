package app

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"redis-mui/internal/config"
	"redis-mui/internal/model"
	"redis-mui/internal/redis"
	"redis-mui/internal/util"
)

// TabKind 表示右侧工作区标签页的功能类型
type TabKind string

const (
	// TabKindStatus 服务器状态与 INFO 监控页
	TabKindStatus TabKind = "status"
	// TabKindKeyDetail 键详情与 6 大数据类型编辑器页
	TabKindKeyDetail TabKind = "key"
	// TabKindCLI 交互式 Redis CLI 控制台页
	TabKindCLI TabKind = "cli"
	// TabKindPubSub 频道消息订阅与发布调试页
	TabKindPubSub TabKind = "pubsub"
	// TabKindSlowLog 慢查询日志分析页
	TabKindSlowLog TabKind = "slowlog"
	// TabKindExecLog GUI 底层执行命令审计流水页
	TabKindExecLog TabKind = "execlog"
)

// WorkspaceTab 表示右侧多标签工作区中的单个打开标签页及其独立交互状态
type WorkspaceTab struct {
	// ID 标签页唯一标识
	ID string
	// Title 标签页标题
	Title string
	// Kind 标签页功能分类
	Kind TabKind
	// ConnID 归属的 Redis 连接 ID
	ConnID string
	// ConnName 归属的 Redis 连接名称
	ConnName string
	// DB 归属的逻辑数据库索引
	DB int
	// Loading 是否正在后台加载数据
	Loading bool
	// ErrorMsg 当前标签页的局部错误提示
	ErrorMsg string

	// --- KeyDetail 专用状态 ---
	// Detail 当前加载的键完整详情数据
	Detail *model.KeyDetail
	// KeyRenameInput 键名编辑输入框绑定值
	KeyRenameInput string
	// KeyTTLInput TTL 秒数编辑输入框绑定值
	KeyTTLInput string
	// SubFilterInput Hash/List/Set/ZSet/Stream 内部元素过滤搜索框
	SubFilterInput string
	// StringFormatMode 字符串格式化查看模式（Text / JSON / Hex / Base64）
	StringFormatMode string
	// StringEditorText 字符串编辑区当前文本内容
	StringEditorText string
	// FormatErrMsg 格式化语法提示信息
	FormatErrMsg string
	// TableState 集合/哈希/列表/有序集合/消息流表格的滚动与选中状态
	TableState ui.ListState
	// SelectedRow 表格当前选中的行下标（-1 表示未选中）
	SelectedRow int
	// EditFieldKey 新增或编辑的字段名 / Stream 消息 ID
	EditFieldKey string
	// EditFieldVal 新增或编辑的元素值 / 字段值
	EditFieldVal string
	// EditFieldTTL Hash 字段级 TTL（秒，Redis 7.4+ 支持，-1 为永不过期）
	EditFieldTTL string
	// EditZSetScore ZSet 成员分值输入框绑定值
	EditZSetScore string
	// EditOriginalKey 记录正在编辑的原始字段名或成员值（用于重命名字段或替换成员）
	EditOriginalKey string

	// --- Server Status 专用状态 ---
	// Status 服务器监控指标快照
	Status *model.ServerStatus
	// InfoSearchInput INFO 键值表过滤搜索词
	InfoSearchInput string
	// KeyspaceTableState Keyspace 统计表的状态
	KeyspaceTableState ui.ListState
	// InfoTableState INFO 原始参数表的状态
	InfoTableState ui.ListState

	// --- CLI 终端专用状态 ---
	// CLICommandInput 命令行输入框绑定值
	CLICommandInput string
	// CLIOutputLines 终端历史输出文本行切片
	CLIOutputLines []string
	// CLIHistory 已执行命令历史记录切片
	CLIHistory []string
	// CLIHistoryIdx 当前历史回溯游标
	CLIHistoryIdx int
	// CLIListState 终端输出列表滚动状态
	CLIListState ui.ListState

	// --- Pub/Sub 专用状态 ---
	// PubSubPattern 订阅频道模式输入框（默认 *）
	PubSubPattern string
	// Subscribing 是否正在后台订阅中
	Subscribing bool
	// CancelPubSub 停止当前订阅协程的取消函数
	CancelPubSub context.CancelFunc
	// PubSubMessages 已接收到的实时消息列表
	PubSubMessages []model.PubSubMessage
	// PubSubTableState 消息列表表格状态
	PubSubTableState ui.ListState
	// PubSubSelectedRow 选中的消息行
	PubSubSelectedRow int
	// PublishChannel 发布目标频道名输入框
	PublishChannel string
	// PublishPayload 发布消息内容输入框
	PublishPayload string

	// --- SlowLog & ExecLog 专用状态 ---
	// SlowLogs 慢查询日志列表
	SlowLogs []model.SlowLogItem
	// SlowLogCountInput 查询慢日志条数输入框
	SlowLogCountInput string
	// SlowLogTableState 慢日志表格状态
	SlowLogTableState ui.ListState
	// ExecLogFilter 命令审计日志过滤关键字
	ExecLogFilter string
	// ExecLogTableState 命令审计日志表格状态
	ExecLogTableState ui.ListState
}

// ConnectionRuntime 保存单个 Redis 连接在运行期的会话、扫描游标与键树状态
type ConnectionRuntime struct {
	// ConnID 连接配置 ID
	ConnID string
	// Connected 是否已成功建立连接
	Connected bool
	// Connecting 是否正在连接或扫描中
	Connecting bool
	// LastError 最近一次连接或操作错误描述
	LastError string
	// Client 底层 Redis 客户端封装
	Client *redis.ClientWrapper
	// DBCounts 各逻辑数据库的键数量映射（dbIndex -> keyCount）
	DBCounts map[int]int64
	// SelectedDBOption DB 下拉框当前选中的文本项（如 "DB0 (120)"）
	SelectedDBOption string
	// KeyPattern 键名搜索过滤表达式（支持 * 通配符）
	KeyPattern string
	// ExactMatch 是否开启精确键名查找
	ExactMatch bool
	// ViewMode 键展示模式：0 为树形视图（Tree），1 为平铺列表（List）
	ViewMode int
	// ScanCursor 当前增量 SCAN 的游标位置（0 表示已扫完一轮）
	ScanCursor uint64
	// HasMoreKeys 是否仍有未扫描完的更多键
	HasMoreKeys bool
	// Keys 当前已扫描加载的去重键名列表
	Keys []string
	// keySet 用于扫描去重的内部集合
	keySet map[string]struct{}
	// TreeRoots 按分隔符构建的命名空间前缀树根节点切片
	TreeRoots []*util.KeyTreeNode
	// ExpandedFolders 记录树形视图中各目录路径的展开状态
	ExpandedFolders map[string]bool
	// FlatRows 树形视图根据展开状态拍平后的可见行切片
	FlatRows []util.FlatTreeRow
	// KeyListState 虚拟列表滚动与选中状态
	KeyListState ui.ListState
	// SelectedRowIdx 键列表当前选中行下标
	SelectedRowIdx int
}

// Application 是 Redis-MUI 桌面应用的核心状态机与视图协调器
type Application struct {
	// Store 本地配置持久化存储
	Store *config.Store
	// LogCollector 全局 Redis 命令执行审计收集器
	LogCollector *redis.ExecLogCollector
	// Window 主窗口引用（用于后台协程安全触发 UI 更新）
	Window *mygo.Window
	// Services UI 服务句柄
	Services ui.Services
	// DarkMode 当前是否处于深色主题
	DarkMode bool
	// SidebarWidth 左侧边栏宽度（像素，支持拖拽调节）
	SidebarWidth float32
	// GroupOpenState 连接分组折叠状态映射
	GroupOpenState map[string]*bool
	// ConnOpenState 单个连接折叠状态映射
	ConnOpenState map[string]*bool
	// ActiveConnID 当前在左侧选中的活动连接 ID
	ActiveConnID string
	// Runtimes 各连接 ID 对应的运行期状态字典
	Runtimes map[string]*ConnectionRuntime
	// Tabs 右侧打开的所有工作区标签页列表
	Tabs []*WorkspaceTab
	// ActiveTabIdx 当前激活显示的标签页索引
	ActiveTabIdx int
	// StatusBanner 底部状态栏即时反馈消息
	StatusBanner string

	// --- 模态弹窗状态 ---
	// ShowConnModal 是否显示新建/编辑连接弹窗
	ShowConnModal bool
	// IsEditingConn true 表示编辑已有连接，false 表示新建连接
	IsEditingConn bool
	// ConnFormModalTab 连接弹窗内的分页索引（0:常规, 1:SSH隧道, 2:SSL/TLS, 3:高级/集群）
	ConnFormModalTab int
	// ConnForm 正在编辑的连接表单数据
	ConnForm model.ConnectionConfig
	// ConnPortStr 端口输入字符串
	ConnPortStr string
	// ConnDefaultDBStr 默认 DB 输入字符串
	ConnDefaultDBStr string
	// ConnScanCountStr 单次扫描步长输入字符串
	ConnScanCountStr string
	// ConnSSHPortStr SSH 端口输入字符串
	ConnSSHPortStr string
	// ConnModeStr 连接模式选择值（standalone / cluster / sentinel）
	ConnModeStr string
	// TestConnStatus 测试连接结果反馈文本
	TestConnStatus string
	// TestingConn 是否正在测试连接
	TestingConn bool

	// ShowNewKeyModal 是否显示新建 Key 弹窗
	ShowNewKeyModal bool
	// NewKeyConnID 新建 Key 目标连接 ID
	NewKeyConnID string
	// NewKeyNameInput 新建 Key 名称输入框
	NewKeyNameInput string
	// NewKeyTypeInput 新建 Key 类型选择值
	NewKeyTypeInput string
	// NewKeyTTLInput 新建 Key 过期时间（秒，-1 为不过期）
	NewKeyTTLInput string
	// NewKeyExtraInput Hash 字段名 / ZSet 分值 / Stream 字段名输入框
	NewKeyExtraInput string
	// NewKeyValueInput 新建 Key 初始内容输入框
	NewKeyValueInput string

	// ShowImportExportModal 是否显示连接配置 JSON 导入/导出弹窗
	ShowImportExportModal bool
	// ImportExportText 导入/导出的 JSON 文本内容
	ImportExportText string
	// ImportExportMsg 导入/导出结果反馈
	ImportExportMsg string

	// ShowBatchDeleteModal 是否显示批量删除 Key 确认弹窗
	ShowBatchDeleteModal bool
	// BatchDeleteConnID 批量删除所属连接 ID
	BatchDeleteConnID string
	// BatchDeletePattern 批量删除匹配的模式或目录前缀
	BatchDeletePattern string
	// BatchDeletePreview 匹配待删除的键名列表预览
	BatchDeletePreview []string
}

// NewApplication 创建并初始化 Redis-MUI 应用程序实例
func NewApplication() *Application {
	store, _ := config.NewStore()
	return NewApplicationWithStore(store)
}

// NewApplicationWithStore 使用指定的配置存储创建应用实例（方便测试注入）
func NewApplicationWithStore(store *config.Store) *Application {
	app := &Application{
		Store:          store,
		LogCollector:   redis.NewExecLogCollector(600),
		DarkMode:       store.Config.DarkMode,
		SidebarWidth:   360,
		GroupOpenState: make(map[string]*bool),
		ConnOpenState:  make(map[string]*bool),
		Runtimes:       make(map[string]*ConnectionRuntime),
		ActiveTabIdx:   0,
		StatusBanner:   "就绪 — 选择左侧 Redis 连接或点击「+ 新建连接」开始管理",
	}
	for _, c := range store.Config.Connections {
		app.ensureRuntime(c.ID)
	}
	if len(store.Config.Connections) > 0 {
		app.ActiveConnID = store.Config.Connections[0].ID
	}
	return app
}

// ensureRuntime 确保指定连接 ID 拥有已初始化的 ConnectionRuntime
func (app *Application) ensureRuntime(connID string) *ConnectionRuntime {
	if rt, ok := app.Runtimes[connID]; ok {
		return rt
	}
	rt := &ConnectionRuntime{
		ConnID:           connID,
		DBCounts:         make(map[int]int64),
		SelectedDBOption: "DB0",
		KeyPattern:       "*",
		ViewMode:         0, // 默认树形视图
		keySet:           make(map[string]struct{}),
		ExpandedFolders:  make(map[string]bool),
		SelectedRowIdx:   -1,
	}
	app.Runtimes[connID] = rt
	return rt
}

// findConnectionConfig 根据连接 ID 查找对应的配置结构体
func (app *Application) findConnectionConfig(connID string) (model.ConnectionConfig, bool) {
	for _, c := range app.Store.Config.Connections {
		if c.ID == connID {
			return c, true
		}
	}
	return model.ConnectionConfig{}, false
}

// RunUI 在 UI 主线程安全执行状态更新闭包并触发重绘
func (app *Application) RunUI(fn func()) {
	if app.Window != nil {
		app.Window.Update(fn)
		return
	}
	fn()
	app.Services.Invalidate()
}

// SetStatus 更新底部状态栏提示信息
func (app *Application) SetStatus(format string, args ...interface{}) {
	app.StatusBanner = fmt.Sprintf(format, args...)
}

// SetupMenu 配置桌面端原生顶部应用菜单栏
func (app *Application) SetupMenu() {
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{
			Label: "连接 (Connections)",
			Submenu: []*mygo.MenuItem{
				{
					Label:       "新建连接 (New Connection)...",
					Accelerator: "CmdOrCtrl+N",
					Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
						app.RunUI(func() {
							app.OpenNewConnectionModal()
						})
					},
				},
				{
					Label: "导入 / 导出连接配置 (Import / Export JSON)...",
					Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
						app.RunUI(func() {
							app.OpenImportExportModal()
						})
					},
				},
				mygo.Separator(),
				{
					Label:       "退出 (Quit)",
					Accelerator: "CmdOrCtrl+Q",
					Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
						mygo.App.Quit()
					},
				},
			},
		},
		{
			Label: "视图与工具 (View & Tools)",
			Submenu: []*mygo.MenuItem{
				{
					Label:       "切换深色 / 浅色主题 (Toggle Dark/Light Theme)",
					Accelerator: "CmdOrCtrl+T",
					Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
						app.RunUI(func() {
							app.ToggleTheme()
						})
					},
				},
				{
					Label:       "打开 GUI 命令执行日志 (Execution Logs)",
					Accelerator: "CmdOrCtrl+L",
					Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
						app.RunUI(func() {
							app.OpenExecLogTab()
						})
					},
				},
			},
		},
	})
	mygo.App.SetMenu(menu)
}

// ToggleTheme 切换深色与浅色外观主题并持久化到配置文件
func (app *Application) ToggleTheme() {
	app.DarkMode = !app.DarkMode
	app.Store.Config.DarkMode = app.DarkMode
	_ = app.Store.Save()
	if app.DarkMode {
		app.SetStatus("已切换至深色主题 (Dark Mode)")
	} else {
		app.SetStatus("已切换至浅色主题 (Light Mode)")
	}
}

// RebuildKeyTree 根据当前连接已扫描到的 Keys 与分隔符重新生成命名空间前缀树与平铺行
func (app *Application) RebuildKeyTree(connID string) {
	rt := app.ensureRuntime(connID)
	cfg, ok := app.findConnectionConfig(connID)
	sep := ":"
	if ok {
		sep = cfg.EffectiveSeparator()
	}
	sort.Strings(rt.Keys)
	rt.TreeRoots = util.BuildKeyTree(rt.Keys, sep)
	// 若首次加载且顶层目录较少，默认自动展开第一层文件夹方便预览
	if len(rt.ExpandedFolders) == 0 && len(rt.TreeRoots) <= 5 {
		for _, r := range rt.TreeRoots {
			if !r.IsLeaf {
				rt.ExpandedFolders[r.FullPath] = true
			}
		}
	}
	rt.FlatRows = util.FlattenVisibleTree(rt.TreeRoots, rt.ExpandedFolders)
}

// ConnectAndLoad 异步建立 Redis 连接、拉取 INFO 状态、初始化 DB 键统计并执行首轮 SCAN
func (app *Application) ConnectAndLoad(connID string) {
	cfg, ok := app.findConnectionConfig(connID)
	if !ok {
		return
	}
	rt := app.ensureRuntime(connID)
	if rt.Connecting {
		return
	}
	rt.Connecting = true
	rt.LastError = ""
	app.ActiveConnID = connID
	t := true
	app.ConnOpenState[connID] = &t
	app.SetStatus("正在连接 [%s] (%s:%d)...", cfg.Name, cfg.Host, cfg.Port)

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		cw, err := redis.NewClientWrapper(cfg, app.LogCollector)
		if err != nil {
			app.RunUI(func() {
				rt.Connecting = false
				rt.Connected = false
				rt.LastError = err.Error()
				app.SetStatus("连接 [%s] 失败: %v", cfg.Name, err)
			})
			return
		}

		status, dbMap, err := cw.FetchServerStatus(ctx)
		if err != nil {
			cw.Close()
			app.RunUI(func() {
				rt.Connecting = false
				rt.Connected = false
				rt.LastError = err.Error()
				app.SetStatus("连接 [%s] PING/INFO 失败: %v", cfg.Name, err)
			})
			return
		}

		keys, nextCur, scanErr := cw.ScanKeys(ctx, rt.KeyPattern, rt.ExactMatch, 0, cfg.EffectiveScanCount())

		app.RunUI(func() {
			if rt.Client != nil {
				rt.Client.Close()
			}
			rt.Client = cw
			rt.Connecting = false
			rt.Connected = true
			rt.DBCounts = dbMap
			rt.SelectedDBOption = formatDBOption(cw.CurrentDB, dbMap[cw.CurrentDB])
			if scanErr != nil {
				rt.LastError = scanErr.Error()
			} else {
				rt.keySet = make(map[string]struct{}, len(keys))
				rt.Keys = make([]string, 0, len(keys))
				for _, k := range keys {
					if _, exists := rt.keySet[k]; !exists {
						rt.keySet[k] = struct{}{}
						rt.Keys = append(rt.Keys, k)
					}
				}
				rt.ScanCursor = nextCur
				rt.HasMoreKeys = nextCur != 0
				app.RebuildKeyTree(connID)
			}
			app.OpenOrUpdateStatusTab(cfg, status)
			app.SetStatus("已连接 [%s] — Redis %s，当前库加载 %d 个键", cfg.Name, status.RedisVersion, len(rt.Keys))
		})
	}()
}

// Disconnect 关闭指定连接的客户端并清理会话状态
func (app *Application) Disconnect(connID string) {
	rt, ok := app.Runtimes[connID]
	if !ok {
		return
	}
	if rt.Client != nil {
		rt.Client.Close()
		rt.Client = nil
	}
	rt.Connected = false
	rt.Connecting = false
	rt.Keys = nil
	rt.TreeRoots = nil
	rt.FlatRows = nil
	app.SetStatus("已断开连接")
}

// ScanKeysAsync 重新扫描或增量扫描指定连接的键列表（reset=true 时从游标 0 重新开始）
func (app *Application) ScanKeysAsync(connID string, reset bool, scanAll bool) {
	rt := app.ensureRuntime(connID)
	if !rt.Connected || rt.Client == nil || rt.Connecting {
		return
	}
	cfg, ok := app.findConnectionConfig(connID)
	if !ok {
		return
	}

	startCursor := rt.ScanCursor
	if reset {
		startCursor = 0
	}
	rt.Connecting = true
	pattern := rt.KeyPattern
	exact := rt.ExactMatch
	stepCount := cfg.EffectiveScanCount()
	if scanAll {
		stepCount = 2000
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		var allBatch []string
		curr := startCursor
		rounds := 1
		if scanAll {
			rounds = 25
		}
		var lastErr error
		for i := 0; i < rounds; i++ {
			batch, nextCur, err := rt.Client.ScanKeys(ctx, pattern, exact, curr, stepCount)
			if err != nil {
				lastErr = err
				break
			}
			allBatch = append(allBatch, batch...)
			curr = nextCur
			if curr == 0 {
				break
			}
		}
		_, dbMap, _ := rt.Client.FetchServerStatus(ctx)

		app.RunUI(func() {
			rt.Connecting = false
			if lastErr != nil {
				rt.LastError = lastErr.Error()
				app.SetStatus("扫描键失败: %v", lastErr)
				return
			}
			if dbMap != nil {
				rt.DBCounts = dbMap
				rt.SelectedDBOption = formatDBOption(rt.Client.CurrentDB, dbMap[rt.Client.CurrentDB])
			}
			if reset {
				rt.keySet = make(map[string]struct{}, len(allBatch))
				rt.Keys = rt.Keys[:0]
			}
			for _, k := range allBatch {
				if _, exists := rt.keySet[k]; !exists {
					rt.keySet[k] = struct{}{}
					rt.Keys = append(rt.Keys, k)
				}
			}
			rt.ScanCursor = curr
			rt.HasMoreKeys = curr != 0
			app.RebuildKeyTree(connID)
			app.SetStatus("键扫描完成：当前已加载 %d 个键 (HasMore=%v)", len(rt.Keys), rt.HasMoreKeys)
		})
	}()
}

// SwitchDatabaseAsync 切换连接当前的逻辑数据库（DB0~DB15）并重新扫描键列表
func (app *Application) SwitchDatabaseAsync(connID string, dbIdx int) {
	rt := app.ensureRuntime(connID)
	if !rt.Connected || rt.Client == nil {
		return
	}
	rt.Connecting = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		if err := rt.Client.SelectDB(ctx, dbIdx); err != nil {
			app.RunUI(func() {
				rt.Connecting = false
				app.SetStatus("切换至 DB%d 失败: %v", dbIdx, err)
			})
			return
		}
		app.RunUI(func() {
			rt.Connecting = false
			rt.SelectedDBOption = formatDBOption(dbIdx, rt.DBCounts[dbIdx])
			app.ScanKeysAsync(connID, true, false)
		})
	}()
}

// formatDBOption 格式化 DB 选择下拉框选项文本
func formatDBOption(db int, count int64) string {
	return fmt.Sprintf("DB%d (%d)", db, count)
}

// parseDBIndexFromOption 从 "DB3 (42)" 格式文本中解析出整数 3
func parseDBIndexFromOption(opt string) int {
	opt = strings.TrimSpace(strings.TrimPrefix(opt, "DB"))
	fields := strings.Fields(opt)
	if len(fields) == 0 {
		return 0
	}
	idx, _ := strconv.Atoi(fields[0])
	return idx
}

// View 是传给 mygo/ui 的顶层每帧声明式渲染入口函数
func (app *Application) View(c *ui.Context) {
	app.Services = c.Services()
	if app.DarkMode {
		c.SetTheme(ui.DarkTheme())
	} else {
		c.SetTheme(ui.LightTheme())
	}
	pal := GetPalette(app.DarkMode)

	ui.Column(c).
		Fill().
		Background(pal.WindowBg).
		Children(func() {
			// 顶部全局工具栏
			app.renderTopHeader(c, pal)

			// 主体左右分栏：左侧连接与键导航树，右侧多标签页工作区
			ui.Row(c).Grow(1).FillWidth().Children(func() {
				ui.Split(c, &app.SidebarWidth, func() {
					app.renderSidebar(c, pal)
				}, func() {
					app.renderWorkspace(c, pal)
				}).Fill()
			})

			// 底部状态栏
			app.renderStatusBar(c, pal)

			// 各类模态对话框（新建/编辑连接、新建 Key、导入导出、批量删除）
			app.renderModals(c, pal)
		})
}

// renderTopHeader 绘制应用顶部导航与快捷操作栏
func (app *Application) renderTopHeader(c *ui.Context, pal Palette) {
	ui.Row(c).
		FillWidth().
		Height(46).
		Background(pal.HeaderBg).
		Border(1, pal.Border).
		PaddingX(14).
		AlignItems(ui.Center).
		Justify(ui.SpaceBetween).
		Children(func() {
			// 左侧品牌标识与快捷新建按钮
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Row(c).
					Background(ui.RGB(216, 44, 32)).
					Radius(6).
					PaddingX(8).
					PaddingY(4).
					Children(func() {
						ui.Text(c, "REDIS-MUI").FontSize(12).Bold().TextColor(ui.RGB(255, 255, 255))
					})
				ui.Text(c, "Another Redis Desktop Manager (Pure Go + MyGo UI)").
					FontSize(13).
					Bold().
					TextColor(pal.TextPrimary)

				ui.Divider(c).Vertical().Height(20)

				if ui.PrimaryButton(c, "+ 新建连接").Clicked() {
					app.OpenNewConnectionModal()
				}
				if ui.Button(c, "导入 / 导出").Clicked() {
					app.OpenImportExportModal()
				}
			})

			// 右侧全局运维与主题切换按钮
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if app.ActiveConnID != "" {
					if rt, ok := app.Runtimes[app.ActiveConnID]; ok && rt.Connected {
						if ui.Button(c, "Status 监控").Clicked() {
							app.RefreshServerStatusAsync(app.ActiveConnID)
						}
						if ui.Button(c, "CLI 控制台").Clicked() {
							app.OpenCLITab(app.ActiveConnID)
						}
						if ui.Button(c, "Pub/Sub").Clicked() {
							app.OpenPubSubTab(app.ActiveConnID)
						}
						if ui.Button(c, "慢查询日志").Clicked() {
							app.OpenSlowLogTab(app.ActiveConnID)
						}
					}
				}
				if ui.Button(c, "命令日志").Clicked() {
					app.OpenExecLogTab()
				}
				themeLabel := "浅色模式"
				if !app.DarkMode {
					themeLabel = "深色模式"
				}
				if ui.Button(c, themeLabel).Clicked() {
					app.ToggleTheme()
				}
			})
		})
}

// renderStatusBar 绘制窗口底部状态信息与统计栏
func (app *Application) renderStatusBar(c *ui.Context, pal Palette) {
	ui.Row(c).
		FillWidth().
		Height(28).
		Background(pal.HeaderBg).
		Border(1, pal.Border).
		PaddingX(12).
		AlignItems(ui.Center).
		Justify(ui.SpaceBetween).
		Children(func() {
			ui.Text(c, app.StatusBanner).
				FontSize(12).
				TextColor(pal.TextSecondary).
				SingleLine()

			ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
				logCount := len(app.LogCollector.Snapshot())
				ui.Text(c, fmt.Sprintf("已记录命令: %d 条", logCount)).
					FontSize(11).
					TextColor(pal.TextSecondary)
				ui.Text(c, "Engine: mygo/ui GPU Native").
					FontSize(11).
					TextColor(pal.Accent)
			})
		})
}
