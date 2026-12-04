# 脚本导航

从仓库根目录调用下列入口。内部实现已经按职责分类；日常使用无需记住内部文件位置。

| 任务 | 稳定入口 |
| --- | --- |
| 交互菜单 | `menu.ps1` |
| 开发环境 | `scripts/dev.ps1` |
| 本地状态、停止、手动镜像构建 | `scripts/local.ps1 status/stop/build` |
| 发布计划、验收与发布 | `scripts/release.ps1` |
| 源码同步、局部测试、格式化 | `scripts/docker-check.sh` |
| Make 使用说明 | `make` 或 `make help` |

`make start-backend` 和 `make dev-api` 委托 `dev.ps1 -BackendOnly -NoBuild`，使用现有开发镜像；需要构建时显式使用 `dev.ps1 -BackendOnly`。`make build` 委托 `local.ps1 build`。旧 `build-frontend`、`dev-web` 目标已弃用并明确报错，不再直接运行宿主 Go/Bun。

## 内部目录

| 目录 | 内容与边界 |
| --- | --- |
| `dev/` | 菜单动作、版本解析等开发辅助实现 |
| `release/` | 发布编排、baseline、远端控制、滚动切换、备份与静态资源；相关 Python 模块和远端共址资源保留同层 |
| `checks/release/` | 发布单元测试、计费检查、控制器演练（蓝绿共存、7 场景停机、网关）及统一验收调度 |
| `checks/ui/` | 浏览器、组件、任务协议和定价验收，及验收使用的 PAT 权限清单 |
| `checks/fixtures/` | 模拟供应商，不连接真实收费服务 |
| `images/` | 备份客户端和浏览器工具镜像配方及配套仓库配置 |

Python 命令行发布入口为 `python3 scripts/release/release.py`。其内部导入及远端上传集合由发布实现统一管理，不应从临时目录复制部分文件单独运行。

## 验证与路径变更

所有编译、测试、lint 和格式化通过 Docker/Linux 命名卷执行。`docker-check.sh sync` 仅同步源码；`go-test <包> -run <筛选>` 用于定向测试；`web`、`go`、无参数入口及 `release-tests` 会扩大检查范围，按[本地开发合同](../docs/development/local-development.md)先明确成本与授权。

发布文件的真实相对路径参与指纹。移动文件时必须同步根定位、Python 导入、资源读取、远端上传清单、验收调度和 `release_core.py` 的领域分类；不能把旧验收记录当成新布局的发布凭证。旧文件位置见2026-11 路径迁移表。

发布与数据恢复操作仍需通过发布门禁。目录整理不改变它们的授权或数据保留要求。
