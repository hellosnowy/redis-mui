package app

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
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
	// Title 标签页标题信号
	Title *ui.Signal[string]
	// Kind 标签页功能分类
	Kind TabKind
	// ConnID 归属的 Redis 连接 ID
	ConnID string
	// ConnName 归属的 Redis 连接名称
	ConnName string
	// DB 归属的逻辑数据库索引信号
	DB *ui.Signal[int]
	// Loading 是否正在后台加载数据
	Loading *ui.Signal[bool]
	// KeyLoadGeneration 保证刷新或筛选仅应用最新一轮键数据。
	KeyLoadGeneration uint64
	// ErrorMsg 当前标签页的局部错误提示
	ErrorMsg *ui.Signal[string]

	// --- KeyDetail 专用状态 ---
	// Detail 当前加载的键完整详情数据
	Detail *ui.Signal[*model.KeyDetail]
	// KeyRenameInput 键名编辑输入框绑定值
	KeyRenameInput *ui.Signal[string]
	// KeyTTLInput TTL 秒数编辑输入框绑定值
	KeyTTLInput *ui.Signal[string]
	// SubFilterInput Hash/List/Set/ZSet/Stream 内部元素过滤搜索框
	SubFilterInput *ui.Signal[string]
	// StringFormatMode 字符串格式化查看模式（Text / JSON / Hex / Base64）
	StringFormatMode *ui.Signal[string]
	// StringEditorText 字符串编辑区当前文本内容
	StringEditorText *ui.Signal[string]
	// FormatErrMsg 格式化语法提示信息
	FormatErrMsg *ui.Signal[string]
	// SelectedRow 表格当前选中的行下标（-1 表示未选中）
	SelectedRow *ui.Signal[int]
	// EditFieldKey 新增或编辑的字段名 / Stream 消息 ID
	EditFieldKey *ui.Signal[string]
	// EditFieldVal 新增或编辑的元素值 / 字段值
	EditFieldVal *ui.Signal[string]
	// EditFieldTTL Hash 字段级 TTL（秒，Redis 7.4+ 支持，-1 为永不过期）
	EditFieldTTL *ui.Signal[string]
	// EditZSetScore ZSet 成员分值输入框绑定值
	EditZSetScore *ui.Signal[string]
	// EditOriginalKey 记录正在编辑的原始字段名或成员值（用于重命名字段或替换成员）
	EditOriginalKey *ui.Signal[string]

	// --- Server Status 专用状态 ---
	// Status 服务器监控指标快照
	Status *ui.Signal[*model.ServerStatus]
	// InfoSearchInput INFO 键值表过滤搜索词
	InfoSearchInput *ui.Signal[string]

	// --- CLI 终端专用状态 ---
	// CLICommandInput 命令行输入框绑定值
	CLICommandInput *ui.Signal[string]
	// CLIOutputLines 终端历史输出文本行切片
	CLIOutputLines *ui.Signal[[]string]
	// CLIHistory 已执行命令历史记录切片
	CLIHistory *ui.Signal[[]string]
	// CLIHistoryIdx 当前历史回溯游标
	CLIHistoryIdx int

	// --- Pub/Sub 专用状态 ---
	// PubSubPattern 订阅频道模式输入框（默认 *）
	PubSubPattern *ui.Signal[string]
	// Subscribing 是否正在后台订阅中
	Subscribing *ui.Signal[bool]
	// CancelPubSub 停止当前订阅协程的取消函数
	CancelPubSub context.CancelFunc
	// PubSubMessages 已接收到的实时消息列表
	PubSubMessages *ui.Signal[[]model.PubSubMessage]
	// PubSubSelectedRow 选中的消息行
	PubSubSelectedRow *ui.Signal[int]
	// PublishChannel 发布目标频道名输入框
	PublishChannel *ui.Signal[string]
	// PublishPayload 发布消息内容输入框
	PublishPayload *ui.Signal[string]

	// --- SlowLog & ExecLog 专用状态 ---
	// SlowLogs 慢查询日志列表
	SlowLogs *ui.Signal[[]model.SlowLogItem]
	// SlowLogCountInput 查询慢日志条数输入框
	SlowLogCountInput *ui.Signal[string]
	// ExecLogFilter 命令审计日志过滤关键字
	ExecLogFilter *ui.Signal[string]
	// ExecLogSelected 保存选中记录，避免新日志插入后行号指向其他记录。
	ExecLogSelected *model.ExecLogEntry
}

