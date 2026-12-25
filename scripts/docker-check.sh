#!/usr/bin/env bash
# eflow: 所有编译 / 测试 / 检查只在 Docker 内执行，禁止在宿主机跑 go / bun / tsc / eslint。
#
# 做法：把当前工作区（git 跟踪文件 + 未跟踪但未忽略的文件）打成 tar 流，一次性灌进
# Docker 命名卷 newapi-src，之后所有步骤都在 Linux 卷上跑——不 bind mount Windows 目录
# （WSL2 跨 NTFS 读几千个源文件是主要慢点）。
#
# 持久化缓存（Docker 命名卷，跨次运行保留，删卷即清）：
#   newapi-gomod        Go 模块下载缓存           /go/pkg/mod
#   newapi-gocache      Go 编译/测试结果缓存       /root/.cache/go-build
#   newapi-bun-cache    bun 包下载缓存            /root/.bun/install/cache
#   newapi-web-modules  web/node_modules（含 tsc 增量 buildinfo 与 eslint 缓存）
#   newapi-check-mysql-data  测试 MySQL 数据目录（避免每次重新初始化）
# 同步源码时保留卷内 web/node_modules，只替换源码文件。
#
# 用法（仓库根目录，Git Bash）：
#   scripts/docker-check.sh toolchain        # 检查固定镜像和版本，含反例
#   scripts/docker-check.sh image-test app|dev|systemone  # 仅本地构建及隔离检查
#   scripts/docker-check.sh relaykit-test ./types        # RelayKit 独立模块
#   scripts/docker-check.sh go-deps main|relaykit [模块@版本 ...]  # tidy、verify、回写
#   scripts/docker-check.sh web-audit | web-sanitize     # 依赖审计或浏览器隔离用例
#   scripts/docker-check.sh deps-update <包名>...        # 更新指定前端依赖
#   scripts/docker-check.sh                  # 全部：go vet + go test + go build + web
#   scripts/docker-check.sh go               # 只跑后端
#   scripts/docker-check.sh web              # 只跑前端（tsc + eslint + bun test）
#   scripts/docker-check.sh web-test <测试文件>...  # 只跑指定的前端测试（含 happy-dom 组件测试），不跑 tsc/eslint
#   scripts/docker-check.sh task-review-test # 任务价格核对表单定向类型/lint/浏览器验收
#   scripts/docker-check.sh settings-sidebar-test # 侧栏设置模式浏览器验收（截图拷回 .settings-sidebar-test/）
#   scripts/docker-check.sh pricing-editor-test # 计费规则定向测试 + 实际组件浏览器验收
#   scripts/docker-check.sh catalog-test # 模型资料局部测试 + 实际组件浏览器验收
#   scripts/docker-check.sh api-keys-test    # API Key 表格选择/删除目标的实际组件浏览器验收
#   scripts/docker-check.sh go-test ./model/ ./service/ -run Foo   # 指定包/参数
#   scripts/docker-check.sh fmt              # 容器内 gofmt/prettier 改动文件并写回工作区
#   scripts/docker-check.sh routes           # 容器内重新生成 web/src/routeTree.gen.ts 并写回工作区
#   scripts/docker-check.sh deps-add [--dev] <包>...  # 容器内经 npmmirror 安装前端依赖，lock 源地址写空串，写回 package.json/bun.lock
#   scripts/docker-check.sh i18n-add [--update|--remove] <补丁.json>...  # 语言文件唯一写入口，6 种语言缺一拒绝
#   scripts/docker-check.sh i18n-merge <base-ref> <their-ref>  # 把另一分支对语言文件的改动三方合进来
#   scripts/docker-check.sh i18n-sort [--check]                # 语言文件按 key 排序
#   scripts/docker-check.sh i18n-sync [--prune-baseline|--report-only]  # 体检出报告（不补缺）+ 排序
#   scripts/docker-check.sh release-tests [--go] [--web] # 发布合同测试及受影响模块
#   scripts/docker-check.sh plugin-equivalence < input.json  # 任务插件计费回放（发布用，JSON 进出）
#   scripts/docker-check.sh ui-image         # 构建固定版本浏览器工具镜像（需授权）
#   scripts/docker-check.sh release-ui <dir> # 本轮克隆的 Docker API/UI 门禁
#   scripts/docker-check.sh sync | down | clean-cache
# 环境变量：GO_TEST_P（go test 并行包数，默认 12）、GO_BUILD_P（编译并发，默认容器全部 CPU）
#   NEWAPI_CHECK_ID：多个工作区（git worktree）并行检查时各设一个不同值，源码卷与 web/node_modules
#   卷加该后缀互不覆盖；Go 缓存与测试 MySQL 共用（测试按包随机建库）。
set -euo pipefail

