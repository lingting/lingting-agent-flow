package httpapi

import (
	"context"

	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// List 处理角色集合的类型化只读查询。
//
// @api GET PathRoles
//
// 已禁用角色保留在结果中并如实返回 enabled=false，便于诊断；创建任务时的角色选择器
// 必须据此排除它们。
func (h *RoleHandler) List(ctx context.Context) (apikit.Status[RoleListResponse], error) {
	roles, err := h.roles.List(ctx)
	if err != nil {
		return apikit.Status[RoleListResponse]{}, err
	}
	records := make([]RoleResponse, 0, len(roles))
	for _, role := range roles {
		records = append(records, roleResponse(role))
	}
	return apikit.OK(RoleListResponse{Records: records, Total: len(records)}), nil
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
