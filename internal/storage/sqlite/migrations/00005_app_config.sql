-- 00005_app_config：运行配置内置到数据库。
--
-- 本脚本只新增内容，不修改 00001–00004 已执行过的定义。
--
-- 运行配置的唯一来源是这张表：服务启动时打开数据库、执行迁移，然后读取这里的一行配置，
-- 缺项用代码内置默认值补齐后写回。YAML 配置文件入口已在同一次改动中移除。
--
-- 结构约定：
--
--   * id 固定为 'default'，CHECK (id = 'default') 只表达「这张表只允许一行配置」这一
--     结构事实，不是枚举白名单：配置项集合在 config_json 内部，新增配置项不牵动 Schema。
--
--   * config_json 只受 json_valid 结构约束：配置项的取值合法性由 internal/config 的
--     Validate 在应用层判定，数据库不复制这套规则，也不为单个配置项建列。
--
--   * 数据库文件位置不在本表内：数据目录由 --data-dir / AGENTFLOW_HOME 决定，数据库路径
--     固定为该目录下的 agentflow.db。配置表本身存在于数据库里，因此无法再决定数据库位置。
--
-- 不新增外键、触发器、级联行为与历史数据回填。
--
-- +goose Up
CREATE TABLE app_config (
    id          TEXT    PRIMARY KEY NOT NULL CHECK (id = 'default'),
    config_json TEXT    NOT NULL CHECK (json_valid(config_json)),
    created_at  INTEGER NOT NULL CHECK (created_at > 0),
    updated_at  INTEGER NOT NULL CHECK (updated_at > 0)
);

