package httpapi

import (
	"context"

	"github.com/lingting/agentflow/internal/app"
	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// 执行节点写路径。
const (
	// PathHost 是单个执行节点路径。
	PathHost = PathHosts + "/" + matchHostID
	// PathHostValidate 是执行节点重新校验路径。
	PathHostValidate = PathHost + "/" + hostValidateSegment
)

// HostHandler 提供执行节点管理的类型化接口。
//
// 它只做协议转换：状态取值、凭据隔离与"能否用于远程任务"的判定全部由
// app.ExecutionHostService 与 domain 决定。
type HostHandler struct {
	// hosts 为空时这些路径任何方法都先返回 503。
	hosts *app.ExecutionHostService
}

// List 处理执行节点集合查询。
//
// @api GET PathHosts
func (h *HostHandler) List(ctx context.Context) (apikit.Success[HostListResponse], error) {
	hosts, err := h.hosts.List(ctx)
	if err != nil {
		return apikit.Success[HostListResponse]{}, err
	}
	records := make([]HostResponse, 0, len(hosts))
	for _, host := range hosts {
		records = append(records, hostResponse(host))
	}
	return apikit.NewSuccess(HostListResponse{Records: records, Total: len(records)}), nil
}

// Create 处理执行节点创建。
//
// @api POST PathHosts
//
// 创建成功返回 201 与真实初始状态（checking），不等待后台校验完成。
func (h *HostHandler) Create(
	ctx context.Context,
	body apikit.Body[CreateHostRequest],
) (apikit.Created[HostResponse], error) {
	request, err := body.Value().toAppRequest()
	if err != nil {
		return apikit.Created[HostResponse]{}, err
	}
	host, err := h.hosts.Create(ctx, request)
	if err != nil {
		return apikit.Created[HostResponse]{}, err
	}
	return apikit.NewCreated(hostResponse(host)), nil
}

// Detail 处理单个执行节点查询。
//
// @api GET PathHost
func (h *HostHandler) Detail(
	ctx context.Context,
	hostID apikit.Path[string],
) (apikit.Success[HostResponse], error) {
	host, err := h.hosts.Get(ctx, hostID.Value())
	if err != nil {
		return apikit.Success[HostResponse]{}, err
	}
	return apikit.NewSuccess(hostResponse(host)), nil
}

// Update 处理执行节点整体更新（PUT）。
//
// @api PUT PathHost
func (h *HostHandler) Update(
	ctx context.Context,
	hostID apikit.Path[string],
	body apikit.Body[UpdateHostRequest],
) (apikit.Success[HostResponse], error) {
	return h.update(ctx, hostID, body)
}

// Patch 处理执行节点部分更新（PATCH）。
//
// @api PATCH PathHost
//
// 两个方法共用同一套语义：字段为 nil 表示不修改该项，避免把"未指定"与"设置为零值"
// 混为一谈；生成器要求一个方法只对应一条路由，因此拆成两个入口而不是在处理器里判方法。
func (h *HostHandler) Patch(
	ctx context.Context,
	hostID apikit.Path[string],
	body apikit.Body[UpdateHostRequest],
) (apikit.Success[HostResponse], error) {
	return h.update(ctx, hostID, body)
}

// update 是 PUT 与 PATCH 的共同实现。
func (h *HostHandler) update(
	ctx context.Context,
	hostID apikit.Path[string],
	body apikit.Body[UpdateHostRequest],
) (apikit.Success[HostResponse], error) {
	request, err := body.Value().toAppRequest(hostID.Value())
	if err != nil {
		return apikit.Success[HostResponse]{}, err
	}
	host, err := h.hosts.Update(ctx, request)
	if err != nil {
		return apikit.Success[HostResponse]{}, err
	}
	return apikit.NewSuccess(hostResponse(host)), nil
}

// Delete 处理执行节点逻辑删除。
//
// @api DELETE PathHost
//
// 删除是逻辑删除；成功时返回 204，不返回响应体。
func (h *HostHandler) Delete(
	ctx context.Context,
	hostID apikit.Path[string],
) (apikit.NoContent, error) {
	if _, err := h.hosts.Remove(ctx, hostID.Value()); err != nil {
		return apikit.NoContent{}, err
	}
	return apikit.NoContent{}, nil
}

// Validate 处理执行节点重新校验。
//
// @api POST PathHostValidate
//
// 请求立即返回当前配置与 checking 状态（202），校验在后台服务中异步执行。
func (h *HostHandler) Validate(
	ctx context.Context,
	hostID apikit.Path[string],
) (apikit.Accepted[HostResponse], error) {
	host, err := h.hosts.Revalidate(ctx, hostID.Value())
	if err != nil {
		return apikit.Accepted[HostResponse]{}, err
	}
	return apikit.NewAccepted(hostResponse(host)), nil
}

// Availability 报告执行节点接口的依赖可用性。
func (h *HostHandler) Availability() apikit.Availability {
	return apikit.Availability{
		Available: h.hosts != nil,
		Message:   "执行节点服务未初始化",
	}
}
