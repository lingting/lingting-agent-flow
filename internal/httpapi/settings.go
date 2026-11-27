package httpapi

// PathSettingsConfig 是基础运行配置只读查询路径。
//
// 它只提供数据库路径、监听地址、调度并发上限与 Session 根目录四项运行参数，
// 与 `/api/v1/system/info` 的构建信息语义不同，因此不合并成一个接口。
const PathSettingsConfig = APIPrefix + "/settings/config"
