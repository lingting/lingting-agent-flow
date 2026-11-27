package httpapi

import (
	"context"
	"fmt"

	"github.com/lingting/agentflow/internal/app"
	"github.com/lingting/agentflow/internal/domain"
	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// PathRole 是单个角色路径。
const PathRole = PathRoles + "/" + matchRoleID

// List 处理角色集合的类型化只读查询。
//
// @api GET PathRoles
//
// 已禁用角色保留在结果中并如实返回 enabled=false，便于诊断；创建任务时的角色选择器
// 必须据此排除它们。
func (h *RoleHandler) List(ctx context.Context) (apikit.Success[RoleListResponse], error) {
	roles, err := h.roles.List(ctx)
	if err != nil {
		return apikit.Success[RoleListResponse]{}, err
	}
	records := make([]RoleResponse, 0, len(roles))
	for _, role := range roles {
		records = append(records, roleResponse(role))
	}
	return apikit.NewSuccess(RoleListResponse{Records: records, Total: len(records)}), nil
}

// Detail 处理单个角色的完整配置查询。
//
// @api GET PathRole
//
// 工具策略无法换算成实际工具时按内部错误报告：既不能返回一个"没有工具限制"的响应，
// 也不能把服务端配置异常伪装成请求参数错误。
func (h *RoleHandler) Detail(
	ctx context.Context,
	roleID apikit.Path[string],
) (apikit.Success[RoleDetailResponse], error) {
	role, err := h.roles.Get(ctx, roleID.Value())
	if err != nil {
		return apikit.Success[RoleDetailResponse]{}, err
	}
	return roleDetail(role)
}

// Update 处理角色可编辑字段的更新。
//
// @api PUT PathRole
//
// 响应返回重新读取的真实保存结果，调用方据此刷新展示，不需要自行推测保存后的状态。
func (h *RoleHandler) Update(
	ctx context.Context,
	roleID apikit.Path[string],
	body apikit.Body[UpdateRoleRequest],
) (apikit.Success[RoleDetailResponse], error) {
	request := body.Value()
	policy, err := updateToolsPolicyOf(request.ToolsPolicy)
	if err != nil {
		return apikit.Success[RoleDetailResponse]{}, err
	}
	role, err := h.roles.Update(ctx, roleID.Value(), app.RoleUpdate{
		SystemPrompt: request.SystemPrompt,
		Model:        request.Model,
		Enabled:      request.Enabled,
		ToolsPolicy:  policy,
	})
	if err != nil {
		return apikit.Success[RoleDetailResponse]{}, err
	}
	return roleDetail(role)
}

// roleDetail 把领域角色转换为对外响应。
func roleDetail(role domain.Role) (apikit.Success[RoleDetailResponse], error) {
	response, err := roleDetailResponse(role)
	if err != nil {
		return apikit.Success[RoleDetailResponse]{}, roleToolPolicyError(role, err)
	}
	return apikit.NewSuccess(response), nil
}

// roleToolPolicyError 把工具策略无法换算的错误包装为不可分类错误。
//
// 它描述的是服务端保存的配置本身不可用，不是调用方的参数问题：不能用 %w 保留
// domain.ErrInvalidValue，否则错误映射表会把它归为 400 参数错误。完整原因随错误文本
// 记入适配层的日志。
func roleToolPolicyError(role domain.Role, err error) error {
	return fmt.Errorf("角色 %s 的工具策略无法计算: %s", role.ID.String(), err.Error())
}

// Availability 报告角色接口的依赖可用性。
//
// 依赖缺失时该路径上任何方法都先返回 503，且文案由 Handler 自己给出。
func (h *RoleHandler) Availability() apikit.Availability {
	return apikit.Availability{
		Available: h.roles != nil,
		Message:   "角色服务未初始化",
	}
}
