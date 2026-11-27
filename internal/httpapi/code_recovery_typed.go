package httpapi

import (
	"context"

	"github.com/lingting/agentflow/internal/app"
	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// 代码保存恢复路径。
const (
	// PathCodeSaveVerify 是代码保存核验路径。
	PathCodeSaveVerify = PathTaskCodeSaves + "/" + matchRecordID + "/" + codeSaveVerifySegment
	// PathTaskResumeEligibility 是任务续跑资格路径。
	PathTaskResumeEligibility = PathTask + "/" + resumeEligibilitySegment
)

// CodeSaveVerifyHandler 提供代码保存的只读核验接口。
type CodeSaveVerifyHandler struct {
	// containers 为空时该路径任何方法都先返回 503。
	containers *app.ContainerService
}

// Verify 处理一次只读核验。
//
// @api POST PathCodeSaveVerify
//
// 该入口与 CLI 的 `agentflow code verify` 语义完全一致：只读核验、幂等、不改状态机。
// 它不提交、不推送、不合并，也不删除或接管容器。
func (h *CodeSaveVerifyHandler) Verify(
	ctx context.Context,
	taskID apikit.Path[string],
	recordID apikit.Path[string],
	body apikit.OptionalBody[CodeSaveVerifyRequest],
) (apikit.Success[CodeSaveVerifyResponse], error) {
	request := body.Value()
	result, err := h.containers.VerifyCodeSave(ctx, app.CodeSaveVerifyRequest{
		RecordID:    recordID.Value(),
		ContainerID: request.ContainerID,
		WorkDir:     request.WorkDir,
	})
	if err != nil {
		return apikit.Success[CodeSaveVerifyResponse]{}, err
	}
	return apikit.NewSuccess(codeSaveVerifyResponse(result)), nil
}

// Availability 报告代码保存核验接口的依赖可用性。
func (h *CodeSaveVerifyHandler) Availability() apikit.Availability {
	return apikit.Availability{
		Available: h.containers != nil,
		Message:   "代码保存核验服务未初始化",
	}
}

// ResumeEligibilityHandler 提供任务续跑资格的只读查询。
type ResumeEligibilityHandler struct {
	// eligibility 为空时该路径任何方法都先返回 503。
	eligibility *app.ResumeEligibilityService
}

// Get 处理任务续跑资格查询。
//
// @api GET PathTaskResumeEligibility
func (h *ResumeEligibilityHandler) Get(
	ctx context.Context,
	taskID apikit.Path[string],
) (apikit.Success[ResumeEligibilityResponse], error) {
	result, err := h.eligibility.Get(ctx, taskID.Value())
	if err != nil {
		return apikit.Success[ResumeEligibilityResponse]{}, err
	}
	return apikit.NewSuccess(resumeEligibilityResponse(result)), nil
}

// Availability 报告续跑资格接口的依赖可用性。
func (h *ResumeEligibilityHandler) Availability() apikit.Availability {
	return apikit.Availability{
		Available: h.eligibility != nil,
		Message:   "续跑资格服务未初始化",
	}
}
