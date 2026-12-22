# mhxy

基于 **Wails v3 + Vue 3 + TypeScript** 的桌面客户端基础脚手架。Go 后端通过 Wails 服务向 Vue 前端暴露类型安全的方法，适合承载需要并发处理的桌面应用。

当前首页会调用 Go 的 `AppService.GetAppInfo()`，展示应用名称、版本、Go 版本、Wails 版本和运行平台，用来验证前后端通信是否正常。

> 协作规范见 [AGENTS.md](AGENTS.md)。每次修改项目都必须同步编辑 `AGENTS.md` 并在“变更记录”中追加记录。

## 技术栈

- **后端**：Go + Wails v3.1.0
- **前端**：Vue 3 + TypeScript + Vite
- **构建**：Wails Taskfile（内嵌 Task 运行器）

## 环境要求

- Go 1.26 或更高版本
- Node.js 与 npm
- Windows 需要 WebView2 Runtime（Windows 11 通常已内置）
- Wails v3 CLI：

```powershell
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
wails3 doctor
```

## 首次使用

```powershell
# 1. 创建本地全局配置（已存在则跳过）
Copy-Item config.example.yaml config.yaml

# 2. 启用仓库自带的防误传 Git hooks（每个新环境都需要执行）
git config core.hooksPath .githooks

# 3. 启动开发模式
wails3 dev
```

## 全局配置

运行时配置、应用元数据和密钥统一放在根目录的 `config.yaml`：

- `config.yaml`：本地实际配置，**已被 `.gitignore` 忽略**，可以填写真实密钥，禁止提交或上传。
- `config.example.yaml`：提交到仓库的无密钥模板，密钥字段保持为空。
- `build/config.yml`：仅用于 Wails 构建、打包和平台资产，不属于运行时配置。

模板内容：

```yaml
app:
  name: "mhxy"
  version: "0.1.0"
  description: "mhxy desktop client"
  environment: "development"

secrets:
  api_key: ""
  api_secret: ""
```

配置加载顺序：

1. 环境变量 `MHXY_CONFIG` 指定的文件（显式指定时必须存在）
2. 当前工作目录 `config.yaml`
3. 可执行文件同目录 `config.yaml`
4. 可执行文件上级目录 `config.yaml`
5. 用户配置目录 `mhxy/config.yaml`

未找到任何配置文件时使用内置默认值；YAML 格式错误、未知字段、多个 YAML 文档或必填项为空时会报错并阻止启动。

配置规则：

- 新增配置项时，同步更新 `config.go`、`config.example.yaml`、本地 `config.yaml`、`AGENTS.md` 和本文件。
- `secrets` 仅在 Go 后端读取，禁止打印日志、返回给前端或通过 Wails 绑定暴露。
- `app.version` 需与 `build/config.yml`、`build/windows/info.json` 保持一致；修改 `build/config.yml` 后运行 `wails3 task common:update:build-assets` 同步各平台资产。

## 构建产物与安全规则

- 禁止将 `bin/`、`dist/`、`release/` 目录，以及可执行文件、安装包、压缩包、动态库上传到 GitHub（包括 Git 仓库与 Releases）。
- 禁止使用 `git add -f`、`--no-verify` 等方式绕过限制。
- `.gitignore` 会在默认情况下忽略构建产物、本地配置和密钥文件。
- `.githooks/` 提供两层校验：
  - `pre-commit`：阻止暂存可执行文件、安装包、构建目录、`config.yaml`、`.env` 等敏感文件。
  - `pre-push`：检查所有待推送提交，发现历史中包含禁止上传的文件时阻止推送。
- 启用 hooks：`git config core.hooksPath .githooks`。
- `build/` 中的 Wails 构建配置和图标属于源码资产，需要正常提交；只忽略其中的构建输出目录。

## 常用命令

```powershell
# 开发模式（前端热更新，Go 代码变更自动重建）
wails3 dev

# 生产构建，产物为 bin/mhxy.exe（已被忽略，禁止上传）
wails3 build

# 生成前端类型绑定（dev/build 也会自动执行）
wails3 generate bindings -ts -i

# Go 检查与测试（需要 frontend/dist 已存在，可先执行 wails3 build）
go vet ./...
go test ./...

# 前端检查
cd frontend
npm run typecheck
npm run build

# 检查忽略规则是否生效
git check-ignore -v bin/mhxy.exe config.yaml
```

> 打包 Windows 安装包需要额外安装 NSIS，执行 `wails3 package`；安装包同样禁止提交或上传到 GitHub。

## 项目结构

```text
.
├── AGENTS.md                  # 协作规范、开发约定与变更记录
├── README.md
├── main.go                    # 加载配置、注册服务、创建窗口
├── config.go                  # 全局配置结构、查找、解析与校验
├── config_test.go             # 配置加载测试
├── config.example.yaml        # 可提交的全局配置模板（无密钥）
├── config.yaml                # 本地配置与密钥（被忽略，禁止提交）
├── appservice.go              # AppService 与 AppInfo
├── appservice_test.go
├── .gitignore
├── .gitattributes
├── .githooks/
│   ├── lib/guard.sh           # 禁止提交/推送的路径判定
│   ├── pre-commit
│   └── pre-push
├── build/                     # Wails 构建/打包配置与图标资源
├── frontend/
│   ├── src/
│   │   ├── App.vue            # 首页：调用 Go 服务并展示状态
│   │   ├── main.ts
│   │   └── style.css
│   ├── bindings/              # Wails 生成的 TypeScript 绑定（勿手改）
│   ├── public/favicon.svg
│   └── package.json
├── Taskfile.yml
└── go.mod
```

## 新增后端能力

1. 如需要新配置项，先更新 `config.go`、`config.example.yaml`、本地 `config.yaml` 和 `AGENTS.md`。
2. 在服务结构体上添加导出方法，并在 `main.go` 中注册服务、注入所需配置（不要把 `Secrets` 暴露给前端）。
3. 执行 `wails3 generate bindings -ts -i`（或直接运行 `wails3 dev` / `wails3 build`）。
4. 在 `frontend/src` 中从生成的绑定模块导入并调用：

```ts
import { AppService } from '../bindings/github.com/shia404/mhxy'

const info = await AppService.GetAppInfo()
```

后台并发任务可以使用 goroutine、channel 和 `context`；需要把进度推送到界面时，使用 Wails 的事件机制（`application.RegisterEvent` + `app.Event.Emit`），避免在 goroutine 中直接操作界面。

## 应用元数据

| 字段 | 值 | 来源 |
| --- | --- | --- |
| 应用名 | `mhxy` | `config.yaml` 的 `app.name`，缺省为内置默认值 |
| 版本 | `0.1.0` | `config.yaml` 的 `app.version`，需与 `build/` 元数据同步 |
| 公司 | `shia404` | `build/config.yml` |
| 包标识 | `com.shia404.mhxy` | `build/config.yml` |

替换应用图标时更新 `build/appicon.png`，再执行构建或 `wails3 task common:generate:icons` 生成各平台图标。
