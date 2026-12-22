# mhxy

基于 **Wails v3 + Vue 3 + TypeScript** 的桌面客户端基础脚手架。Go 后端通过 Wails 服务向 Vue 前端暴露类型安全的方法，适合承载需要并发处理的桌面应用。

当前首页会调用 Go 的 `AppService.GetAppInfo()`，展示应用版本、Go 版本、Wails 版本和运行平台，用来验证前后端通信是否正常。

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

## 常用命令

```powershell
# 开发模式（前端热更新，Go 代码变更自动重建）
wails3 dev

# 生产构建，产物为 bin/mhxy.exe
wails3 build

# 生成前端类型绑定（dev/build 也会自动执行）
wails3 generate bindings -ts -i

# 前端检查
cd frontend
npm run typecheck
npm run build

# Go 测试（需要 frontend/dist 已存在，可先执行一次 wails3 build 或前端构建）
go test ./...
```

> 打包 Windows 安装包需要额外安装 NSIS，执行 `wails3 package`；当前基础阶段只要求 `wails3 build` 可用。

## 项目结构

```text
.
├── main.go                  # Wails 应用入口、服务注册、窗口配置
├── appservice.go            # AppService 与 AppInfo 模型
├── appservice_test.go       # AppService 单元测试
├── build/                   # 各平台构建/打包配置与图标资源
├── frontend/
│   ├── src/
│   │   ├── App.vue          # 首页：调用 Go 服务并展示状态
│   │   ├── main.ts
│   │   └── style.css
│   ├── bindings/            # 由 Go 代码生成的 TypeScript 绑定（勿手动修改）
│   ├── public/favicon.svg
│   └── package.json
├── Taskfile.yml             # 顶层构建/开发任务
└── go.mod                   # 模块：github.com/shia404/mhxy
```

## 新增后端能力

1. 在 `main.go` 中通过 `application.NewService(...)` 注册服务，或在已有服务上添加首字母大写的导出方法。
2. 执行 `wails3 generate bindings -ts -i`（或直接运行 `wails3 dev`）。
3. 在 `frontend/src` 中从生成的绑定模块导入并调用：

```ts
import { AppService } from '../bindings/github.com/shia404/mhxy'

const info = await AppService.GetAppInfo()
```

后台并发任务可以使用 goroutine、channel 和 `context`；需要把进度推送到界面时，使用 Wails 的事件机制（`application.RegisterEvent` + `app.Event.Emit`），避免在 goroutine 中直接操作界面。

## 应用元数据

当前占位元数据：

| 字段 | 值 |
| --- | --- |
| 应用名 | `mhxy` |
| 版本 | `0.1.0` |
| 公司 | `shia404` |
| 包标识 | `com.shia404.mhxy` |

版本号目前在以下位置保持一致：`appservice.go` 中的 `appVersion`、`build/config.yml` 的 `info.version`、`build/windows/info.json`。修改 `build/config.yml` 后可执行 `wails3 task common:update:build-assets` 同步构建资源。
