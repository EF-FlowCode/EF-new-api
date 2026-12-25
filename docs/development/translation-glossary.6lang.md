# 前端六语言术语表（zh / en / fr / ja / ru / vi）

> 定位：现行开发约束。前端界面文案（`web/src/i18n/locales/*.json`）翻译时按本表统一用词；中英两列的含义说明见 [translation-glossary.md](translation-glossary.md)，法语、俄语的详细说明见 `.fr.md` / `.ru.md`。本表与它们冲突时以本表为准（本表按现有译文中的多数写法定，2026-12 统一过一次）。

## 写入与检查

- 语言文件只能通过 `scripts/docker-check.sh i18n-add` 写入，一次写全 6 种语言；新功能文案必须 6 种语言同时提交。
- `scripts/docker-check.sh web` 会跑 `web/src/i18n/locales.test.ts`：6 种语言 key 集合、占位符、重复 key、代码里 `t('…')` 是否登记、新增“与英文一字不差”的条目都会让检查失败。
- 找文案：先在 `web/src/i18n/locales/zh.json` 里搜中文拿到英文 key，再在 `web/src` 里搜这个 key。codegraph 不索引语言文件。

## 不翻译

- 品牌与产品名：OpenAI、Anthropic、Claude、Claude Code、Gemini、DeepSeek、Midjourney、Stripe、Telegram、LinuxDO、GitHub、Discord、Passkey（ja 可写「パスキー」）等。
- 模型名、协议名与接口路径：Chat Completions、Responses、Messages、Anthropic Messages、Embeddings、`/v1/messages`、`/v1/chat/completions`、SSE、JSON、Webhook、OAuth、OIDC、SMTP、SOCKS5、URL、ID、IP、CSV。
- 代码标识与占位符：`{{name}}` 原样保留且不能增减；环境变量、参数名、HTML 实体、`\n` 换行保持不变。

## 核心术语

