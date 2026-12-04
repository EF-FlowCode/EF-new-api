POWERSHELL ?= pwsh
BASH ?= bash

.DEFAULT_GOAL := help
.PHONY: all help dev dev-api start-backend build check go-test fmt sync build-frontend dev-web

all: help

help:
	@echo "make dev            通过 scripts/dev.ps1 启动开发环境"
	@echo "make dev-api        使用现有镜像启动 Docker 后端"
	@echo "make build          通过 scripts/local.ps1 构建开发镜像"
	@echo "make check          执行 Docker 全量检查（重型验证，需授权）"
	@echo "make go-test ARGS='...'  在 Docker 内执行指定 Go 测试"
	@echo "make fmt / sync     格式化改动文件 / 同步 Linux 源码卷"
	@echo "PowerShell 5.1 请设置 POWERSHELL=powershell；BASH 请指向 Git Bash"

dev:
	"$(POWERSHELL)" -NoProfile -File scripts/dev.ps1

dev-api start-backend:
	"$(POWERSHELL)" -NoProfile -File scripts/dev.ps1 -BackendOnly -NoBuild

build:
	"$(POWERSHELL)" -NoProfile -File scripts/local.ps1 build

check:
	"$(BASH)" scripts/docker-check.sh

go-test:
	"$(BASH)" scripts/docker-check.sh go-test $(ARGS)

fmt sync:
	"$(BASH)" scripts/docker-check.sh $@

# 旧目标绕过统一流程并在宿主机执行工具链，显式提示改用现行入口。
build-frontend dev-web:
	@echo "此旧目标已弃用，请使用 make build 或 make dev。"
	@exit 2
