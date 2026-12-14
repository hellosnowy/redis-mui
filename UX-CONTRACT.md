# Redis-MUI 界面约定

## Product context

面向开发者的原生桌面 Redis 管理工具。中文操作文案，Redis 技术名称保留英文。保持 v0.0.1 的连接、数据访问和权限语义；此次修改只调整显示与入口排布。时间沿用现有本地显示。

## Business-context sources

用户本轮要求规定原生 Go + MyGo 架构；功能依据为 README.md。连接模式与只读属性由 `internal/model/connection.go` 定义，Redis 操作规则由 `internal/redis/client.go` 实现。本次没有增加权限、数据生命周期或删除规则。

## Visual contract

参见 DESIGN.md。`internal/app/theme.go` 是运行时语义颜色与 MyGo 主题的唯一来源。支持现有手动深浅主题切换及偏好保存。

## Canonical UI Map

| Capability | Canonical owner | Source of truth | Allowed variants | Verification |
|---|---|---|---|---|
| Table Selection | MyGo Table/List + ListState | 各 WorkspaceTab 状态 | 当前行 | 原生 Tester |
| Select/Listbox | MyGo Select | MyGo v0.9.0 | 原生 Go 控件 | 弹出与键盘检查 |
| Form | MyGo Field/TextInput | view_modals.go | 新建/编辑 | Tester、原生窗口 |
| Scrollbar | MyGo Theme | NativeTheme | 列表/正文滚动 | 原生渲染 |
| Toast | MyGo Toast 与 Application.SetStatus | app.go | 瞬时提示/持久状态栏 | 原生渲染 |
| CRUD | Application + Redis ClientWrapper | 现有 app 与 redis 方法 | 原有工作流 | 既有测试 |

## Navigation and responsive behavior

保持左侧连接与键空间、右侧多标签工作区。全局操作不随标签页变化。实例工具取决于当前活动连接是否在线，不取决于是否存在标签页。最小窗口为 980×640，侧栏可调宽；长标签可横向滚动，数据列表内部滚动。搜索、选择与格式模式保留在现有运行时及标签对象中，不使用网页 URL 状态。

全局操作通过原生菜单提供，移除 logo 工具栏与欢迎页重复按钮。新建 Key 菜单使用 Ctrl+Shift+N，仅在活动连接在线且可写时启用；键空间上下文的新建入口保留。

四类模态弹窗打开时，原生菜单中的工作区动作和相应快捷键均禁用，并在回调入口再次检查；主题切换及表单编辑角色保留。关闭左侧未选中标签时保持当前标签身份；主动选择标签同时更新连接工具上下文。集合刷新或筛选成功后清除旧行选中与编辑身份，避免新行复用旧编辑值；仅应用最新一轮键加载结果。

## Overlays and feedback

使用 MyGo Modal、Select 和原生菜单，不另造弹出层。连接表单取消关闭弹窗，保留原有保存行为与字段次序。错误与加载采用现有文本提示及 MyGo Spinner。复制反馈不回显凭据。此次不修改现有远程读写或删除行为。

系统菜单与实例工具栏共享 `openInstanceTool` 的在线检查。无活动连接时禁用实例工具菜单，空标签时禁用关闭标签菜单。编辑菜单使用 MyGo 的撤销、重做、剪切、复制、粘贴和全选角色。关闭全部标签通过同一方法释放订阅；保留 Ctrl+N、Ctrl+T、Ctrl+L，增加实例工具 Ctrl+1-4 及关闭标签 Ctrl+W、Ctrl+Shift+W。

CLI 回车与执行按钮共用输入提交方法。Pub/Sub 主动停止或被新订阅替代后，旧订阅回调不再覆盖当前订阅状态；发布和慢日志刷新忙碌时禁用重复操作，失败显示在当前页。连接弹窗的四页保留字段值，取消不保存，保存失败不关闭弹窗。工具页的日志详情、消息详情只读；清空动作只清理本地已收集内容，不删除服务器数据。

连接测试结果必须匹配当前弹窗代次及测试时的参数快照。关闭、重开和保存尝试会使旧测试结果失效；测试中修改参数后提示重新测试。端口、默认数据库及扫描步长在测试和保存前显式校验，非法值不静默回退。

新建 Key 提交前校验名称、类型、TTL 和分值，错误留在弹窗中；新建操作在服务器原子检查重名，不覆盖已有 Key 或向已有集合追加。名称冲突时提示更换名称并保留输入；修改已有数据从键详情进入。动态附加字段与初始内容字段使用独立稳定的 MyGo Context.Key，切换类型不串用编辑状态或占位文字。导入说明按连接 ID 合并及覆盖规则，包含凭据的 JSON 仅由用户主动复制或粘贴。批量删除需要有效预览与明确确认，预览条件或连接会话改变后不得继续确认旧结果；删除只使用捕获的预览键集合。弹窗关闭重开后，旧异步回调不得覆盖新一轮表单状态。

## Verification

`go test ./...` 覆盖原有逻辑与 UI 渲染；`TestNativeWorkspaceStates` 检查双主题、1400×880 与 980×640、关闭最后标签后的实例入口、CLI 打开及连接弹窗取消。`REDIS_MUI_SCREENSHOT_DIR` 可输出原生 Tester 截图。原生构建 `go build -p 1`，Windows 发布可使用 `-ldflags="-s -w -H windowsgui"`。

测试使用临时配置及模拟数据，不连接用户 Redis、不执行远程增删改。无障碍全矩阵、真实 Redis 端到端和跨平台原生窗口验证不由截图或静态审计替代。
