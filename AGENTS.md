# AGENTS.md

本文件是 `mhxy` 仓库的协作规范，适用于所有 AI Agent 与开发者。开始任何任务前必须先阅读并遵守本文件。

## 强制规则

### 1. 每次修改都必须编辑本文件

- 任何代码、配置、依赖、构建、脚本或文档变更，都必须在同一次修改中编辑 `AGENTS.md`。
- 更新受影响的章节，并在文末“变更记录”追加一条记录（日期 + 变更摘要）。
- 没有更新本文件的改动视为未完成。

### 2. 禁止上传构建产物与可执行文件

- 禁止将 `bin/`、`dist/`、`release/` 目录，以及 `*.exe`、安装包、压缩包、动态库等文件提交或推送到 GitHub（包括 Git 仓库与 Releases）。完整列表见 `.gitignore` 和 `.githooks/lib/guard.sh`。
- 禁止使用 `git add -f`、`git commit --no-verify`、`git push --no-verify` 等方式绕过忽略规则或 Git hooks。
- 每个新环境首次使用必须启用仓库 hooks：

  ```powershell
  git config core.hooksPath .githooks
  ```

- 构建产物只保留在本地被忽略的目录（如 `bin/`）。
- 如需调整拦截列表，必须同时修改 `.gitignore`、`.githooks/lib/guard.sh`、本文件，并在变更记录中说明理由。

### 3. 配置与密钥统一管理

- 所有运行时配置、应用元数据与密钥统一放在仓库根目录 `config.yaml`。
- `config.yaml` 已被 Git 忽略，只存在于本地；禁止提交、上传，或在源码、文档、测试夹具、日志、提交信息中写入真实密钥。
- 提交到仓库的模板是 `config.example.yaml`，其中密钥字段必须为空或明显占位符。
- 新增配置项时同步更新：`config.go`（结构、校验、默认值）、`config.example.yaml`、本地 `config.yaml`、`README.md` 和本文件相关章节。
- 不要把配置分散到其他文件、硬编码常量或零散环境变量；唯一支持的环境变量是 `MHXY_CONFIG`，用于显式指定配置文件路径。
- `Config.Secrets` 禁止返回给前端、写入日志或绑定到 Wails 服务；`AppService` 只接收 `AppConfig`。
- `build/config.yml` 仅用于 Wails 构建与打包元数据（应用名、版本、包标识等），不属于运行时配置；发版时需与 `config.example.yaml` 保持一致。

## 项目概览

- 桌面客户端：Wails v3.1.0，Go 1.26+（当前开发环境 Go 1.27.5）
- 前端：Vue 3 + Vue Router 4 + TypeScript + Vite
- 客户端显示名：`梦幻西游助手`
- 模块路径 / 可执行文件 / 包标识：`github.com/shia404/mhxy` / `bin/mhxy.exe` / `com.shia404.mhxy`
- 版本与公司：`0.1.0` / `shia404`
- 默认页面为“物价管理 / 物价列表”；“系统设置”页面通过 `AppService.GetAppInfo()` 展示配置中的应用与运行环境信息。

## 目录结构

```text
.
├── AGENTS.md                  # 本文件：协作规范与变更记录
├── README.md                  # 使用说明
├── main.go                    # 加载配置、注册服务、创建窗口
├── config.go                  # 全局配置结构、查找、解析与校验
├── config_test.go             # 配置加载单元测试
├── config.example.yaml        # 可提交的全局配置模板（无密钥）
├── config.yaml                # 本地实际配置与密钥（被 Git 忽略）
├── appservice.go              # AppService 与 AppInfo
├── appservice_test.go         # AppService 单元测试
├── .gitignore                 # 构建产物与敏感文件忽略规则
├── .gitattributes             # 换行规范（hooks 强制 LF）
├── .githooks/
│   ├── lib/guard.sh           # 禁止提交/推送的路径判定
│   ├── pre-commit             # 提交前拦截
│   └── pre-push               # 推送前检查待推送提交
├── build/                     # Wails 各平台构建/打包资产
├── frontend/
│   ├── src/
│   │   ├── App.vue            # 应用外壳：侧边栏、面包屑、RouterView
│   │   ├── router/index.ts    # Hash 路由、默认路由与页面标题
│   │   ├── components/AppIcon.vue
│   │   ├── pages/             # PriceListPage / SyncHistoryPage / SystemSettingsPage
│   │   ├── main.ts
│   │   └── style.css          # 设计变量、布局、侧边栏、公共页面样式
│   ├── bindings/              # Wails 自动生成的 TypeScript 绑定（勿手改）
│   ├── public/favicon.svg
│   └── package.json
├── Taskfile.yml               # 顶层构建/开发任务
└── go.mod
```

## 全局配置

配置加载优先级：

1. 环境变量 `MHXY_CONFIG` 指定的文件（必须存在）
2. 当前工作目录 `config.yaml`
3. 可执行文件同目录 `config.yaml`
4. 可执行文件上级目录 `config.yaml`
5. 用户配置目录 `mhxy/config.yaml`（`os.UserConfigDir()`）

没有找到任何配置文件时使用内置默认值。文件存在但语法错误、包含未知字段、包含多个 YAML 文档或必填项为空时会明确报错。