export MSYS_NO_PATHCONV=1
ROOT="$(git rev-parse --show-toplevel)"
cd "$ROOT"

GO_IMAGE='golang:1.26.12-alpine@sha256:b82b693a5d1505a9addd21e8ffdd78df3911b2d2189f355418aa5cd13f3a7031'
BUN_IMAGE='oven/bun:1.4.5@sha256:3aa040e5445efa09d75bb428a64ba50db13e2b3ac9b6b0c7f145615f62b2ee18'
MYSQL_IMAGE='mysql:8.4.8'
DEBIAN_IMAGE='debian:bookworm-slim@sha256:e67eeead736ff7bbe258ef088bff683635c561b1fcfefad0806c1df4ab49ce0e'
TOOLS_IMAGE='alpine:3.23@sha256:469c9ea410b9215eaee7976ba6c0639039b444be8e5d638f7abbada189971eb2'
NETWORK='newapi-check'
MYSQL='newapi-check-mysql'
CHECK_SUFFIX="${NEWAPI_CHECK_ID:+-${NEWAPI_CHECK_ID}}"
SRC_VOL="newapi-src${CHECK_SUFFIX}"
WEB_MODULES_VOL="newapi-web-modules${CHECK_SUFFIX}"
CACHE_VOLS="newapi-gomod newapi-gocache newapi-bun-cache ${WEB_MODULES_VOL} newapi-check-mysql-data"
GO_TEST_P="${GO_TEST_P:-12}"
GO_BUILD_P="${GO_BUILD_P:-}"

log() { printf '\n==> %s\n' "$*"; }

check_toolchain() {
	docker run --rm --network none -v "${SRC_VOL}:/src:ro" -w /src \
		-e GO_IMAGE="$GO_IMAGE" -e BUN_IMAGE="$BUN_IMAGE" -e DEBIAN_IMAGE="$DEBIAN_IMAGE" \
		"$TOOLS_IMAGE" sh scripts/checks/toolchain.sh "$@"
}

sync_src() {
	# eflow: parallel release lanes sync once up front, then set this so no
	# later step deletes files a running drill is reading from the volume.
	if [ "${NEWAPI_SKIP_SRC_SYNC:-}" = 1 ]; then
		log "source volume ${SRC_VOL} already synced for this release"
		check_toolchain
		return 0
	fi
	log "sync source -> volume ${SRC_VOL}"
	docker volume create "$SRC_VOL" >/dev/null
	git ls-files -z --cached --others --exclude-standard |
		tar --null -T - --ignore-failed-read -cf - 2>/dev/null |
		docker run --rm -i -v "${SRC_VOL}:/src" "$TOOLS_IMAGE" sh -c '
			find /src -mindepth 1 -maxdepth 1 ! -name web -exec rm -rf {} +
			if [ -d /src/web ]; then
				find /src/web -mindepth 1 -maxdepth 1 ! -name node_modules -exec rm -rf {} +
			fi
			tar -xf - -C /src
			# main.go 用 go:embed 引用 web/dist（已被 gitignore，不同步）。vet/test/build 只需
			# 占位文件；真实前端产物由 docker build 的 bun 阶段生成，与这里无关。
			if [ ! -f /src/web/dist/index.html ]; then
				mkdir -p /src/web/dist && echo "<!doctype html><title>check</title>" > /src/web/dist/index.html
			fi'
	check_toolchain
}

ensure_network() {
	docker network inspect "$NETWORK" >/dev/null 2>&1 || docker network create "$NETWORK" >/dev/null
}

ensure_mysql() {
	ensure_network
	if [ "$(docker inspect -f '{{.State.Running}}' "$MYSQL" 2>/dev/null)" != "true" ]; then
		log "start test MySQL (${MYSQL_IMAGE})"
		docker rm -f "$MYSQL" >/dev/null 2>&1 || true
		# 测试库每包随机新建/删除，放宽刷盘换速度；数据目录持久化免去每次初始化。
		docker run -d --name "$MYSQL" --network "$NETWORK" \
			-v newapi-check-mysql-data:/var/lib/mysql -e MYSQL_ROOT_PASSWORD=test -e MYSQL_DATABASE=newapi_test "$MYSQL_IMAGE" \
			--max-connections=2000 --innodb-flush-log-at-trx-commit=0 --sync-binlog=0 \
			--skip-log-bin --innodb-doublewrite=0 >/dev/null
	fi
	# mysqladmin ping 在初始化阶段的临时实例上也会成功，必须确认 TCP 3306 可用。
	for _ in $(seq 1 120); do
		if docker exec "$MYSQL" mysql -uroot -ptest -h127.0.0.1 -P3306 -e 'SELECT 1' >/dev/null 2>&1; then
			# 数据卷来自旧版本时不会再按 MYSQL_DATABASE 初始化，这里兜底建库。
			docker exec "$MYSQL" mysql -uroot -ptest -h127.0.0.1 -e 'CREATE DATABASE IF NOT EXISTS newapi_test' >/dev/null 2>&1
			return 0
		fi
		sleep 1
	done
	echo "test MySQL did not become ready" >&2
	docker logs --tail 30 "$MYSQL" >&2
	exit 1
}

