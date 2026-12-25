# 渠道额外设置说明

DoubaoVideo 渠道可在「连接与模型」手动获取上游模型。上游须支持 `GET /v1/models`，选择模型后保存渠道才会生效。此入口不会启用自动同步。

> 定位：现行使用与配置指南。带日期的部署或验证段落保留为当时记录；分类入口见[文档导航](../README.md)。

渠道模型包含两个不同的 JSON 字段，不能混用：

- `setting`：请求转发与网络行为，对应 `relaykit/dto.ChannelSettings`。
- `settings`：渠道类型能力、上游模型同步和 Custom 路由，对应 `dto.ChannelOtherSettings`。

后台渠道表单会负责读写这些字段。直接调用 API 时，字段值都是 JSON 字符串。

Jev / TypeSafe 可通过 [SystemOne 独立中间件](systemone-proxy.md) 接入普通 OpenAI 渠道，沿用本文现有字段，不新增 `systemone` 设置键。

## Sub2API 专用渠道（类型 59）

在 Docker 版后台新建渠道，选择 Sub2API，填写站点根地址（不含 `/v1`）、调用密钥、分组和模型。自建与第三方站点均需支持标准接口。默认原生转发 Chat Completions、Responses、Claude Messages，用 `/v1/models` 拉取模型。保存后从渠道行菜单进入 Sub2API，按需调整协议。Gemini 文本生成（流式与非流式）和 Responses Compact 默认关闭。压缩沿用现有 `-openai-compact` 定价，启用前核对价格。模型、分组倍率与原子结算规则保持不变。

### 单条试点与恢复

1. 先选择确实接入 Sub2API 的低流量 OpenAI、Anthropic 或高级自定义渠道。通过渠道行菜单打开预览，核对站点、模型和拟保留的接口。静态预览不请求上游。仅开放列出的路径。仍需图像、嵌入、音频或其他接口的渠道应继续使用旧类型。
2. 检查路由和转换。非标准路径、特殊鉴权、按模型分流、失败后自动回落、请求头或参数覆盖等无法等价保留时会拒绝切换。预览显示冲突字段，修正后重新预览。新建渠道默认只用原生协议，已有转换需逐项确认。
3. 每个拟启用的接口选择一个已有模型，主动点击「渠道测试」。测试会向上游发出请求，可能产生费用。结果仅供当前操作人使用，15 分钟内有效。切换测试模型时会留在弹窗内，只需重测该接口。其他接口仍在有效期内的测试结果会保留。改变拟保存的路由后需要重新测试所有启用的接口。所有项目通过后再次确认保存。多密钥渠道保留原轮换设置，一次测试不代表所有密钥均可用。
4. 核对原 ID、模型、分组、调用统计、流式输出、用量和扣费。从同一菜单查看最近一次切换的操作人、时间和旧路由，选择「恢复」并确认。恢复仅回写原类型和路由，保留该段时间的用量。后续配置发生变化时阻止覆盖。试点验收前不提供批量切换。

管理员接口为 `POST /api/channel/:id/sub2api`，带范围令牌需要 `channel:sensitive_write`。请求体 `action` 可取 `preview`、`test`、`apply`、`restore`。预览返回配置版本，测试返回按协议签发的证明，保存时需提交证明、已同意的转换和二次确认。恢复需指定预览中的快照编号。普通编辑接口不能替代类型迁移。

### 余额查询

单密钥渠道使用调用密钥请求 `GET /v1/usage`。优先读取 `remaining`，缺失时读取 `balance`。订阅没有日、周、月限额时显示无限制。密钥无效、响应缺少金额或查询失败时保留上次金额及更新时间并标记失败，继续转发。仅批量刷新确认有限余额小于等于零时才按渠道自动禁用设置处理。多密钥渠道跳过查询。

## 流式请求选项