// NewWorkspaceTab 创建并初始化所有响应式信号的标签页对象
func NewWorkspaceTab(id, title string, kind TabKind, connID, connName string) *WorkspaceTab {
	return &WorkspaceTab{
		ID:                id,
		Title:             ui.NewSignal(title),
		Kind:              kind,
		ConnID:            connID,
		ConnName:          connName,
		DB:                ui.NewSignal(0),
		Loading:           ui.NewSignal(false),
		ErrorMsg:          ui.NewSignal(""),
		Detail:            ui.NewSignal[*model.KeyDetail](nil),
		KeyRenameInput:    ui.NewSignal(""),
		KeyTTLInput:       ui.NewSignal(""),
		SubFilterInput:    ui.NewSignal(""),
		StringFormatMode:  ui.NewSignal(string(util.FormatPlainText)),
		StringEditorText:  ui.NewSignal(""),
		FormatErrMsg:      ui.NewSignal(""),
		SelectedRow:       ui.NewSignal(-1),
		EditFieldKey:      ui.NewSignal(""),
		EditFieldVal:      ui.NewSignal(""),
		EditFieldTTL:      ui.NewSignal("-1"),
		EditZSetScore:     ui.NewSignal("1.0"),
		EditOriginalKey:   ui.NewSignal(""),
		Status:            ui.NewSignal[*model.ServerStatus](nil),
		InfoSearchInput:   ui.NewSignal(""),
		CLICommandInput:   ui.NewSignal(""),
		CLIOutputLines:    ui.NewSignalFunc([]string(nil), nil),
		CLIHistory:        ui.NewSignalFunc([]string(nil), nil),
		PubSubPattern:     ui.NewSignal("*"),
		Subscribing:       ui.NewSignal(false),
		PubSubMessages:    ui.NewSignalFunc([]model.PubSubMessage(nil), nil),
		PubSubSelectedRow: ui.NewSignal(-1),
		PublishChannel:    ui.NewSignal(""),
		PublishPayload:    ui.NewSignal(""),
		SlowLogs:          ui.NewSignalFunc([]model.SlowLogItem(nil), nil),
		SlowLogCountInput: ui.NewSignal("128"),
		ExecLogFilter:     ui.NewSignal(""),
	}
}

// ConnectionRuntime 保存单个 Redis 连接在运行期的会话、扫描游标与键树状态
type ConnectionRuntime struct {
	// ConnID 连接配置 ID
	ConnID string
	// Connected 是否已成功建立连接
	Connected *ui.Signal[bool]
	// Connecting 是否正在连接或扫描中
	Connecting *ui.Signal[bool]
	// LastError 最近一次连接或操作错误描述
	LastError *ui.Signal[string]
	// Client 底层 Redis 客户端封装
	Client *redis.ClientWrapper
	// DBCounts 各逻辑数据库的键数量映射（dbIndex -> keyCount）
	DBCounts *ui.Signal[map[int]int64]
	// SelectedDBOption DB 下拉框当前选中的文本项（如 "DB0 (120)"）
	SelectedDBOption *ui.Signal[string]
	// KeyPattern 键名搜索过滤表达式（支持 * 通配符）
	KeyPattern *ui.Signal[string]
	// ExactMatch 是否开启精确键名查找
	ExactMatch *ui.Signal[bool]
	// ViewMode 键展示模式：0 为树形视图（Tree），1 为平铺列表（List）
	ViewMode *ui.Signal[int]
	// ScanCursor 当前增量 SCAN 的游标位置（0 表示已扫完一轮）
	ScanCursor uint64
	// HasMoreKeys 是否仍有未扫描完的更多键
	HasMoreKeys *ui.Signal[bool]
	// Keys 当前已扫描加载的去重键名列表
	Keys *ui.Signal[[]string]
	// keySet 用于扫描去重的内部集合
	keySet map[string]struct{}
	// TreeRoots 按分隔符构建的命名空间前缀树根节点切片
	TreeRoots []*util.KeyTreeNode
	// ExpandedFolders 记录树形视图中各目录路径的展开状态
	ExpandedFolders map[string]bool
	// FlatRows 树形视图根据展开状态拍平后的可见行切片
	FlatRows *ui.Signal[[]util.FlatTreeRow]
	// SelectedRowIdx 键列表当前选中行下标
	SelectedRowIdx *ui.Signal[int]
}