go_run() {
	ensure_network
	local goflags=()
	[ -n "$GO_BUILD_P" ] && goflags=(-e "GOFLAGS=-p=${GO_BUILD_P}")
	docker run --rm --network "$NETWORK" \
		-e TEST_MYSQL_DSN="root:test@tcp(${MYSQL}:3306)/newapi_test?parseTime=true" \
		-e GOTOOLCHAIN=local -e GOPROXY="${GOPROXY:-https://goproxy.cn,direct}" "${goflags[@]}" \
		-v "${SRC_VOL}:/build" -v newapi-gomod:/go/pkg/mod -v newapi-gocache:/root/.cache/go-build \
		-w /build "$GO_IMAGE" sh -c "$1" sh "${@:2}"
}

run_go_deps() {
	local dir
	case "${1:-}" in
		main) dir=. ;;
		relaykit) dir=relaykit ;;
		*) echo "usage: go-deps main|relaykit [module@version ...]" >&2; return 2 ;;
	esac
	shift
	go_run 'set -e; cd "$1"; shift
		if [ "$#" -gt 0 ]; then go get "$@"; fi
		go mod tidy
		go mod verify' "$dir" "$@"
	docker run --rm -v "${SRC_VOL}:/src:ro" -w /src "$TOOLS_IMAGE" tar -cf - "$dir/go.mod" "$dir/go.sum" |
		tar -xf - -C "$ROOT"
}

run_go_vet() { log "go vet ./..."; go_run 'go vet ./...'; }

run_go_test() {
	ensure_mysql
	local args="${*:-./...}"
	log "go test -p ${GO_TEST_P} ${args}"
	# 各包 MySQL 用例自建随机隔离库，可安全并行；过滤 "no test files" 并保留退出码。
	go_run "{ go test -p ${GO_TEST_P} ${args} 2>&1; echo \$? > /tmp/rc; } | grep -v 'no test files'; exit \$(cat /tmp/rc)"
}

run_go_build() { log "go build ./..."; go_run 'go build ./...'; }

# eflow: task plugin billing replay (cmd/plugin-equivalence). JSON input on
# stdin, report on stdout; the plugin runtime has no network or database and
# no Windows directory is mounted.
run_plugin_equivalence() {
	ensure_network
	docker run --rm -i --network "$NETWORK" -e GOPROXY='https://goproxy.cn,direct' \
		-v "${SRC_VOL}:/build" -v newapi-gomod:/go/pkg/mod -v newapi-gocache:/root/.cache/go-build \
		-w /build "$GO_IMAGE" go run ./cmd/plugin-equivalence
}

run_web() {
	log "web: bun install + tsc + eslint + bun test"
	docker run --rm -v "${SRC_VOL}:/src" -v "${WEB_MODULES_VOL}:/src/web/node_modules" \
		-v newapi-bun-cache:/root/.bun/install/cache -w /src/web "$BUN_IMAGE" sh -c '
			set -e
			bun install --frozen-lockfile
			bunx tsc -b
			bunx eslint --cache --cache-location node_modules/.cache/eslint/ .
			tests=$(find src -name "*.test.ts" -o -name "*.test.tsx" | sort)
			[ -z "$tests" ] || bun test $tests
		'
}

