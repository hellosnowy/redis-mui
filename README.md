# Redis-MUI

基于纯 Go 与原生桌面 UI 框架 [MyGo](https://github.com/egoist/mygo) 构建的轻量级、高性能 Redis 桌面管理工具。

## 项目简介

Redis-MUI 旨在提供 Redis Desktop Manager/DBX 的桌面端操作体验，无需 Electron 或 WebView 运行时，直接通过 Go 编译为原生桌面应用。

### 主要特性

- **多连接与多模式支持**
  - 支持 **Standalone（单机）**、**Cluster（集群）**、**Sentinel（哨兵）** 三种拓扑模式。
  - 支持连接分组管理、Redis 6.0+ ACL 用户名认证以及**只读保护模式（Read-Only）**，防止误写入或误删除。
- **安全隧道与加密连接**
  - 内置 **SSH 隧道**（支持密码认证与 PEM 私钥 + 口令认证）。
  - 支持 **SSL/TLS** 加密连接（支持自定义 CA 根证书、客户端证书/私钥及跳过证书校验选项）。
- **键空间浏览与 6 大数据类型管理**
  - 支持增量 `SCAN` 扫描与按命名空间分隔符（默认 `:`）构建树形键视图。
  - 完整支持 `String`、`Hash`、`List`、`Set`、`ZSet`、`Stream` 六种数据结构查看与编辑：
    - `String`：支持 `Text` / `JSON` / `Hex` / `Base64` 多种格式化视图。
    - `Hash`：支持字段增删改及 Redis 7.4+ 字段级 TTL。
    - `Stream`：支持消息条目查看与消费组（Consumer Group）信息展示。
  - 支持键名重命名与键级 TTL 管理。
  - 新建 Key 原子检查重名，不覆盖已有数据；修改已有键请从详情页进入。受限 ACL 需要允许 `EVAL`、`EXISTS`、对应类型的写命令，以及设置正数 TTL 时的 `EXPIRE`。
- **多标签工作区**
  - **Server Status**：服务器运行指标、`Keyspace` 统计与 `INFO` 参数搜索面板。
  - **Key Detail**：键元数据与内容编辑器。
  - **CLI**：交互式 Redis 命令行控制台。
  - **Pub/Sub**：频道消息订阅与发布调试。
  - **SlowLog**：慢查询日志分析。
  - **ExecLog**：GUI 底层执行命令审计流水。
- **个性化与配置持久化**
  - 支持深色 / 浅色（Dark / Light）主题切换。
  - 连接与偏好配置自动持久化至 `~/.redis-mui/config.json`，支持配置导入与导出。

### 目录结构

```text
redis-mui/
├── main.go               # 应用启动入口与主窗口初始化
├── go.mod / go.sum       # Go 模块依赖定义
├── internal/
│   ├── app/              # 桌面 UI 视图、主题配色与多标签交互逻辑
│   ├── config/           # 本地 JSON 配置文件读写与导入导出
│   ├── model/            # 连接配置、键详情与服务器状态数据模型
│   ├── redis/            # Redis 客户端封装、命令 Hook 与 SSH 隧道实现
│   └── util/             # 数据格式化工具与键命名空间树构建逻辑
└── LICENSE               # MIT 开源协议
```

---

## 开发

### 环境要求

- **Go**：`1.27.4` 及以上（见 [go.mod](go.mod)）
- **核心依赖**：
  - `github.com/egoist/mygo`（原生桌面 UI）
  - `github.com/redis/go-redis/v9`（Redis 客户端）
  - `golang.org/x/crypto`（SSH 隧道支持）

### 拉取依赖

```bash
go mod download
```

### 本地运行

```bash
go run .
```

### 运行测试

```bash
go test ./...
```

目前包含 `internal/app`、`internal/redis` 与 `internal/util` 包的单元测试。

---

## 编译

### 开发构建

- **Windows**：

  ```bash
  go build -o redis-mui.exe .
  ```

- **Linux / macOS**：

  ```bash
  go build -o redis-mui .
  ```

### 发布构建（减小体积）

去除符号表和调试信息：

- **Windows（隐藏控制台窗口）**：

  ```bash
  go build -ldflags="-s -w -H windowsgui" -o redis-mui.exe .
  ```

- **Linux / macOS**：

  ```bash
  go build -ldflags="-s -w" -o redis-mui .
  ```

---

## 开源协议

本项目基于 [MIT License](LICENSE) 开源。