// Application 是 Redis-MUI 桌面应用的核心状态机与视图协调器
type Application struct {
	NewKeyDialogState
	TransferDeleteState
	// nativeMenu 保存原生菜单，用于同步连接与标签状态。
	nativeMenu *mygo.Menu
	// Store 本地配置持久化存储
	Store *config.Store
	// LogCollector 全局 Redis 命令执行审计收集器
	LogCollector *redis.ExecLogCollector
	// Window 主窗口引用（用于后台协程安全触发 UI 更新）
	Window *mygo.Window
	// DarkMode 当前是否处于深色主题
	DarkMode *ui.Signal[bool]
	// ConnPaneWidth 第一栏连接面板宽度（DIP，支持拖拽调节）
	ConnPaneWidth *ui.Signal[float32]
	// KeyspacePaneWidth 第二栏键空间面板宽度（DIP，支持拖拽调节）
	KeyspacePaneWidth *ui.Signal[float32]
	// ConnFilter 第一栏连接搜索筛选关键字
	ConnFilter *ui.Signal[string]
	// ConnGroupVersion 连接分组折叠状态版本号，用于在折叠或展开时通知列表重算
	ConnGroupVersion *ui.Signal[uint64]
	// collapsedConnGroups 记录第一栏中被用户折叠的连接分组名
	collapsedConnGroups map[string]bool
	// ActiveConnID 当前在第一栏选中的活动连接 ID
	ActiveConnID *ui.Signal[string]
	// Connections 当前连接配置列表信号快照
	Connections *ui.Signal[[]model.ConnectionConfig]
	// ConnectionsVersion 在连接配置增删改或只读切换时递增，通知绑定刷新
	ConnectionsVersion *ui.Signal[uint64]
	// Runtimes 各连接 ID 对应的运行期状态字典
	Runtimes map[string]*ConnectionRuntime
	// Tabs 当前右侧内容区正在展示的视图队列（单视图替换模式下最多存放 1 个当前活动视图）
	Tabs *ui.Signal[[]*WorkspaceTab]
	// ActiveTabIdx 当前激活显示的视图索引
	ActiveTabIdx *ui.Signal[int]
	// StatusBanner 底部状态栏即时反馈消息
	StatusBanner *ui.Signal[string]
	// ExecLogVersion 全局命令执行日志变更版本号
	ExecLogVersion *ui.Signal[uint64]

	// --- 连接配置模态弹窗状态 ---
	// ShowConnModal 是否显示新建/编辑连接弹窗
	ShowConnModal *ui.Signal[bool]
	// IsEditingConn true 表示编辑已有连接，false 表示新建连接
	IsEditingConn *ui.Signal[bool]
	// ConnFormModalTab 连接弹窗内的分页索引（0:常规, 1:SSH隧道, 2:SSL/TLS, 3:高级/集群）
	ConnFormModalTab *ui.Signal[int]
	// connFormID 当前编辑连接的配置 ID
	connFormID string
	// connFormPort 等数值缓存字段，用于与字符串输入分离并在校验后同步
	connFormPort      int
	connFormDefaultDB int
	connFormScanCount int
	connFormSSHPort   int
	// 连接表单文本与开关信号
	ConnName                  *ui.Signal[string]
	ConnGroup                 *ui.Signal[string]
	ConnHost                  *ui.Signal[string]
	ConnUsername              *ui.Signal[string]
	ConnPassword              *ui.Signal[string]
	ConnSeparator             *ui.Signal[string]
	ConnReadOnly              *ui.Signal[bool]
	ConnSSHEnabled            *ui.Signal[bool]
	ConnSSHHost               *ui.Signal[string]
	ConnSSHUsername           *ui.Signal[string]
	ConnSSHPassword           *ui.Signal[string]
	ConnSSHPrivateKeyPath     *ui.Signal[string]
	ConnSSHPassphrase         *ui.Signal[string]
	ConnTLSEnabled            *ui.Signal[bool]
	ConnTLSInsecureSkipVerify *ui.Signal[bool]
	ConnTLSCACertPath         *ui.Signal[string]
	ConnTLSCertPath           *ui.Signal[string]
	ConnTLSKeyPath            *ui.Signal[string]
	ConnClusterAddrs          *ui.Signal[string]
	ConnSentinelMaster        *ui.Signal[string]
	ConnSentinelPassword      *ui.Signal[string]
	// ConnPortStr 端口输入字符串
	ConnPortStr *ui.Signal[string]
	// ConnDefaultDBStr 默认 DB 输入字符串
	ConnDefaultDBStr *ui.Signal[string]
	// ConnScanCountStr 单次扫描步长输入字符串
	ConnScanCountStr *ui.Signal[string]
	// ConnSSHPortStr SSH 端口输入字符串
	ConnSSHPortStr *ui.Signal[string]
	// ConnModeStr 连接模式选择值（standalone / cluster / sentinel）
	ConnModeStr *ui.Signal[string]
	// TestConnStatus 测试连接结果反馈文本
	TestConnStatus *ui.Signal[string]
	// TestingConn 是否正在测试连接
	TestingConn *ui.Signal[bool]
	// ConnModalGeneration 隔离关闭、重开表单后的旧连接测试回调。
	ConnModalGeneration uint64

	// --- 新建 Key 弹窗状态 ---
	// ShowNewKeyModal 是否显示新建 Key 弹窗
	ShowNewKeyModal *ui.Signal[bool]
	// NewKeyConnID 新建 Key 目标连接 ID
	NewKeyConnID *ui.Signal[string]
	// NewKeyNameInput 新建 Key 名称输入框
	NewKeyNameInput *ui.Signal[string]
	// NewKeyTypeInput 新建 Key 类型选择值
	NewKeyTypeInput *ui.Signal[string]
	// NewKeyTypeIdx 新建 Key 类型分段选择器下标
	NewKeyTypeIdx *ui.Signal[int]
	// NewKeyTTLInput 新建 Key 过期时间（秒，-1 为不过期）
	NewKeyTTLInput *ui.Signal[string]
	// NewKeyExtraInput Hash 字段名 / ZSet 分值 / Stream 字段名输入框
	NewKeyExtraInput *ui.Signal[string]
	// NewKeyValueInput 新建 Key 初始内容输入框
	NewKeyValueInput *ui.Signal[string]
}