# web-test：迭代时只跑指定测试文件（路径相对 web/，如 src/features/playground/...test.tsx）。
run_web_test() {
	[ $# -gt 0 ] || { echo "usage: web-test <test-file>..." >&2; return 2; }
	log "web: bun test $*"
	docker run --rm -v "${SRC_VOL}:/src" -v "${WEB_MODULES_VOL}:/src/web/node_modules" \
		-v newapi-bun-cache:/root/.bun/install/cache -w /src/web "$BUN_IMAGE" sh -c '
			set -e
			bun install --frozen-lockfile >/dev/null
			bun test "$@"
		' sh "$@"
}

# routes：新增或改名路由文件后，在容器内重新生成 web/src/routeTree.gen.ts 并拷回工作区。
run_routes() {
	log "web: regenerate routeTree.gen.ts"
	docker run --rm -v "${SRC_VOL}:/src" -v "${WEB_MODULES_VOL}:/src/web/node_modules" \
		-v newapi-bun-cache:/root/.bun/install/cache -w /src/web "$BUN_IMAGE" sh -c '
			set -e
			bun install --frozen-lockfile >/dev/null
			bun scripts/generate-routes.mjs
		'
	docker run --rm -v "${SRC_VOL}:/src" -w /src "$TOOLS_IMAGE" tar -cf - web/src/routeTree.gen.ts |
		tar -xf - -C "$ROOT"
}

# deps-add：前端依赖只在容器内安装。下载走国内源 npmmirror；bun.lock 里每个包的源地址
# 一律改回空串（即默认源），lock 不绑定镜像；再用 --frozen-lockfile 确认 lock 与 package.json
# 一致，最后只把 package.json、bun.lock 拷回工作区。参数原样传给 bun add（如 --dev）。
run_deps_add() {
	local op="$1"
	shift
	[ $# -gt 0 ] || { echo "usage: deps-$op <package>..." >&2; return 2; }
	log "web: bun $op"
	docker run --rm -v "${SRC_VOL}:/src" -v "${WEB_MODULES_VOL}:/src/web/node_modules" \
		-v newapi-bun-cache:/root/.bun/install/cache -w /src/web "$BUN_IMAGE" sh -c '
			set -e
			op=$1; registry=$2; shift 2
			bun "$op" --registry "$registry" "$@"
			sed -i -E "s#\"https?://registry\.npmmirror\.com[^\"]*\"#\"\"#g" bun.lock
			if grep -q "registry.npmmirror.com" bun.lock; then
				echo "bun.lock still references registry.npmmirror.com" >&2
				exit 1
			fi
			bun install --frozen-lockfile
		' sh "$op" "${BUN_CONFIG_REGISTRY:-https://registry.npmmirror.com}" "$@"
	docker run --rm -v "${SRC_VOL}:/src" -w /src "$TOOLS_IMAGE" tar -cf - web/package.json web/bun.lock |
		tar -xf - -C "$ROOT"
}

# i18n：语言文件只经下面几个子命令写入。容器内用 bun 跑 web/scripts 下的脚本（不需要 node_modules），
# 再把语言文件、基线和报告拷回工作区。补丁文件、对比用的旧版语言文件经 stdin 的 tar 流送进容器，
# 不挂载 Windows 目录。
I18N_FILES='web/src/i18n/locales/en.json web/src/i18n/locales/zh.json web/src/i18n/locales/fr.json
web/src/i18n/locales/ja.json web/src/i18n/locales/ru.json web/src/i18n/locales/vi.json
web/src/i18n/untranslated-baseline.json web/src/i18n/locales/_reports'

copy_i18n_back() {
	docker run --rm -v "${SRC_VOL}:/src" -w /src "$TOOLS_IMAGE" sh -c '
		files=""
		for f in '"$(echo $I18N_FILES)"'; do [ -e "$f" ] && files="$files $f"; done
		tar -cf - $files' | tar -xf - -C "$ROOT"
}

# $1 = 暂存目录（打成 tar 送进容器的 /tmp/i18n-in），其余参数原样传给容器里的命令。
run_i18n_script() {
	local stage="$1"
	shift
	tar -C "$stage" -cf - . |
		docker run --rm -i -v "${SRC_VOL}:/src" -w /src/web "$BUN_IMAGE" sh -c '
			set -e
			mkdir -p /tmp/i18n-in && tar -xf - -C /tmp/i18n-in
			exec bun "$@"' sh "$@"
}

# i18n-add [--dry-run] [--update|--remove] <补丁.json>...：写入/更新/删除 key，6 种语言缺一拒绝。
run_i18n_add() {
	local stage n=0 a
	local cargs=()
	stage="$(mktemp -d)"
	for a in "$@"; do
		case "$a" in
			--*) cargs+=("$a") ;;
			*)
				n=$((n + 1))
				cp "$a" "$stage/$n.json"
				cargs+=("/tmp/i18n-in/$n.json")
				;;
		esac
	done
	local rc=0
	run_i18n_script "$stage" scripts/i18n-add.mjs "${cargs[@]}" || rc=$?
	rm -rf "$stage"
	[ "$rc" -eq 0 ] || return "$rc"
	copy_i18n_back
}