当前配置项：

| 配置项 | 默认值 | 说明 |
| --- | --- | --- |
| `app.name` | `梦幻西游助手` | 应用显示名与窗口标题，必填非空；可执行文件名仍为 `mhxy` |
| `app.version` | `0.1.0` | 运行时展示的版本号，必填非空；需与 `build/config.yml` 同步 |
| `app.description` | `梦幻西游助手桌面客户端` | 应用描述 |
| `app.environment` | `development` | 运行环境，必填非空（如 `development` / `production`） |
| `secrets.api_key` | 空 | 预留密钥占位，接入具体服务时按需重命名或扩展 |
| `secrets.api_secret` | 空 | 预留密钥占位，接入具体服务时按需重命名或扩展 |

## 前端导航与页面

- 路由使用 `vue-router` 的 Hash 模式（`createWebHashHistory`），保证 Wails 生产构建下可直接刷新和切换。
- 侧边栏位于 `frontend/src/App.vue`：一级菜单“物价管理”（可折叠）下包含“物价列表”“同步记录”“系统设置”三个二级菜单。
- 路由与页面：

| 页面 | 路由 | 状态 |
| --- | --- | --- |
| 物价列表（默认） | `/price-management/list` | 页面骨架与空状态，待接入业务 |
| 同步记录 | `/price-management/sync-history` | 页面骨架与空状态，待接入业务 |
| 系统设置 | `/price-management/settings` | 展示 `AppService.GetAppInfo()` 的真实运行信息 |

- `/`、`/price-management` 及未知路由统一重定向到 `/price-management/list`；浏览器标题由路由 `meta.title` 生成。
- `AppInfo` 当前包含：`name`、`version`、`environment`、`goVersion`、`wailsVersion`、`os`、`arch`；不得加入密钥字段。

## 常用命令

```powershell
wails3 dev                              # 开发模式
wails3 build                            # 生产构建，输出 bin/mhxy.exe
wails3 generate bindings -ts -i         # 重新生成前端类型绑定
go vet ./...                            # Go 静态检查
go test ./...                           # Go 测试（需 frontend/dist 已存在）
cd frontend; npm run typecheck          # 前端类型检查
wails3 task common:update:build-assets  # 同步 build/config.yml 到构建资产
git config core.hooksPath .githooks     # 启用防误传与敏感文件 hooks
```

## 开发约定

- Go 代码保持 `gofmt` 格式化；后端并发任务使用 goroutine、channel 和 `context`，不要把耗时阻塞操作放在 UI 线程逻辑中。
- 新增后端能力：在服务结构体上添加导出方法，在 `main.go` 注册服务并注入配置，然后运行 `wails3 generate bindings -ts -i` 或直接 `wails3 build`。
- 不要把完整 `Config`、`SecretsConfig` 或任何密钥作为 Wails 服务方法的返回值；只暴露前端确实需要的非敏感数据。
- 前端使用 Vue 3 `<script setup lang="ts">`；绑定文件由 Wails 生成，禁止手动修改 `frontend/bindings/`。
- 新增页面：在 `frontend/src/pages/` 创建页面组件，在 `frontend/src/router/index.ts` 注册路由并设置 `meta.title`，同时更新侧边栏菜单、本文件与 README。
- 菜单与页面骨架必须保持可访问性（语义化导航、`aria-current`、`aria-expanded`、键盘焦点样式）；不引入未使用的 UI 组件库。
- 新增或修改配置加载逻辑时必须补充/更新 `config_test.go`；修改服务时同步更新 `appservice_test.go`。
- 应用图标仍为模板默认图标，替换时更新 `build/appicon.png` 并同步生成各平台图标。

## 修改流程与完成前检查

1. 阅读本文件并查看 `git status`。
2. 实施变更；如涉及配置，同步更新 `config.go`、`config.example.yaml`、本地 `config.yaml`、文档与本文件。
3. 编辑 `AGENTS.md` 受影响章节，并在“变更记录”追加记录。
4. 按影响范围运行：`go vet ./...`、`go test ./...`、`cd frontend; npm run typecheck`、`wails3 build`。
5. 执行 `git status --short --ignored`，确认没有构建产物、`config.yaml` 或 `.env` 被暂存；必要时用 `git check-ignore -v bin/mhxy.exe config.yaml` 复核。
6. 除非用户明确要求，否则不要提交或推送；提交时 hooks 必须启用且通过，禁止绕过。

## 变更记录

| 日期 | 变更 |
| --- | --- |
| 2026-12-22 | 初始化 Wails v3.1.0 + Vue 3 + TypeScript 基础脚手架，新增 `AppService.GetAppInfo()` 与状态首页。 |
| 2026-12-22 | 新增 `AGENTS.md`、全局 YAML 配置（`config.yaml` / `config.example.yaml` / `config.go`）与 Git hooks 防误传规则。 |
| 2026-12-22 | 客户端显示名改为“梦幻西游助手”；新增左侧“物价管理”一级菜单及“物价列表 / 同步记录 / 系统设置”二级页面（Vue Router Hash 路由）；`AppInfo` 新增 `environment` 字段，系统设置页展示真实运行信息。 |