// NewApplication 创建并初始化 Redis-MUI 应用程序实例
func NewApplication() *Application {
	store, _ := config.NewStore()
	return NewApplicationWithStore(store)
}

// NewApplicationWithStore 使用指定的配置存储创建应用实例（方便测试注入）
func NewApplicationWithStore(store *config.Store) *Application {
	app := &Application{
		NewKeyDialogState: NewKeyDialogState{
			NewKeyError: ui.NewSignal(""),
			NewKeyBusy:  ui.NewSignal(false),
		},
		TransferDeleteState: TransferDeleteState{
			ShowImportExportModal:     ui.NewSignal(false),
			ImportExportText:          ui.NewSignal(""),
			ImportExportMsg:           ui.NewSignal(""),
			ImportExportError:         ui.NewSignal(false),
			ImportExportBusy:          ui.NewSignal(false),
			ShowBatchDeleteModal:      ui.NewSignal(false),
			BatchDeleteConnID:         ui.NewSignal(""),
			BatchDeletePattern:        ui.NewSignal(""),
			BatchDeletePreview:        ui.NewSignalFunc([]string(nil), nil),
			BatchDeleteError:          ui.NewSignal(""),
			BatchDeleteConfirmed:      ui.NewSignal(false),
			BatchDeletePreviewBusy:    ui.NewSignal(false),
			BatchDeleteBusy:           ui.NewSignal(false),
			BatchDeletePreviewPartial: ui.NewSignal(false),
			ShowSingleDeleteModal:     ui.NewSignal(false),
			SingleDeleteConnID:        ui.NewSignal(""),
			SingleDeleteKey:           ui.NewSignal(""),
			SingleDeleteDB:            -1,
			SingleDeleteError:         ui.NewSignal(""),
			SingleDeleteBusy:          ui.NewSignal(false),
		},
		Store:                     store,
		LogCollector:              redis.NewExecLogCollector(600),
		DarkMode:                  ui.NewSignal(store.Config.DarkMode),
		ConnPaneWidth:             ui.NewSignal[float32](defaultConnPaneWidth),
		KeyspacePaneWidth:         ui.NewSignal[float32](defaultKeyspacePaneWidth),
		ConnFilter:                ui.NewSignal(""),
		ConnGroupVersion:          ui.NewSignal[uint64](0),
		collapsedConnGroups:       make(map[string]bool),
		ActiveConnID:              ui.NewSignal(""),
		Connections:               ui.NewSignalFunc(append([]model.ConnectionConfig(nil), store.Config.Connections...), nil),
		ConnectionsVersion:        ui.NewSignal[uint64](0),
		Runtimes:                  make(map[string]*ConnectionRuntime),
		Tabs:                      ui.NewSignalFunc([]*WorkspaceTab(nil), nil),
		ActiveTabIdx:              ui.NewSignal(0),
		StatusBanner:              ui.NewSignal("就绪，请选择连接开始管理"),
		ExecLogVersion:            ui.NewSignal[uint64](0),
		ShowConnModal:             ui.NewSignal(false),
		IsEditingConn:             ui.NewSignal(false),
		ConnFormModalTab:          ui.NewSignal(0),
		ConnName:                  ui.NewSignal(""),
		ConnGroup:                 ui.NewSignal(""),
		ConnHost:                  ui.NewSignal(""),
		ConnUsername:              ui.NewSignal(""),
		ConnPassword:              ui.NewSignal(""),
		ConnSeparator:             ui.NewSignal(""),
		ConnReadOnly:              ui.NewSignal(false),
		ConnSSHEnabled:            ui.NewSignal(false),
		ConnSSHHost:               ui.NewSignal(""),
		ConnSSHUsername:           ui.NewSignal(""),
		ConnSSHPassword:           ui.NewSignal(""),
		ConnSSHPrivateKeyPath:     ui.NewSignal(""),
		ConnSSHPassphrase:         ui.NewSignal(""),
		ConnTLSEnabled:            ui.NewSignal(false),
		ConnTLSInsecureSkipVerify: ui.NewSignal(false),
		ConnTLSCACertPath:         ui.NewSignal(""),
		ConnTLSCertPath:           ui.NewSignal(""),
		ConnTLSKeyPath:            ui.NewSignal(""),
		ConnClusterAddrs:          ui.NewSignal(""),
		ConnSentinelMaster:        ui.NewSignal(""),
		ConnSentinelPassword:      ui.NewSignal(""),
		ConnPortStr:               ui.NewSignal(""),
		ConnDefaultDBStr:          ui.NewSignal(""),
		ConnScanCountStr:          ui.NewSignal(""),
		ConnSSHPortStr:            ui.NewSignal(""),
		ConnModeStr:               ui.NewSignal(""),
		TestConnStatus:            ui.NewSignal(""),
		TestingConn:               ui.NewSignal(false),
		ShowNewKeyModal:           ui.NewSignal(false),
		NewKeyConnID:              ui.NewSignal(""),
		NewKeyNameInput:           ui.NewSignal(""),
		NewKeyTypeInput:           ui.NewSignal(string(model.KeyTypeString)),
		NewKeyTypeIdx:             ui.NewSignal(0),
		NewKeyTTLInput:            ui.NewSignal("-1"),
		NewKeyExtraInput:          ui.NewSignal(""),
		NewKeyValueInput:          ui.NewSignal(""),
	}
	app.LogCollector.SetOnChange(func() {
		app.RunUI(func() {
			app.ExecLogVersion.Update(func(v uint64) uint64 { return v + 1 })
		})
	})
	for _, c := range store.Config.Connections {
		app.ensureRuntime(c.ID)
	}
	if len(store.Config.Connections) > 0 {
		app.ActiveConnID.Set(store.Config.Connections[0].ID)
	}
	return app
}