# i18n-merge <共同祖先 ref> <对方 ref> [--dry-run]：把对方分支对语言文件的改动三方合进当前工作区。
run_i18n_merge() {
	[ $# -ge 2 ] || { echo "usage: i18n-merge <base-ref> <their-ref> [--dry-run]" >&2; return 2; }
	local base="$1" theirs="$2" stage l
	shift 2
	stage="$(mktemp -d)"
	mkdir -p "$stage/base" "$stage/theirs"
	for l in en zh fr ja ru vi; do
		git show "${base}:web/src/i18n/locales/${l}.json" >"$stage/base/${l}.json"
		git show "${theirs}:web/src/i18n/locales/${l}.json" >"$stage/theirs/${l}.json"
	done
	local rc=0
	run_i18n_script "$stage" scripts/i18n-add.mjs "$@" --merge /tmp/i18n-in/base /tmp/i18n-in/theirs || rc=$?
	rm -rf "$stage"
	[ "$rc" -eq 0 ] || return "$rc"
	copy_i18n_back
}

# i18n-sort [--check] / i18n-sync [--prune-baseline]：排序；体检并出报告（不补缺）。
run_i18n_simple() {
	local script="$1" stage rc=0
	shift
	stage="$(mktemp -d)"
	run_i18n_script "$stage" "$script" "$@" || rc=$?
	rm -rf "$stage"
	# sync 发现缺失时退出码为 1，但排序和报告已经写好，照样拷回。
	copy_i18n_back
	return "$rc"
}

# 只转译隔离组件测试页，不构建整站，不连接业务服务或数据库。
run_pricing_editor_test() {
	local ui_image='new-api-release-ui:pw1.66.0'
	if ! docker image inspect "$ui_image" >/dev/null 2>&1; then
		echo "missing ${ui_image}; build with ui-image only after approval" >&2
		return 1
	fi
	log "pricing editor: focused unit tests, lint and browser fixture"
	docker run --rm -v "${SRC_VOL}:/src" -v "${WEB_MODULES_VOL}:/src/web/node_modules" \
		-v newapi-bun-cache:/root/.bun/install/cache -w /src/web "$BUN_IMAGE" sh -c '
			set -e
			bun install --frozen-lockfile
			bun test src/features/pricing/lib/billing-expr-time-rule.test.ts src/features/pricing/lib/time-pricing.test.ts src/features/system-settings/models/tiered-pricing-editor-state.test.ts
			bunx tsc --noEmit -p tsconfig.app.json
			bunx eslint src/features/pricing/lib/billing-expr.ts src/features/pricing/lib/billing-expr-time-rule.test.ts src/features/system-settings/models/tiered-pricing-editor.tsx src/features/system-settings/models/task-pricing-editor.tsx src/features/system-settings/models/task-pricing-migration-panel.tsx tests/pricing-editor.tsx
			bun build tests/pricing-editor.tsx --target browser --outdir /src/.pricing-editor-test
		'
	docker run --rm --network none -v "${SRC_VOL}:/src:ro" -v "${WEB_MODULES_VOL}:/src/web/node_modules:ro" -w /src "$ui_image" \
		node scripts/checks/ui/pricing-editor.test.cjs
}

# Catalog component checks: no application server, database or provider calls.
run_catalog_test() {
 local ui_image='new-api-release-ui:pw1.66.0'
 docker image inspect "$ui_image" >/dev/null 2>&1 || { echo "missing $ui_image; build only after approval" >&2; return 1; }
 docker run --rm -v "${SRC_VOL}:/src" -v "${WEB_MODULES_VOL}:/src/web/node_modules" -w /src/web "$BUN_IMAGE" sh -c '
   set -e
   bun scripts/catalog-icon-manifest.mjs
   bun test src/lib/model-provider.test.ts src/lib/lobe-icon-spec.test.ts src/features/pricing/lib/model-helpers.test.ts src/features/channels/lib/model-categories.test.ts
   bunx eslint src/lib/model-catalog.ts src/lib/model-icon.tsx src/lib/model-provider.ts src/lib/lobe-icon.tsx src/features/models/components/model-catalog-manager.tsx src/features/models/components/model-catalog-preview.tsx tests/model-catalog.tsx
   bun build tests/model-catalog.tsx --target browser --outdir /src/.model-catalog-test
 '
 docker run --rm --network none -v "${SRC_VOL}:/src" -w /src "$ui_image" node scripts/checks/ui/model-catalog.test.cjs
}

# Isolated review form: no backend, application build, database or provider calls.
run_task_review_test() {
 local ui_image='new-api-release-ui:pw1.66.0'
 docker image inspect "$ui_image" >/dev/null 2>&1 || { echo "missing $ui_image" >&2; return 1; }
 docker run --rm -v "${SRC_VOL}:/src" -v "${WEB_MODULES_VOL}:/src/web/node_modules" \
  -v newapi-bun-cache:/root/.bun/install/cache -w /src/web "$BUN_IMAGE" sh -c '
   set -e
   bunx tsc --noEmit -p tsconfig.app.json
   bunx eslint src/features/usage-logs/components/dialogs/task-review-dialog.tsx tests/task-review.tsx
   bun build tests/task-review.tsx --target browser --outdir /src/.task-review-test
  '
 docker run --rm --network none -v "${SRC_VOL}:/src" -w /src "$ui_image" node scripts/checks/ui/task-review.test.cjs
}

# eflow: 侧栏「设置模式」（真实 AppSidebar + SettingsWorkbench + 中文文案 + 全站样式），
# 接口本地模拟，不连后端；截图拷回工作区 .settings-sidebar-test/（已 gitignore）。
run_settings_sidebar_test() {
 local ui_image='new-api-release-ui:pw1.66.0'
 docker image inspect "$ui_image" >/dev/null 2>&1 || { echo "missing $ui_image" >&2; return 1; }
 docker run --rm -v "${SRC_VOL}:/src" -v "${WEB_MODULES_VOL}:/src/web/node_modules" \
  -v newapi-bun-cache:/root/.bun/install/cache -w /src/web "$BUN_IMAGE" sh -c '
   set -e
   bunx eslint src/components/layout/components/app-sidebar.tsx src/features/system-settings/components/settings-workbench.tsx tests/settings-sidebar.tsx
   rm -rf /src/.settings-sidebar-test
   bun build tests/settings-sidebar.tsx --target browser --outdir /src/.settings-sidebar-test
   bun tests/build-fixture-css.mjs /src/.settings-sidebar-test/app.css
  '
 docker run --rm --network none -v "${SRC_VOL}:/src" -w /src "$ui_image" node scripts/checks/ui/settings-sidebar.test.cjs
 docker run --rm -v "${SRC_VOL}:/src" -w /src "$TOOLS_IMAGE" sh -c 'tar -cf - .settings-sidebar-test/*.png' | tar -xf - -C "$ROOT"
}

# API Key 表格真实组件回归：模拟 API，只覆盖翻页/排序/筛选/刷新时的选择与删除确认目标。
run_api_keys_selection_test() {
	local ui_image='new-api-release-ui:pw1.66.0'
	if ! docker image inspect "$ui_image" >/dev/null 2>&1; then
		echo "missing ${ui_image}; build with ui-image only after approval" >&2
		return 1
	fi
	log "api keys selection: lint and browser fixture"
	docker run --rm -v "${SRC_VOL}:/src" -v "${WEB_MODULES_VOL}:/src/web/node_modules" \
		-v newapi-bun-cache:/root/.bun/install/cache -w /src/web "$BUN_IMAGE" sh -c '
			set -e
			bun install --frozen-lockfile
			bunx tsc --noEmit -p tsconfig.app.json
			bunx eslint src/features/keys/components tests/api-keys-selection.tsx tests/api-keys-selection.test.cjs
			bun build tests/api-keys-selection.tsx --target browser --outdir /src/.api-keys-selection-test
		'
	docker run --rm --network none -v "${SRC_VOL}:/src" -w /src "$ui_image" \
		node web/tests/api-keys-selection.test.cjs
}

# 复用发布备份工具中的 Python 3.11，不在宿主机安装/运行测试依赖。
# OAuth 合同测试需要固定历史版本；只传这一份 Git blob，不挂载宿主机仓库。
run_release_tests() {
	local check_go=false check_web=false
	for scope in "$@"; do
		case "$scope" in
			--go) check_go=true ;;
			--web) check_web=true ;;
			*) echo "unknown release test scope: $scope" >&2; return 2 ;;
		esac
	done
	log "release contracts: Python 3.11 in Docker"
	if ! docker image inspect new-api-backup-client:8.4.13.1 >/dev/null 2>&1; then
		echo "missing new-api-backup-client:8.4.13.1 (Python 3.11); build scripts/images/backup-client.Dockerfile with approval" >&2
		return 1
	fi
	docker run --rm --network none -v "${SRC_VOL}:/src" -w /src \
		--entrypoint sh new-api-backup-client:8.4.13.1 -c '
			set -e
			python3.11 scripts/checks/release/release.test.py
			python3.11 scripts/checks/release/rolling-deploy.test.py
			python3.11 scripts/checks/release/static-assets.test.py
			python3.11 scripts/checks/release/backup-chain.test.py
			python3.11 scripts/checks/release/layout.test.py
			python3.11 -m py_compile scripts/release/baseline-snapshot.py scripts/release/release_baseline.py scripts/release/release_local.py scripts/release/release_ui.py scripts/checks/release/maintenance-integration.py scripts/checks/release/billing-check.py scripts/checks/release/bluegreen-integration.py scripts/release/backup-restore.py scripts/release/task-plugin-bindings.py'
	# Debian dash, like the server's /bin/sh, runs the supervisor contract.
	docker run --rm --network none -v "${SRC_VOL}:/src" -w /src node:20-bookworm sh scripts/checks/release/rolling-remote.test.sh
	docker run --rm --network none -v "${SRC_VOL}:/src" -w /src node:20-bookworm node --check scripts/checks/ui/release-ui.cjs
	docker run --rm --network none -v "${SRC_VOL}:/src" -w /src node:20-bookworm node --check scripts/checks/ui/bluegreen-probe.cjs
	docker run --rm --network none -v "${SRC_VOL}:/src" -w /src node:20-bookworm node --check scripts/checks/ui/task-pricing-preflight.cjs
	docker run --rm --network none -v "${SRC_VOL}:/src" -w /src node:20-bookworm node scripts/checks/ui/task-pricing-bindings.test.cjs
	docker run --rm --network none -v "${SRC_VOL}:/src" -w /src node:20-bookworm node --check scripts/checks/ui/task-pricing-matrix.cjs
	if "$check_go"; then
		run_go_test
		log "relaykit: go test ./..."
		go_run 'cd relaykit && go test ./...'
	fi
	if "$check_web"; then run_web; fi
}