在「渠道」中新增或编辑渠道，可在顶部快捷选项或「请求与响应」页签独立设置以下两个开关。两处取值同步，默认均关闭，保存后仅对该渠道生效。

- **空流失败免扣费**（`setting.no_charge_empty_failure`）。针对未产生输出便失败的流。已交付部分内容的中断不在此范围内。
- **严格校验流结束事件**（`setting.strict_stream_terminal`）。当协议要求的结束事件缺失时，向客户端返回流式错误。建议先确认上游发送标准结束事件，避免将兼容接口的省略行为判为中断。

排查模型表现时，可在仪表盘的模型健康面板、分组监控的模型表格及模型广场详情的分组性能表中对照可用率、完整成功率、交付后中断率和客户端取消率。缺少样本或旧后端未返回新指标时显示「—」。详细口径见[性能指标](../development/performance-metrics.md)。

使用日志中的「时间」表示发生时刻，「耗时」表示本次请求的持续时间。俄语和越南语界面也分别使用不同列名。

## 已有多 Key 渠道的选择策略

编辑已有多 Key 渠道时，可直接选择随机或轮询策略。保存使用顶层 `multi_key_mode`
（`random` / `polling`），无需解锁或重填密钥；单 Key 渠道不发送此字段。
此操作保留渠道原有的 Key 状态、禁用记录和轮询游标，不上传整个 `channel_info` 覆盖运行状态。

## HTTP 连接配置

上游响应头等待默认最多 1800 秒，收到响应头后的响应体与流式生成不受该计时器限制。
配置优先读取 `RELAY_RESPONSE_HEADER_TIMEOUT`；未设置新变量时兼容旧 `RESPONSE_HEADER_TIMEOUT`。
显式 `0` 或负数表示关闭，非法值回落 1800，正值转换为时长前做上限钳制，避免整数溢出。
更改环境变量需要重启对应应用进程后生效。开启跳过 TLS 验证时，各 HTTP 传输对象使用独立配置副本。

## `setting`

| 键 | 类型与默认值 | 行为 |
| --- | --- | --- |
| `force_format` | `boolean`, `false` | 强制按 OpenAI 兼容格式处理。 |
| `thinking_to_content` | `boolean`, `false` | 将 `reasoning_content` 以 `<think>` 内容返回。 |
| `proxy` | `string` | 上游代理，支持 `http`、`https`、`socks5`、`socks5h`；地址不能包含 path、query 或 fragment。 |
| `pass_through_body_enabled` | `boolean`, `false` | 保留请求体中默认会被安全过滤的字段。启用前应评估额外计费和隐私风险。 |
| `system_prompt` | `string` | 渠道级系统提示词。 |
| `system_prompt_override` | `boolean`, `false` | 以渠道系统提示词覆盖而不是追加。 |
| `http_protocol` | `auto` / `http1`, 默认 `auto` | 自动协商 HTTP/1.1、HTTP/2，或强制 HTTP/1.1。 |
| `http2_connection_shards` | `0` 到 `8`, 默认 `0` | `0` 或未设置等价于单连接池；显式分片数为 `1` 到 `8`。`http1` 下不得大于 `1`。 |

## `settings`