// syncConnections 将持久化存储中的连接切片同步到响应式信号并递增版本号
func (app *Application) syncConnections() {
	if app.Store != nil {
		app.Connections.Set(append([]model.ConnectionConfig(nil), app.Store.Config.Connections...))
	} else {
		app.Connections.Set(nil)
	}
	app.ConnectionsVersion.Update(func(v uint64) uint64 { return v + 1 })
}

// loadConnFormSignals 将连接配置结构体加载到连接弹窗的各个响应式输入信号
func (app *Application) loadConnFormSignals(cfg model.ConnectionConfig) {
	app.connFormID = cfg.ID
	app.connFormPort = cfg.Port
	app.connFormDefaultDB = cfg.DefaultDB
	app.connFormScanCount = cfg.ScanCount
	app.connFormSSHPort = cfg.SSH.Port
	app.ConnName.Set(cfg.Name)
	app.ConnGroup.Set(cfg.Group)
	app.ConnHost.Set(cfg.Host)
	app.ConnUsername.Set(cfg.Username)
	app.ConnPassword.Set(cfg.Password)
	app.ConnSeparator.Set(cfg.Separator)
	app.ConnReadOnly.Set(cfg.ReadOnly)
	app.ConnSSHEnabled.Set(cfg.SSH.Enabled)
	app.ConnSSHHost.Set(cfg.SSH.Host)
	app.ConnSSHUsername.Set(cfg.SSH.Username)
	app.ConnSSHPassword.Set(cfg.SSH.Password)
	app.ConnSSHPrivateKeyPath.Set(cfg.SSH.PrivateKeyPath)
	app.ConnSSHPassphrase.Set(cfg.SSH.Passphrase)
	app.ConnTLSEnabled.Set(cfg.TLS.Enabled)
	app.ConnTLSInsecureSkipVerify.Set(cfg.TLS.InsecureSkipVerify)
	app.ConnTLSCACertPath.Set(cfg.TLS.CACertPath)
	app.ConnTLSCertPath.Set(cfg.TLS.CertPath)
	app.ConnTLSKeyPath.Set(cfg.TLS.KeyPath)
	app.ConnClusterAddrs.Set(cfg.ClusterAddrs)
	app.ConnSentinelMaster.Set(cfg.SentinelMaster)
	app.ConnSentinelPassword.Set(cfg.SentinelPassword)
	mode := string(cfg.Mode)
	if mode == "" {
		mode = string(model.ModeStandalone)
	}
	app.ConnModeStr.Set(mode)
}

// buildConnFormFromSignals 从连接弹窗的信号组快照重建 ConnectionConfig 结构体
func (app *Application) buildConnFormFromSignals() model.ConnectionConfig {
	return model.ConnectionConfig{
		ID:               app.connFormID,
		Name:             app.ConnName.Peek(),
		Group:            app.ConnGroup.Peek(),
		Mode:             model.ConnectionMode(app.ConnModeStr.Peek()),
		Host:             app.ConnHost.Peek(),
		Port:             app.connFormPort,
		Username:         app.ConnUsername.Peek(),
		Password:         app.ConnPassword.Peek(),
		DefaultDB:        app.connFormDefaultDB,
		Separator:        app.ConnSeparator.Peek(),
		ReadOnly:         app.ConnReadOnly.Peek(),
		ClusterAddrs:     app.ConnClusterAddrs.Peek(),
		SentinelMaster:   app.ConnSentinelMaster.Peek(),
		SentinelPassword: app.ConnSentinelPassword.Peek(),
		ScanCount:        app.connFormScanCount,
		SSH: model.SSHConfig{
			Enabled:        app.ConnSSHEnabled.Peek(),
			Host:           app.ConnSSHHost.Peek(),
			Port:           app.connFormSSHPort,
			Username:       app.ConnSSHUsername.Peek(),
			Password:       app.ConnSSHPassword.Peek(),
			PrivateKeyPath: app.ConnSSHPrivateKeyPath.Peek(),
			Passphrase:     app.ConnSSHPassphrase.Peek(),
		},
		TLS: model.TLSConfig{
			Enabled:            app.ConnTLSEnabled.Peek(),
			InsecureSkipVerify: app.ConnTLSInsecureSkipVerify.Peek(),
			CACertPath:         app.ConnTLSCACertPath.Peek(),
			CertPath:           app.ConnTLSCertPath.Peek(),
			KeyPath:            app.ConnTLSKeyPath.Peek(),
		},
	}
}