# fmt：在容器内对卷里改动过的文件执行 gofmt / prettier，再把被改写的文件拷回工作区。
# 只处理相对 HEAD 有改动或未跟踪的文件，避免全仓重排。
run_fmt() {
	local files go_files web_files
	files="$(git diff --name-only --diff-filter=ACMR HEAD; git ls-files --others --exclude-standard)"
	go_files="$(printf '%s\n' "$files" | grep -E '\.go$' || true)"
	web_files="$(printf '%s\n' "$files" | grep -E '^web/.*\.(ts|tsx|js|jsx|json|css|md)$' | sed 's#^web/##' || true)"
	if [ -z "$go_files$web_files" ]; then
		log "fmt: no changed files"
		return 0
	fi
	if [ -n "$go_files" ]; then
		log "gofmt"
		go_run "gofmt -w $(echo $go_files)"
	fi
	if [ -n "$web_files" ]; then
		log "prettier"
		# Pass paths as data: route filenames such as $chatId.tsx must never
		# be expanded as variables by the container's shell.
		printf '%s\n' "$web_files" | docker run --rm -i -v "${SRC_VOL}:/src" -v "${WEB_MODULES_VOL}:/src/web/node_modules" \
			-v newapi-bun-cache:/root/.bun/install/cache -w /src/web "$BUN_IMAGE" \
			sh -c 'bun install --frozen-lockfile >/dev/null && xargs -d "\n" bunx prettier --write'
	fi
	log "copy formatted files back"
	{
		printf '%s\n' $go_files
		printf 'web/%s\n' $web_files
	} | grep -v '^web/$' |
		docker run --rm -i -v "${SRC_VOL}:/src" -w /src "$TOOLS_IMAGE" sh -c 'xargs tar -cf -' |
		tar -xf - -C "$ROOT"
}