| 键 | 用途 |
| --- | --- |
| `azure_responses_version` | 覆盖 Azure Responses API version。 |
| `vertex_key_type` | Vertex 凭据类型：`json` 或 `api_key`。 |
| `vertex_project_id` | 仅 `vertex_key_type=api_key` 时使用的 GCP 项目 ID，可选。不填时请求走 express-mode 地址（路径不含项目与区域）；填写后请求带 `/projects/<id>/locations/<区域>`，区域取渠道“部署区域”配置。JSON 模式仍从 service account 解析项目。 |
| `aws_key_type` | AWS 凭据类型：`ak_sk` 或 `api_key`。 |
| `aws_api_type` | AWS 接口：`invoke_model`（默认，留空同此）或 `mantle`。`mantle` 走 Bedrock Mantle 原生 Messages API（`https://bedrock-mantle.<区域>.api.aws/anthropic/v1/messages`，自定义 Base URL 须为 HTTPS），密钥写成“API Key 与区域”两段时发 `x-api-key`，写成“AccessKey、SecretAccessKey、区域”三段时用 SigV4 签名（分隔符同 InvokeModel）；只支持 Claude 模型，不做 InvokeModel 的跨区域前缀，Nova 请继续用 `invoke_model`。 |
| `openrouter_enterprise` | 启用 OpenRouter Enterprise 行为。 |
| `claude_beta_query` | Claude 请求强制追加 `?beta=true`。 |
| `allow_service_tier` | 允许透传 `service_tier`。 |
| `allow_inference_geo` | 允许 Claude 透传 `inference_geo`。 |
| `allow_speed` | 允许 Claude 透传 `speed`。 |
| `allow_safety_identifier` | 允许透传 `safety_identifier`。 |
| `disable_store` | 禁止透传 `store`。 |
| `allow_include_obfuscation` | 允许透传 `stream_options.include_obfuscation`。 |
| `ratio_sync_access_token` | 上游价格同步接口的访问令牌。 |
| `ratio_sync_user_id` | 价格同步请求的 `New-Api-User`。 |
| `upstream_model_update_check_enabled` | 启用上游模型变更检测。 |
| `upstream_model_update_auto_sync_enabled` | 旧配置兼容字段。即使原值为 true，检测任务也只记录待确认项。 |
| `upstream_model_update_ignored_models` | 忽略的上游模型列表。 |
| `advanced_custom` | Custom 渠道的转发、协议转换、模型列表与余额路由。 |

以下字段由系统维护，不应由普通保存请求手工伪造：`upstream_model_update_last_check_time`、`upstream_model_update_last_detected_models`、`upstream_model_update_last_removed_models`。

### 上游模型变更审批

检测发现新型号后，先配置模型定价和渠道分组。自用模式的兜底倍率不能替代显式定价。上游列表缺少原有型号时记录待移除项并沿用变更通知，现有路由继续可用。手动勾选、核对名单并确认后，系统只调整所选渠道的绑定和路由能力，不改其他渠道、价格或分组。解除最后一个绑定后，该渠道不再提供模型路由。

单渠道请求 `POST /api/channel/upstream_updates/apply` 需提交 `confirmed: true` 和选中的型号。批量请求 `POST /api/channel/upstream_updates/apply_all` 先以空对象读取预览，核对渠道、分组、待增删型号和阻塞项，再携带 `preview_hash` 与 `confirmed: true` 提交。清单过期时重新预览。批量操作按渠道独立提交，存在待新增型号定价缺失或分组无效的渠道整条跳过，不会单独移除该渠道的旧型号。操作记录包含渠道 ID 和增删型号，不记录密钥。

编辑已有渠道并变更类型时，保存前还需核对目标类型、模型和分组。原有敏感写入授权保持不变。

### 模型资料同步

模型管理中的同步向导先调用 `GET /api/models/sync_upstream/preview`，展示已启用但缺少资料的型号和现有资料的字段差异。仅默认勾选说明、图标、标签和供应商的空字段。上游空文本不清除本地值，匹配规则和状态须手动勾选，关闭官方同步的记录不参与。可按字段跨页选择并复核新旧值。

确认后向 `POST /api/models/sync_upstream` 发送同一语言、预览返回的 `preview_hash`、`confirmed: true` 和按模型分组的 `overwrite` 字段清单。只创建预览中已启用型号缺失的资料，不新增渠道路由。预览失效时重新核对。模型资料和对应的变更历史在同一事务内写入。