// ensureRuntime 确保指定连接 ID 拥有已初始化的 ConnectionRuntime
func (app *Application) ensureRuntime(connID string) *ConnectionRuntime {
	if rt, ok := app.Runtimes[connID]; ok {
		return rt
	}
	rt := &ConnectionRuntime{
		ConnID:           connID,
		Connected:        ui.NewSignal(false),
		Connecting:       ui.NewSignal(false),
		LastError:        ui.NewSignal(""),
		DBCounts:         ui.NewSignalFunc(make(map[int]int64), nil),
		SelectedDBOption: ui.NewSignal("DB0"),
		KeyPattern:       ui.NewSignal("*"),
		ExactMatch:       ui.NewSignal(false),
		ViewMode:         ui.NewSignal(0), // 默认树形视图
		HasMoreKeys:      ui.NewSignal(false),
		Keys:             ui.NewSignalFunc([]string(nil), nil),
		keySet:           make(map[string]struct{}),
		ExpandedFolders:  make(map[string]bool),
		FlatRows:         ui.NewSignalFunc([]util.FlatTreeRow(nil), nil),
		SelectedRowIdx:   ui.NewSignal(-1),
	}
	app.Runtimes[connID] = rt
	return rt
}

// findConnectionConfig 根据连接 ID 查找对应的配置结构体（不直接订阅信号，避免视图主体误报未跟踪读取）
func (app *Application) findConnectionConfig(connID string) (model.ConnectionConfig, bool) {
	if app.Store == nil {
		return model.ConnectionConfig{}, false
	}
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
}

// SetStatus 更新底部状态栏提示信息
func (app *Application) SetStatus(format string, args ...interface{}) {
	app.StatusBanner.Set(fmt.Sprintf(format, args...))
}

// SetupMenu 配置桌面端原生顶部应用菜单栏
func (app *Application) SetupMenu() {
	app.nativeMenu = app.buildNativeMenu()
	app.syncNativeMenu()
	mygo.App.SetMenu(app.nativeMenu)
}