smoke_systemone() (
	set -eu
	local container
	container=$(docker create --network none "$1" -config /probe.json)
	trap 'docker rm -f "$container" >/dev/null' EXIT
	# 仅容器内回环监听，没有凭据、外网或宿主端口。
	printf '%s\n' '{"gateway_chat_endpoint":"http://127.0.0.1:1/chat","targets":{"test":{"protocol":"typesafe","endpoint":"http://127.0.0.1:1/test"}}}' |
		docker run --rm --network none -i "$TOOLS_IMAGE" sh -ec 'cat > /tmp/probe.json; tar -C /tmp -cf - probe.json' |
		docker cp - "$container:/"
	docker start "$container" >/dev/null
	docker run --rm --network "container:$container" "$TOOLS_IMAGE" sh -ec '
		probe() {
			printf "GET %s HTTP/1.0\r\nHost: localhost\r\n\r\n" "$2" |
				nc -w 3 127.0.0.1 "$1" | grep -q "^HTTP/1[.][01] 405 "
		}
		probe 8091 /v1/systemone
		probe 8092 /test/v1/chat/completions
	'
	docker stop --time 10 "$container" >/dev/null
	[ "$(docker inspect -f '{{.State.ExitCode}}' "$container")" = 0 ]
	log "SystemOne: both listeners returned 405 for GET and stopped cleanly"
)