| 中文 | English | Français | 日本語 | Русский | Tiếng Việt | 说明 |
|---|---|---|---|---|---|---|
| 模型 | Model | modèle | モデル | модель | mô hình | |
| 模型广场 | Model square | place des modèles | モデル広場 | витрина моделей | quảng trường mô hình | |
| 渠道 | Channel | canal / canaux | チャネル | канал | kênh | ja 不用「チャンネル」 |
| 分组 | Group | groupe | グループ | группа | nhóm | 用户分组 / 令牌分组 |
| API 密钥（令牌） | API key | clé API | API キー | API-ключ | khóa API | 用户调用接口的 `sk-` 凭证 |
| API 密钥分组 | Token group | groupe de clés API | API キーグループ | группа API-ключей | nhóm khóa API | |
| 访问令牌 | Access token | jeton d'accès | アクセストークン | токен доступа | token truy cập | `nap_` 个人访问令牌 |
| Token（计量单位） | Token | jeton | トークン | токен | token | 模型处理的文本单位 |
| 倍率 | Ratio | ratio | 倍率 | коэффициент | tỷ lệ | 模型倍率 / 分组倍率 / 补全倍率；ja 不用「比率」 |
| 倍率（乘数） | Multiplier | multiplicateur | 倍率 | множитель | hệ số nhân | 客户等级、充值折扣里的乘数 |
| 额度 | Quota | quota | クォータ | квота | hạn mức | |
| 余额 | Balance | solde | 残高 | баланс | số dư | vi 不用「cân bằng」 |
| 充值 | Top up | recharge / recharger | チャージ | пополнение / пополнить | nạp tiền | |
| 兑换码 | Redemption code | code d'échange | 引き換えコード | код активации | mã đổi thưởng | fr 不用「rachat」 |
| 邀请码 | Invitation code | code d'invitation | 招待コード | код приглашения | mã mời | |
| 订阅 | Subscription | abonnement | サブスクリプション | подписка | gói đăng ký | |
| 套餐 | Plan | forfait | プラン | тарифный план | gói | |
| 钱包 | Wallet | portefeuille | ウォレット | кошелёк | ví | |
| 发票 / 开票 | Invoice | facture | 請求書 | счёт | hóa đơn | ja 不用「发票」 |
| 退款 / 返还 | Refund | remboursement | 返金 | возврат | hoàn tiền | |
| 冻结 | Frozen | gelé | 凍結 | заморожено | đã đóng băng | |
| 工单 | Ticket | ticket | チケット | обращение | phiếu hỗ trợ | 客服工单 |
| 客服 | Support staff | agent du support | サポート担当者 | сотрудник поддержки | nhân viên hỗ trợ | |
| 客户等级 | Customer tier | niveau client | 顧客ランク | уровень клиента | hạng khách hàng | 与分组倍率不是一回事 |
| 渠道亲和 | Channel affinity | affinité de canal | チャネルアフィニティ | привязка к каналу | gắn kết kênh | |
| 风控中心 | Risk center | centre des risques | リスクセンター | центр рисков | trung tâm rủi ro | |
| 分发检测 | Distribution detection | détection du partage de clés | キー共有検出 | выявление передачи ключей | phát hiện chia sẻ khóa | 风控中心首个标签页：检测 API 密钥被分发、共享或转售（IP 检测、高风险主体、命中规则自动封禁）；不是统计意义的“分布”，zh 不写「分布检测」 |
| 内容审核 | Content moderation | modération du contenu | コンテンツモデレーション | модерация контента | kiểm duyệt nội dung | |
| 处置 | Enforcement | sanction | 処置 | санкции | xử lý vi phạm | 风控命中后的禁用、告警 |
| 事件 | Incident | incident | インシデント | инцидент | sự cố | |
| 主体 | Subject | sujet | 対象 | субъект | đối tượng | 风控里被观察的用户 / IP / 令牌 |
| 审计日志 | Audit log | journal d'audit | 監査ログ | журнал аудита | nhật ký kiểm toán | |
| 使用日志 | Usage logs | journaux d'utilisation | 利用ログ | журнал использования | nhật ký sử dụng | |
| 分组监控 | Group monitoring | surveillance des groupes | グループ監視 | мониторинг групп | giám sát nhóm | |
| 排行榜 | Leaderboard | classement | ランキング | рейтинг | bảng xếp hạng | |
| 操练场 / 游乐场 | Playground | bac à sable | プレイグラウンド | песочница | playground | |
| 上游 | Upstream | amont | アップストリーム | вышестоящий сервис | thượng nguồn | ja 不用「上流」；ru 不写英文 upstream |
| 上游协议 | Upstream protocol | protocole amont | アップストリームプロトコル | протокол вышестоящего сервиса | giao thức thượng nguồn | |
| 原生 | Native | natif | ネイティブ | нативный | gốc | 协议直通 |
| 转 Chat | Chat fallback / to Chat | via Chat | Chat 経由 | через Chat | qua Chat | 转成 Chat Completions 发给上游 |
| 透传 | Pass-through | transmission directe | パススルー | сквозная передача | chuyển tiếp nguyên trạng | |
| 端点 / 接口 | Endpoint | point de terminaison | エンドポイント | конечная точка | điểm cuối | |
| 探测 | Probe | sonde / sonder | プローブ | проверка | thăm dò | 渠道协议探测 |
| 缓存写入 | Cache write | écriture du cache | キャッシュ書き込み | запись в кэш | ghi bộ nhớ đệm | |
| 缓存命中 | Cache hit | succès du cache | キャッシュヒット | попадание в кэш | trúng bộ nhớ đệm | |
| 提示 / 输入 | Prompt / Input | invite / entrée | プロンプト / 入力 | промпт / ввод | lời nhắc / đầu vào | |
| 补全 / 输出 | Completion / Output | complétion / sortie | 補完 / 出力 | вывод | hoàn thành / đầu ra | fr 不用「achèvement」 |
| 计费 | Billing | facturation | 課金 | тарификация | tính phí | |
| 优先级 | Priority | priorité | 優先度 | приоритет | mức ưu tiên | |
| 权重 | Weight | poids | 重み | вес | trọng số | |
| 模型映射 / 重定向 | Model mapping | redirection de modèle | モデルマッピング | сопоставление моделей | ánh xạ mô hình | |
| 供应商 | Vendor / Provider | fournisseur | ベンダー / プロバイダー | поставщик / провайдер | nhà cung cấp | |
| 超级管理员 | Root | super-administrateur | スーパー管理者 | суперадминистратор | quản trị viên cấp cao | |
| 管理员 | Admin | administrateur | 管理者 | администратор | quản trị viên | |
| 用户 | User | utilisateur | ユーザー | пользователь | người dùng | |
| 两步验证 | Two-factor authentication | authentification à deux facteurs | 二要素認証 | двухфакторная аутентификация | xác thực hai yếu tố | |
| 限流 | Rate limit | limitation de débit | レート制限 | ограничение частоты | giới hạn tốc độ | |
| 状态码 | Status code | code d'état | ステータスコード | код состояния | mã trạng thái | |
| 自动禁用 | Auto-disable | désactivation automatique | 自動無効化 | автоотключение | tự động vô hiệu hóa | |
| 系统设置 | System settings | paramètres du système | システム設定 | настройки системы | cài đặt hệ thống | |

## 语气与格式

- fr：界面用 vous；按钮用不定式（« Enregistrer »），标点前按法语习惯加空格（« : », « ? »）。
- ja：です・ます体；按钮用名词或「〜する」省略形（「保存」「削除」）；外来语用片假名；不要出现简体中文专用字。
- ru：正式语体（вы 小写）；按钮用不定式（«Сохранить»）；数量用中性写法避免变格出错（如「Каналов: {{count}}」）。
- vi：句首大写、其余小写；按钮简短（「Lưu」「Xóa」）。
- 长度：尽量不超过英文的 1.5 倍；按钮、表头、标签要更短。
