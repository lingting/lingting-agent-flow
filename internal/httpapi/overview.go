package httpapi

import (
	"github.com/lingting/agentflow/internal/app"
)

// PathOverview 是概览汇总接口的公共前缀。
const PathOverview = APIPrefix + "/overview"

// 概览汇总的子资源路径段。
//
// 每类实体一个独立接口：概览页按实体分别加载，某一类失败时其他类仍然显示真实结论，
// 不会因为一个请求失败就让整页变成"未知"。
const (
	overviewRequirementsSegment = "requirements"
	overviewProjectsSegment     = "projects"
	overviewTasksSegment        = "tasks"
	overviewHostsSegment        = "hosts"
)

// 概览汇总的完整接口路径。
//
// 四条路径各自独立注册：概览页按实体分别加载，某一类失败时其他类仍然显示真实结论。
const (
	// PathOverviewRequirements 是需求状态计数路径。
	PathOverviewRequirements = PathOverview + "/" + overviewRequirementsSegment
	// PathOverviewProjects 是项目配置维度计数路径。
	PathOverviewProjects = PathOverview + "/" + overviewProjectsSegment
	// PathOverviewTasks 是任务状态计数路径。
	PathOverviewTasks = PathOverview + "/" + overviewTasksSegment
	// PathOverviewHosts 是执行节点校验状态计数路径。
	PathOverviewHosts = PathOverview + "/" + overviewHostsSegment
)

// OverviewStatusCountsResponse 是按状态分组的计数响应。
//
// `counts` 的键是服务端持久化的状态原值：未知取值原样返回。缺失的键不是"该状态为 0
// 但状态未知"，而是"这个状态确实没有记录"——前端展示固定状态清单时应自行补 0，
// 同时把响应里多出来的未知状态单独展示，不得丢弃。
type OverviewStatusCountsResponse struct {
	// Total 是参与统计的记录总数。
	Total int `json:"total"`
	// Counts 是状态到未删除记录条数的映射。
	Counts map[string]int `json:"counts"`
}

// OverviewProjectCountsResponse 是项目配置维度的计数响应。
//
// 三个数字都是已登记的配置事实：设置了默认执行节点的项目仍可能指向已删除的节点，
// 配置了缓存类型的项目也可能从未挂载过缓存卷。
type OverviewProjectCountsResponse struct {
	// Total 是未删除的项目总数。
	Total int `json:"total"`
	// WithDefaultHost 是设置了默认执行节点的项目数量。
	WithDefaultHost int `json:"with_default_host"`
	// WithCaches 是配置了至少一种缓存类型的项目数量。
	WithCaches int `json:"with_caches"`
}

// statusCountsResponse 把应用层计数转换为对外表示。
//
// 没有任何记录时 `counts` 输出空对象而不是 null，调用方无需区分两种空形态。
func statusCountsResponse(counts app.OverviewStatusCounts) OverviewStatusCountsResponse {
	response := make(map[string]int, len(counts.Counts))
	for status, count := range counts.Counts {
		response[status] = count
	}
	return OverviewStatusCountsResponse{Total: counts.Total, Counts: response}
}
