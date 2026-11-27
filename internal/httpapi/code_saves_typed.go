package httpapi

import (
	"context"

	"github.com/lingting/agentflow/internal/app"
	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// PathTaskCodeSaves 是任务下代码保存记录的集合路径。
const PathTaskCodeSaves = PathTask + "/" + codeSavesSegment

// CodeSaveHandler 提供代码保存记录的只读列表查询。
//
// 它只依赖存储：不建立 SSH / Docker 连接、不核验或处置容器、不执行 Git 命令。
type CodeSaveHandler struct {
	// queries 为空时该路径任何方法都先返回 503。
	queries *app.CodeSaveQueryService
}

// List 处理任务下代码保存记录的列表查询。
//
// @api GET PathTaskCodeSaves
func (h *CodeSaveHandler) List(
	ctx context.Context,
	taskID apikit.Path[string],
) (apikit.Success[CodeSaveRecordListResponse], error) {
	records, err := h.queries.ListByTask(ctx, taskID.Value())
	if err != nil {
		return apikit.Success[CodeSaveRecordListResponse]{}, err
	}
	return apikit.NewSuccess(codeSaveRecordListResponse(records)), nil
}

// Availability 报告代码保存记录列表接口的依赖可用性。
func (h *CodeSaveHandler) Availability() apikit.Availability {
	return apikit.Availability{
		Available: h.queries != nil,
		Message:   "代码保存记录查询服务未初始化",
	}
}