同步支持的接口信息时，只接受路径和请求方法与本地内置定义一致的声明。默认仅勾选空值，不会用未知上游地址替换站点接口。资料变更可在「变更历史」中[预览并恢复](model-pricing.md#变更历史和选择性恢复)。

### 请求入口能力

选择渠道时会先按请求入口过滤，只保留能处理该入口的渠道，避免请求分到转换不了的渠道后直接失败（转换失败不重试）：

- 普通渠道：按渠道类型自动推导（`constant/channel_endpoint_capability.go`）。例如 Anthropic、AWS 只接 Chat Completions 和 Messages，不接 Responses；Gemini、Vertex 不接 Responses；Codex 只接 Responses（命中全局 Chat→Responses 策略时也接 Chat 和 Messages）。表里没有的类型（OpenAI 等）接受所有入口。
- Custom（8）且配置了转发路由：按 `advanced_custom.advanced_routes` 匹配；没有转发路由时接受所有入口。
- vLLM（62）、SGLang（63）：按内置路由预设。
- OpenAI（1）、Anthropic（14）渠道的 Chat Completions、Responses、Messages 三个入口由渠道列表里的「上游协议」决定，每个入口三选一：原生、转 Chat（Anthropic 的 Chat 入口为转 Messages）、不接。没确认上游协议的渠道仍按渠道类型处理这三个入口。

自动推导只覆盖 Chat Completions、Responses、Responses Compact、Messages、Gemini、Rerank、图片生成和 Embeddings；音频、视频、实时等其他入口不过滤。

渠道级的手动端点白名单 `supported_endpoint_types` 已删除：库里残留的这个键会被忽略，不再限制路由；在编辑页保存渠道时会顺手去掉。要让普通渠道不接某个入口，OpenAI / Anthropic 渠道用「上游协议」设为不接，其余场景改用 Custom（8）渠道的转发路由。

## Custom 路由

`advanced_custom.advanced_routes` 至少包含一条路由。每条路由支持：

- `incoming_path`：必须以 `/` 开头，支持 Gemini `{model}` 模板。
- `upstream_path`：以 `/` 开头的相对路径，或完整 `http://` / `https://` URL。
- `models`：可选模型列表；空列表是同一路径的 catch-all，需放在最后；`re:` 前缀表示正则。
- `converter`：`none` 或已注册的 OpenAI Chat、OpenAI Responses、Claude Messages、Gemini Generate Content 转换器。
- `auth`：默认发送 `Authorization: Bearer <api_key>`；也可用 `none`、`header` 或 `query`，值中的 `{api_key}` 会替换为渠道密钥。

管理路由必须精确配置：`/v1/models` 用于拉取模型列表，`/v1/dashboard/billing/credit_grants` 用于查询余额。

```json
{
  "advanced_custom": {
    "advanced_routes": [
      {
        "incoming_path": "/v1/chat/completions",
        "upstream_path": "/v1/chat/completions",
        "converter": "none",
        "models": ["gpt-4o"],
        "auth": {
          "type": "header",
          "name": "Authorization",
          "value": "Bearer {api_key}"
        }
      }
    ]
  }
}
```

### vLLM / SGLang 预置路由

vLLM（类型 62）与 SGLang（类型 63）沿用上游编号，按固定的 Custom 路由转发，读取渠道时总是用预置路由替换 `advanced_custom` 中保存的内容，手工配置不会生效。预置路由把 `/v1/chat/completions`、`/v1/completions`、`/v1/responses`、`/v1/embeddings`、`/v1/messages` 原样转发到同名上游路径，`/v1/models` 用于拉取模型列表，均以 `Authorization: Bearer <api_key>` 鉴权（未开启鉴权的服务可填 `EMPTY`）。这两类渠道没有内置地址，新建时必须填写 API 地址（不带 `/v1`）。SGLang 另有 `/v1/rerank`、`/rerank` 两条 Rerank 路由，均转发到上游 `/v1/rerank`，请求体原样透传，响应由转换器 `jina_rerank_to_sglang` 把 SGLang 的结果数组改写成 Jina Rerank 格式，用量按请求估算的 prompt tokens 计。