// ToggleTheme 切换深色与浅色外观主题并持久化到配置文件
func (app *Application) ToggleTheme() {
	dark := !app.DarkMode.Peek()
	app.DarkMode.Set(dark)
	app.Store.Config.DarkMode = dark
	_ = app.Store.Save()
	if dark {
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
	keys := append([]string(nil), rt.Keys.Peek()...)
	sort.Strings(keys)
	rt.Keys.Set(keys)
	rt.TreeRoots = util.BuildKeyTree(keys, sep)
	// 若首次加载且顶层目录较少，默认自动展开第一层文件夹方便预览
	if len(rt.ExpandedFolders) == 0 && len(rt.TreeRoots) <= 5 {
		for _, r := range rt.TreeRoots {
			if !r.IsLeaf {
				rt.ExpandedFolders[r.FullPath] = true
			}
		}
	}
	rt.FlatRows.Set(util.FlattenVisibleTree(rt.TreeRoots, rt.ExpandedFolders))
}

// ConnectAndLoad 异步建立 Redis 连接、拉取 INFO 状态、初始化 DB 键统计并执行首轮 SCAN
func (app *Application) ConnectAndLoad(connID string) {
	cfg, ok := app.findConnectionConfig(connID)
	if !ok {
		return
	}
	rt := app.ensureRuntime(connID)
	if rt.Connecting.Peek() {
		return
	}
	rt.Connecting.Set(true)
	rt.LastError.Set("")
	app.ActiveConnID.Set(connID)
	app.SetStatus("正在连接 [%s] (%s:%d)...", cfg.Name, cfg.Host, cfg.Port)

	pattern := rt.KeyPattern.Peek()
	exact := rt.ExactMatch.Peek()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		cw, err := redis.NewClientWrapper(cfg, app.LogCollector)
		if err != nil {
			app.RunUI(func() {
				rt.Connecting.Set(false)
				rt.Connected.Set(false)
				rt.LastError.Set(err.Error())
				app.SetStatus("连接 [%s] 失败: %v", cfg.Name, err)
			})
			return
		}

		status, dbMap, err := cw.FetchServerStatus(ctx)
		if err != nil {
			cw.Close()
			app.RunUI(func() {
				rt.Connecting.Set(false)
				rt.Connected.Set(false)
				rt.LastError.Set(err.Error())
				app.SetStatus("连接 [%s] PING/INFO 失败: %v", cfg.Name, err)
			})
			return
		}

		keys, nextCur, scanErr := cw.ScanKeys(ctx, pattern, exact, 0, cfg.EffectiveScanCount())

		app.RunUI(func() {
			if rt.Client != nil {
				rt.Client.Close()
			}
			rt.Client = cw
			rt.Connecting.Set(false)
			rt.Connected.Set(true)
			rt.DBCounts.Set(dbMap)
			rt.SelectedDBOption.Set(formatDBOption(cw.CurrentDB, dbMap[cw.CurrentDB]))
			if scanErr != nil {
				rt.LastError.Set(scanErr.Error())
			} else {
				rt.keySet = make(map[string]struct{}, len(keys))
				newKeys := make([]string, 0, len(keys))
				for _, k := range keys {
					if _, exists := rt.keySet[k]; !exists {
						rt.keySet[k] = struct{}{}
						newKeys = append(newKeys, k)
					}
				}
				rt.Keys.Set(newKeys)
				rt.ScanCursor = nextCur
				rt.HasMoreKeys.Set(nextCur != 0)
				app.RebuildKeyTree(connID)
			}
			app.updateStatusTab(cfg, status, app.ActiveConnID.Peek() == connID)
			app.SetStatus("已连接 [%s]，Redis %s，当前库加载 %d 个键", cfg.Name, status.RedisVersion, len(rt.Keys.Peek()))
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
	rt.Connected.Set(false)
	rt.Connecting.Set(false)
	rt.Keys.Set(nil)
	rt.TreeRoots = nil
	rt.FlatRows.Set(nil)
	rt.SelectedRowIdx.Set(-1)
	app.SetStatus("已断开连接")
}

// ScanKeysAsync 重新扫描或增量扫描指定连接的键列表（reset=true 时从游标 0 重新开始）
func (app *Application) ScanKeysAsync(connID string, reset bool, scanAll bool) {
	rt := app.ensureRuntime(connID)
	if !rt.Connected.Peek() || rt.Client == nil || rt.Connecting.Peek() {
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
	rt.Connecting.Set(true)
	pattern := rt.KeyPattern.Peek()
	exact := rt.ExactMatch.Peek()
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
			rt.Connecting.Set(false)
			if lastErr != nil {
				rt.LastError.Set(lastErr.Error())
				app.SetStatus("扫描键失败: %v", lastErr)
				return
			}
			if dbMap != nil {
				rt.DBCounts.Set(dbMap)
				rt.SelectedDBOption.Set(formatDBOption(rt.Client.CurrentDB, dbMap[rt.Client.CurrentDB]))
			}
			var newKeys []string
			if reset {
				rt.keySet = make(map[string]struct{}, len(allBatch))
				newKeys = make([]string, 0, len(allBatch))
			} else {
				prev := rt.Keys.Peek()
				newKeys = make([]string, len(prev), len(prev)+len(allBatch))
				copy(newKeys, prev)
			}
			for _, k := range allBatch {
				if _, exists := rt.keySet[k]; !exists {
					rt.keySet[k] = struct{}{}
					newKeys = append(newKeys, k)
				}
			}
			rt.Keys.Set(newKeys)
			rt.ScanCursor = curr
			rt.HasMoreKeys.Set(curr != 0)
			app.RebuildKeyTree(connID)
			app.SetStatus("键扫描完成：当前已加载 %d 个键 (HasMore=%v)", len(newKeys), rt.HasMoreKeys.Peek())
		})
	}()
}

// SwitchDatabaseAsync 切换连接当前的逻辑数据库（DB0~DB15）并重新扫描键列表
func (app *Application) SwitchDatabaseAsync(connID string, dbIdx int) {
	rt := app.ensureRuntime(connID)
	if !rt.Connected.Peek() || rt.Client == nil {
		return
	}
	rt.Connecting.Set(true)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		if err := rt.Client.SelectDB(ctx, dbIdx); err != nil {
			app.RunUI(func() {
				rt.Connecting.Set(false)
				app.SetStatus("切换至 DB%d 失败: %v", dbIdx, err)
			})
			return
		}
		app.RunUI(func() {
			rt.Connecting.Set(false)
			dbMap := rt.DBCounts.Peek()
			rt.SelectedDBOption.Set(formatDBOption(dbIdx, dbMap[dbIdx]))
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

const (
	// defaultConnPaneWidth 第一栏连接列表默认宽度（DIP）
	defaultConnPaneWidth float32 = 350
	// minConnPaneWidth 第一栏连接列表最小宽度（DIP）
	minConnPaneWidth float32 = 200
	// maxConnPaneWidth 第一栏连接列表最大宽度（DIP）
	maxConnPaneWidth float32 = 520
	// minRightAreaWidth 右侧区域（键空间 + 键详情）最小总宽度（DIP）
	minRightAreaWidth float32 = 740
	// defaultKeyspacePaneWidth 第二栏键空间数据默认宽度（DIP）
	defaultKeyspacePaneWidth float32 = 330
	// minKeyspacePaneWidth 第二栏键空间数据最小宽度（DIP）
	minKeyspacePaneWidth float32 = 220
	// maxKeyspacePaneWidth 第二栏键空间数据最大宽度（DIP）
	maxKeyspacePaneWidth float32 = 520
	// minDetailPaneWidth 第三栏键详情工作区最小宽度（DIP）
	minDetailPaneWidth float32 = 460
)

// clampSplitWidth 按照 MyGo SplitLimits.fit 规则计算分栏实际有效宽度。
func clampSplitWidth(v, total, firstMin, firstMax, secondMin float32) float32 {
	if firstMax > 0 {
		v = min(v, max(firstMax, firstMin))
	}
	if total > 0 {
		v = min(v, total-1-secondMin)
	}
	return max(v, firstMin)
}

// effectiveConnPaneWidth 返回当前窗口宽度下第一栏连接列表的实际渲染宽度。
func (app *Application) effectiveConnPaneWidth(windowWidth float32) float32 {
	return clampSplitWidth(app.ConnPaneWidth.Get(), windowWidth, minConnPaneWidth, maxConnPaneWidth, minRightAreaWidth)
}

// effectiveRightAreaWidth 返回当前窗口宽度下右侧横跨区域（工具栏、多标签栏及键空间+键详情）的可用宽度。
func (app *Application) effectiveRightAreaWidth(windowWidth float32) float32 {
	return max(0, windowWidth-app.effectiveConnPaneWidth(windowWidth)-1)
}

// effectiveKeyspacePaneWidth 返回当前窗口宽度下第二栏键空间的实际渲染宽度。
func (app *Application) effectiveKeyspacePaneWidth(windowWidth float32) float32 {
	rightW := app.effectiveRightAreaWidth(windowWidth)
	return clampSplitWidth(app.KeyspacePaneWidth.Get(), rightW, minKeyspacePaneWidth, maxKeyspacePaneWidth, minDetailPaneWidth)
}

// workspaceWidth 计算三栏布局下第三栏键详情工作区的有效可用宽度（扣除键空间栏及分割线）。
func (app *Application) workspaceWidth(windowWidth float32) float32 {
	rightW := app.effectiveRightAreaWidth(windowWidth)
	return max(0, rightW-app.effectiveKeyspacePaneWidth(windowWidth)-1)
}

// View 是传给 mygo/ui 的顶层保留式声明式渲染入口函数（窗口打开时运行一次）
func (app *Application) View() {
	c := ui.Current()
	ui.Effect(func() {
		c.SetTheme(NativeTheme(app.DarkMode.Get()))
	})
	ui.Effect(func() {
		connID := app.ActiveConnID.Get()
		if rt := app.Runtimes[connID]; rt != nil {
			_ = rt.Connected.Get()
			_ = rt.Connecting.Get()
		}
		_ = app.ConnectionsVersion.Get()
		_ = len(app.Tabs.Get())
		_ = app.NewKeyBusy.Get()
		_ = app.ShowConnModal.Get()
		_ = app.ShowNewKeyModal.Get()
		_ = app.ShowImportExportModal.Get()
		_ = app.ShowBatchDeleteModal.Get()
		_ = app.ShowSingleDeleteModal.Get()
		app.syncNativeMenu()
	})

	ui.Column().
		Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(colWindowBg)).
		Children(func() {
			// 主体布局：左侧第一栏连接列表，右侧顶部横跨实例工具与多标签栏、下方键空间与键详情左右分栏
			ui.Row().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
				ui.Split(app.ConnPaneWidth, app.renderConnectionsPane, app.renderRightWorkspace).
					Reset(defaultConnPaneWidth).
					Limits(ui.SplitLimits{FirstMin: minConnPaneWidth, FirstMax: maxConnPaneWidth, SecondMin: minRightAreaWidth}).
					Style(s.Width(s.Fill), s.Height(s.Fill))
			})

			// 底部状态栏
			app.renderStatusBar()

			// 各类模态对话框（新建/编辑连接、新建 Key、导入导出、批量删除）
			app.renderModals()
		})
}

// renderStatusBar 绘制窗口底部状态信息与统计栏
func (app *Application) renderStatusBar() {
	ui.Row().Style(s.Width(s.Fill), s.Height(30), s.Background(colHeaderBg), s.Padding(0, 16, 0, 16), s.Gap(20), s.Align(s.Center)).Children(func() {
		ui.Text(app.StatusBanner).Style(s.Grow(1), s.FontSize(11), s.TextColor(colTextSecondary), s.SingleLine(true)).Tooltip(app.StatusBanner)
		ui.Text(func() string {
			_ = app.ExecLogVersion.Get()
			return fmt.Sprintf("已记录命令: %d 条", len(app.LogCollector.Snapshot()))
		}).Style(s.FontSize(11), s.TextColor(colTextSecondary), s.SingleLine(true))
	})
}
