package httpapi

// API 路径参数名。
//
// 路由模式中的 {name} 与 Handler 的 Path 参数共用同一组常量，避免两处拼写漂移：
// 参数名写错会让生成期校验失败，而不是在运行期静默取到空值。
const (
	paramTaskID        = "taskID"
	paramStepID        = "stepID"
	paramAttemptID     = "attemptID"
	paramProjectID     = "projectID"
	paramHostID        = "hostID"
	paramRoleID        = "roleID"
	paramContainerID   = "containerID"
	paramRecordID      = "recordID"
	paramSessionID     = "sessionID"
	paramRequirementID = "requirementID"
	paramRunID         = "runID"
	paramEnvType       = "environmentType"
	paramEnvName       = "environmentName"
	paramEnvVersion    = "versionNumber"
)

// 路由模式中的动态路径段。
//
// 类型化 Handler 的路径常量按 "前缀 + 动态段" 组合，动态段的拼写只在这里定义一次。
const (
	matchTaskID        = "{" + paramTaskID + "}"
	matchStepID        = "{" + paramStepID + "}"
	matchAttemptID     = "{" + paramAttemptID + "}"
	matchProjectID     = "{" + paramProjectID + "}"
	matchHostID        = "{" + paramHostID + "}"
	matchRoleID        = "{" + paramRoleID + "}"
	matchContainerID   = "{" + paramContainerID + "}"
	matchRecordID      = "{" + paramRecordID + "}"
	matchSessionID     = "{" + paramSessionID + "}"
	matchRequirementID = "{" + paramRequirementID + "}"
	matchRunID         = "{" + paramRunID + "}"
	matchEnvType       = "{" + paramEnvType + "}"
	matchEnvName       = "{" + paramEnvName + "}"
	matchEnvVersion    = "{" + paramEnvVersion + "}"
)
