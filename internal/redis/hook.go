package redis

import (
	"context"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"redis-mui/internal/model"
)

// ExecLogCollector 维护一个固定容量的线程安全命令执行日志环形列表，供 GUI 实时审计查看
type ExecLogCollector struct {
	// mu 保护日志切片与变更回调的读写锁
	mu sync.RWMutex
	// maxEntries 最大保留日志条数
	maxEntries int
	// entries 按时间顺序追加的日志切片
	entries []model.ExecLogEntry
	// onChange 日志列表发生变更时触发的可选回调（在释放锁后调用）
	onChange func()
}

// NewExecLogCollector 创建指定最大容量的命令执行日志收集器
func NewExecLogCollector(maxEntries int) *ExecLogCollector {
	if maxEntries <= 0 {
		maxEntries = 500
	}
	return &ExecLogCollector{
		maxEntries: maxEntries,
		entries:    make([]model.ExecLogEntry, 0, maxEntries),
	}
}

// SetOnChange 注册日志追加或清空时的变更通知回调
func (c *ExecLogCollector) SetOnChange(fn func()) {
	c.mu.Lock()
	c.onChange = fn
	c.mu.Unlock()
}

// Append 追加一条命令执行日志，超出最大容量时自动淘汰最早记录
func (c *ExecLogCollector) Append(entry model.ExecLogEntry) {
	c.mu.Lock()
	if len(c.entries) >= c.maxEntries {
		copy(c.entries, c.entries[1:])
		c.entries[len(c.entries)-1] = entry
	} else {
		c.entries = append(c.entries, entry)
	}
	cb := c.onChange
	c.mu.Unlock()

	if cb != nil {
		cb()
	}
}

// Snapshot 返回逆序（最新在前）的日志快照切片
func (c *ExecLogCollector) Snapshot() []model.ExecLogEntry {
	c.mu.RLock()
	defer c.mu.RUnlock()

	out := make([]model.ExecLogEntry, len(c.entries))
	for i := range c.entries {
		out[i] = c.entries[len(c.entries)-1-i]
	}
	return out
}

// Clear 清空所有已记录的执行日志
func (c *ExecLogCollector) Clear() {
	c.mu.Lock()
	c.entries = c.entries[:0]
	cb := c.onChange
	c.mu.Unlock()

	if cb != nil {
		cb()
	}
}

// CommandLogHook 实现 go-redis v9 的 redis.Hook 接口，拦截单条命令与 Pipeline 执行耗时
type CommandLogHook struct {
	// connName 关联的连接显示名称
	connName string
	// dbGetter 动态获取当前选中数据库编号的回调
	dbGetter func() int
	// collector 全局命令日志收集器
	collector *ExecLogCollector
}

// NewCommandLogHook 创建绑定指定连接的命令拦截器
func NewCommandLogHook(connName string, dbGetter func() int, collector *ExecLogCollector) *CommandLogHook {
	return &CommandLogHook{
		connName:  connName,
		dbGetter:  dbGetter,
		collector: collector,
	}
}

// DialHook 实现拨号阶段的拦截透传
func (h *CommandLogHook) DialHook(next goredis.DialHook) goredis.DialHook {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		return next(ctx, network, addr)
	}
}

// ProcessHook 拦截单条 Redis 命令执行，统计毫秒耗时并写入审计日志
func (h *CommandLogHook) ProcessHook(next goredis.ProcessHook) goredis.ProcessHook {
	return func(ctx context.Context, cmd goredis.Cmder) error {
		start := time.Now()
		err := next(ctx, cmd)
		durMs := float64(time.Since(start).Microseconds()) / 1000.0

		if h.collector != nil {
			errMsg := ""
			if err != nil && err != goredis.Nil {
				errMsg = err.Error()
			}
			h.collector.Append(model.ExecLogEntry{
				Time:       start.Format("15:04:05.000"),
				ConnName:   h.connName,
				DB:         h.currentDB(),
				Command:    formatCmderArgs(cmd),
				DurationMs: durMs,
				Error:      errMsg,
			})
		}
		return err
	}
}

// ProcessPipelineHook 拦截 Pipeline 批量命令执行并写入审计日志
func (h *CommandLogHook) ProcessPipelineHook(next goredis.ProcessPipelineHook) goredis.ProcessPipelineHook {
	return func(ctx context.Context, cmds []goredis.Cmder) error {
		start := time.Now()
		err := next(ctx, cmds)
		durMs := float64(time.Since(start).Microseconds()) / 1000.0

		if h.collector != nil && len(cmds) > 0 {
			errMsg := ""
			if err != nil && err != goredis.Nil {
				errMsg = err.Error()
			}
			summary := fmt.Sprintf("[PIPELINE %d cmds] %s ...", len(cmds), formatCmderArgs(cmds[0]))
			h.collector.Append(model.ExecLogEntry{
				Time:       start.Format("15:04:05.000"),
				ConnName:   h.connName,
				DB:         h.currentDB(),
				Command:    summary,
				DurationMs: durMs,
				Error:      errMsg,
			})
		}
		return err
	}
}

// currentDB 获取当前激活的数据库索引
func (h *CommandLogHook) currentDB() int {
	if h.dbGetter != nil {
		return h.dbGetter()
	}
	return 0
}

// formatCmderArgs 将 Cmder 的参数格式化为单行摘要文本（对超长参数进行截断保护）
func formatCmderArgs(cmd goredis.Cmder) string {
	args := cmd.Args()
	parts := make([]string, 0, len(args))
	for i, a := range args {
		s := fmt.Sprintf("%v", a)
		if i == 0 {
			s = strings.ToUpper(s)
		} else if len(s) > 80 {
			s = s[:80] + "..."
		}
		if strings.ContainsAny(s, " \t\n") {
			s = fmt.Sprintf("%q", s)
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, " ")
}