cmd="${1:-all}"
[ $# -gt 0 ] && shift
case "$cmd" in
	backup-image)
		client_digest=$(printf '{"backup-client.Dockerfile":"%s","backup-client.repo":"%s"}' \
			"$(sha256sum scripts/images/backup-client.Dockerfile | cut -d ' ' -f 1)" \
			"$(sha256sum scripts/images/backup-client.repo | cut -d ' ' -f 1)" | sha256sum | cut -d ' ' -f 1)
		docker build -f scripts/images/backup-client.Dockerfile -t new-api-backup-client:8.4.13.1 \
			--label "cc.e-flowcode.backup-client=$client_digest" scripts/images ;;
	backup-test) sync_src; NEWAPI_SRC_VOLUME="$SRC_VOL" bash scripts/checks/release/backup-client-matrix.sh ;;
	toolchain) sync_src; check_toolchain --test ;;
	relaykit-test) sync_src; go_run 'cd relaykit && go test "$@"' "$@" ;;
	image-test)
		sync_src
		case "${1:-}" in
			app) file=Dockerfile ;;
			dev) file=Dockerfile.dev ;;
			systemone) file=Dockerfile.systemone ;;
			*) echo "usage: image-test app|dev|systemone" >&2; exit 2 ;;
		esac
		tag="newapi-local-check:$1-$(date +%s)-$$"
		docker run --rm --network none -v "${SRC_VOL}:/src:ro" -w /src "$TOOLS_IMAGE" \
			tar --exclude=web/node_modules --exclude=web/dist --exclude=workflows -cf - . |
			docker build --progress=plain -f "$file" -t "$tag" -
		log "local image: $tag"
		if [ "$1" = systemone ]; then
			smoke_systemone "$tag"
		else
			docker run --rm --network none "$tag" --version
			docker run --rm --network none --entrypoint sh "$tag" -ec '
				test -s /etc/ssl/certs/ca-certificates.crt && test -e /usr/share/zoneinfo/Asia/Shanghai
				dpkg-query -W ca-certificates tzdata wget libc6 openssl
			'
		fi ;;
	sync) sync_src ;;
	fmt) sync_src; run_fmt ;;
	down) docker rm -f "$MYSQL" >/dev/null 2>&1 || true ;;
	clean-cache) docker rm -f "$MYSQL" >/dev/null 2>&1 || true; docker volume rm $CACHE_VOLS "$SRC_VOL" 2>/dev/null || true ;;
	go) sync_src; run_go_vet; run_go_test; run_go_build ;;
	go-vet) sync_src; run_go_vet ;;
	go-test) sync_src; run_go_test "$@" ;;
	go-deps) sync_src; run_go_deps "$@" ;;
	go-build) sync_src; run_go_build ;;
	plugin-equivalence) sync_src >&2; run_plugin_equivalence ;;
	web) sync_src; run_web ;;
	web-test) sync_src; run_web_test "$@" ;;
	web-sanitize)
		sync_src
		docker run --rm -v "${SRC_VOL}:/src" -v "${WEB_MODULES_VOL}:/src/web/node_modules" \
			-v newapi-bun-cache:/root/.bun/install/cache -w /src/web "$BUN_IMAGE" bun install --frozen-lockfile
		docker run --rm --network none -v "${SRC_VOL}:/src:ro" -v "${WEB_MODULES_VOL}:/src/web/node_modules:ro" \
			-w /src/web new-api-release-ui:pw1.66.0 node tests/sanitize.cjs ;;
	routes) sync_src; run_routes ;;
	deps-add|deps-update) sync_src; run_deps_add "${cmd#deps-}" "$@" ;;
	web-audit) sync_src; docker run --rm -v "${SRC_VOL}:/src:ro" -w /src/web "$BUN_IMAGE" bun audit --registry "${BUN_CONFIG_REGISTRY:-https://registry.npmjs.org}" --json "$@" ;;
	i18n-add) sync_src; run_i18n_add "$@" ;;
	i18n-merge) sync_src; run_i18n_merge "$@" ;;
	i18n-sort) sync_src; run_i18n_simple scripts/i18n-sort.mjs "$@" ;;
	i18n-sync) sync_src; run_i18n_simple scripts/sync-i18n.mjs "$@" ;;
	pricing-editor-test) sync_src; run_pricing_editor_test ;;
	catalog-test) sync_src; run_catalog_test ;;
	task-review-test) sync_src; run_task_review_test ;;
	settings-sidebar-test) sync_src; run_settings_sidebar_test ;;
	api-keys-test) sync_src; run_api_keys_selection_test ;;
	release-tests) sync_src; run_release_tests "$@" ;;
	ui-image) docker build -f scripts/images/release-ui.Dockerfile -t new-api-release-ui:pw1.66.0 \
		--label "cc.e-flowcode.ui-tools=$(sha256sum scripts/images/release-ui.Dockerfile | cut -d ' ' -f 1)" scripts/images ;;
	release-ui) sync_src; "${NEW_API_PYTHON:-E:/path/python/python.exe}" scripts/release/release_ui.py "$@" ;;
	task-pricing-preflight) sync_src; "${NEW_API_PYTHON:-E:/path/python/python.exe}" scripts/release/release_ui.py "$@" --task-pricing-preflight ;;
	all) sync_src; run_go_vet; run_go_test; run_go_build; run_web ;;
	*) echo "unknown command: $cmd" >&2; exit 2 ;;
esac
log "done: $cmd"
