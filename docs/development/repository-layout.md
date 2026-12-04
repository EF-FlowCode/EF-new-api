# 仓库目录地图

本仓库由一个 Go 宿主、一个独立协议模块和一套前端组成。先按职责定位，避免把同一能力分散到新的通用目录。

## 源码

| 目录或入口 | 职责 |
| --- | --- |
| `main.go`、`deployment_runtime.go` | 应用初始化与进程生命周期，同属主程序；不能只编译 `main.go` |
| `cmd/` | 插件、日志迁移、余额返还等独立命令 |
| `router/`、`middleware/` | 路由注册、鉴权、请求上下文与公共 HTTP 边界 |
| `controller/` | HTTP 参数、权限与响应；共享业务写入通过已有模型/服务入口完成 |
| `service/` | 宿主业务流程、外部服务与跨模块协调 |
| `model/` | 数据模型、数据库操作、事务及相关缓存一致性 |
| `relay/` | 渠道适配、上游请求及宿主流式处理 |
| `relaykit/` | 独立 Go 模块，承载协议 DTO、转换与流状态机 |
| `dto/`、`types/` | 宿主请求/响应及共享类型；`dto` 中的 RelayKit alias 是兼容边界 |
| `setting/`、`constant/` | 设置、配置快照与常量 |
| `common/` | 既有宿主公共基础能力；新增业务规则应放回所属业务域 |
| `internal/`、`pkg/` | 已拆分的内部能力与专项包；现有 `pkg` 部分依赖宿主，不承诺独立复用 |
| `oauth/`、`plugins/`、`i18n/`、`logger/` | 登录提供方、内置插件资源、后端翻译与日志 |
| `web/src/features/` | 按业务划分的前端功能 |
| `web/src/components/`、`hooks/`、`lib/`、`stores/` | 共享组件、Hook、基础函数和状态 |
| `web/src/routes/` | 页面路由，复用 feature 实现 |
| `electron/` | 桌面客户端包装 |

Go 包目录变化会改变 import；`web/dist` 被主程序嵌入，`relaykit` 通过本地 replace 引用。具体边界见[架构约束](architecture.md)。`web/default/public/logo.png` 是 README 图片兼容路径，不是第二套前端。

## 开发、检查与文档

- 日常入口：根目录 `menu.ps1`，以及 `scripts/dev.ps1`、`local.ps1`、`release.ps1`、`docker-check.sh`。内部实现按职责收纳，见[脚本导航](../../scripts/README.md)。
- `Dockerfile`、`docker-compose*.yml`、`go.mod`、`README*` 和许可证保留在根目录，作为工具和使用者的稳定入口。
- [docs 导航](../README.md) 收录公开使用与开发文档。
- `bin/migration_v0.2-v0.3.sql`、`bin/migration_v0.3-v0.4.sql` 和 `bin/time_test.sh` 是历史工具，不作为当前迁移、检查或发布入口。
- Go 测试与所属包同目录；前端单元测试与功能相邻，真实组件夹具放在 `web/tests/`；跨组件发布验收放在 `scripts/checks/`。

## 本地产物

| 目录 | 约定 |
| --- | --- |
| `.cache/` | 新增可再生成的临时脚本、报告及缓存优先写入任务子目录 |
| `.codegraph/` | CodeGraph 索引，不当作业务源码搜索 |
| `.playwright-cli/` | 浏览器自动化产生的本地运行记录 |
| `web/node_modules/`、`web/dist/`、`electron/node_modules/`、`electron/dist/` | 依赖及生成物，不手工维护 |
| `.releases/` | 发布身份、冻结基线、克隆验收及恢复证据；不是普通缓存，按发布合同保留 |
| `.ai-governance/` | 本地治理、授权方案及活动记录，不提交到仓库 |
| `build/`、`output/` | 既有工具的产物落点；保留已有引用，新临时任务优先使用 `.cache/<任务>/` |

编辑器中可折叠或隐藏这些本地目录，搜索使用 Git 跟踪范围或遵守 ignore 的 `rg`。隐藏仅影响视图，不删除文件，也不改变发布证据的保留要求。编译和验证仍统一在 Docker/Linux 命名卷内完成，见[本地开发](local-development.md)。
