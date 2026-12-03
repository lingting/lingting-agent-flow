package sqlite

import (
	"context"
	"database/sql"

	"github.com/lingting/agentflow/internal/storage"
)

// dbStore 把连接池上的各实体仓储组合成 storage.Store。
//
// 直接调用其方法等价于每个方法各自使用一条连接，不构成跨实体事务；
// 需要跨实体原子更新时使用 DB.WithTx。
type dbStore struct {
	roleStore
	executionHostStore
	requirementStore
	// configStore 提供内置运行配置的读写；配置只有一行，不参与业务实体事务。
	configStore
	// projectStore 提供项目登记信息的读写；项目是任务必填的关联对象。
	projectStore
	// projectExecutionStore 提供项目执行权、项目执行意图与项目任务集合的读写。
	projectExecutionStore
	// planningSessionStore 提供规划会话的读写；规划会话不进入任务执行记录。
	planningSessionStore
	// planningMessageStore 提供规划消息的追加与查询，序号在写入事务内分配。
	planningMessageStore
	// planningRevisionStore 提供规划方案版本的追加与查询，版本号在写入事务内分配。
	planningRevisionStore
	taskStore
	stepStore
	attemptStore
	sessionStore
	validationStore
	eventStore
	environmentVersionStore
	containerStore
	codeSaveStore
	codeFetchStore
	// taskWorkspaceInitStore 提供任务级工作区初始化记录的追加与查询。
	taskWorkspaceInitStore
	stepExecutionStore
	// validationFeedbackStore 提供验证失败反馈的追加与查询。
	validationFeedbackStore
	// workflowRunStore 提供任务级工作流执行记录的追加与推进。
	workflowRunStore
	// repairCycleStore 提供开发执行周期的登记与查询，是修复预算的持久化依据。
	repairCycleStore
}

// txStore 把事务上的各实体仓储组合成 storage.Tx。
type txStore struct {
	roleStore
	executionHostStore
	requirementStore
	// configStore 提供内置运行配置的读写；配置只有一行，不参与业务实体事务。
	configStore
	// projectStore 提供项目登记信息的读写；项目是任务必填的关联对象。
	projectStore
	// projectExecutionStore 提供项目执行权、项目执行意图与项目任务集合的读写。
	projectExecutionStore
	// planningSessionStore 提供规划会话的读写；规划会话不进入任务执行记录。
	planningSessionStore
	// planningMessageStore 提供规划消息的追加与查询，序号在写入事务内分配。
	planningMessageStore
	// planningRevisionStore 提供规划方案版本的追加与查询，版本号在写入事务内分配。
	planningRevisionStore
	taskStore
	stepStore
	attemptStore
	sessionStore
	validationStore
	eventStore
	environmentVersionStore
	containerStore
	codeSaveStore
	codeFetchStore
	// taskWorkspaceInitStore 提供任务级工作区初始化记录的追加与查询。
	taskWorkspaceInitStore
	stepExecutionStore
	// validationFeedbackStore 提供验证失败反馈的追加与查询。
	validationFeedbackStore
	// workflowRunStore 提供任务级工作流执行记录的追加与推进。
	workflowRunStore
	// repairCycleStore 提供开发执行周期的登记与查询，是修复预算的持久化依据。
	repairCycleStore
}

// newDBStore 构造连接池仓储。
func newDBStore(db *sql.DB) *dbStore {
	pool := sqlPool{db: db}
	return &dbStore{
		roleStore:               roleStore{q: pool},
		executionHostStore:      executionHostStore{q: pool},
		requirementStore:        requirementStore{q: pool},
		configStore:             configStore{q: pool},
		projectStore:            projectStore{q: pool},
		projectExecutionStore:   projectExecutionStore{q: pool},
		planningSessionStore:    planningSessionStore{q: pool},
		planningMessageStore:    planningMessageStore{q: pool},
		planningRevisionStore:   planningRevisionStore{q: pool},
		taskStore:               taskStore{q: pool},
		stepStore:               stepStore{q: pool},
		attemptStore:            attemptStore{q: pool},
		sessionStore:            sessionStore{q: pool},
		validationStore:         validationStore{q: pool},
		eventStore:              eventStore{q: pool},
		environmentVersionStore: environmentVersionStore{q: pool},
		containerStore:          containerStore{q: pool},
		codeSaveStore:           codeSaveStore{q: pool},
		codeFetchStore:          codeFetchStore{q: pool},
		taskWorkspaceInitStore:  taskWorkspaceInitStore{q: pool},
		stepExecutionStore:      stepExecutionStore{q: pool},
		validationFeedbackStore: validationFeedbackStore{q: pool},
		workflowRunStore:        workflowRunStore{q: pool},
		repairCycleStore:        repairCycleStore{q: pool},
	}
}

// newTxStore 构造事务仓储，全部实体共享同一个事务连接。
func newTxStore(tx *sql.Tx) *txStore {
	return &txStore{
		roleStore:               roleStore{q: tx},
		executionHostStore:      executionHostStore{q: tx},
		requirementStore:        requirementStore{q: tx},
		configStore:             configStore{q: tx},
		projectStore:            projectStore{q: tx},
		projectExecutionStore:   projectExecutionStore{q: tx},
		planningSessionStore:    planningSessionStore{q: tx},
		planningMessageStore:    planningMessageStore{q: tx},
		planningRevisionStore:   planningRevisionStore{q: tx},
		taskStore:               taskStore{q: tx},
		stepStore:               stepStore{q: tx},
		attemptStore:            attemptStore{q: tx},
		sessionStore:            sessionStore{q: tx},
		validationStore:         validationStore{q: tx},
		eventStore:              eventStore{q: tx},
		environmentVersionStore: environmentVersionStore{q: tx},
		containerStore:          containerStore{q: tx},
		codeSaveStore:           codeSaveStore{q: tx},
		codeFetchStore:          codeFetchStore{q: tx},
		taskWorkspaceInitStore:  taskWorkspaceInitStore{q: tx},
		stepExecutionStore:      stepExecutionStore{q: tx},
		validationFeedbackStore: validationFeedbackStore{q: tx},
		workflowRunStore:        workflowRunStore{q: tx},
		repairCycleStore:        repairCycleStore{q: tx},
	}
}

// 编译期确认组合结果满足接口约束。
var (
	_ storage.Tx    = (*dbStore)(nil)
	_ storage.Tx    = (*txStore)(nil)
	_ storage.Store = (*DB)(nil)
)

// sqlPool 为 *sql.DB 补充按需开启事务的能力。
type sqlPool struct {
	db *sql.DB
}

// ExecContext 执行语句。
func (p sqlPool) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return p.db.ExecContext(ctx, query, args...)
}

// QueryContext 执行查询。
func (p sqlPool) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return p.db.QueryContext(ctx, query, args...)
}

// QueryRowContext 执行单行查询。
func (p sqlPool) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return p.db.QueryRowContext(ctx, query, args...)
}

// runInTx 在独立事务内执行 fn，用于组合仓储的批量写入。
func (p sqlPool) runInTx(ctx context.Context, fn func(tx queryer) error) error {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return wrapError("开启事务", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return wrapError("提交事务", err)
	}
	committed = true
	return nil
}
