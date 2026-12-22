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

- 构建产物只保留在本地被忽略的位置（如项目根目录的 `mhxy.exe` 和 `bin/`），严禁提交或上传。
- 如需调整拦截列表，必须同时修改 `.gitignore`、`.githooks/lib/guard.sh`、本文件，并在变更记录中说明理由。

### 3. 配置与密钥统一管理

- 所有运行时配置、应用元数据与密钥统一放在仓库根目录 `config.yaml`。
- `config.yaml` 已被 Git 忽略，只存在于本地；禁止提交、上传，或在源码、文档、测试夹具、日志、提交信息中写入真实密钥。
- 提交到仓库的模板是 `config.example.yaml`，其中密钥字段必须为空或明显占位符。
- 新增配置项时同步更新：`config.go`（结构、校验、默认值）、`config.example.yaml`、本地 `config.yaml`、`README.md` 和本文件相关章节。
- 不要把配置分散到其他文件、硬编码常量或零散环境变量；唯一支持的环境变量是 `MHXY_CONFIG`，用于显式指定配置文件路径。
- 为支持独立 exe 分发，`wails3 build` 的 `embed:config` 步骤可由 `cmd/embed-config` 读取本地 `config.yaml` 生成被 Git 忽略的 `config.embedded.local.go`（base64 编码的配置/密钥，仅带 `production` 构建标签编译进 exe）；`config.embedded.local.go` 必须被 `.gitignore` 与 `.githooks/lib/guard.sh` 拦截，严禁提交。该独立 exe 内含敏感配置，只能手动发给可信对象，仍禁止提交或上传到 GitHub / Releases。没有 `config.yaml` 时生成器会删除该文件并禁用内置配置。
- 所有密钥只放在 `Config.Secrets`：`secrets.deepseek_api_key`、`secrets.feishu_app_secret`。禁止把完整 `Config`、`SecretsConfig` 或任何密钥返回给前端、写入日志或输出到错误消息；`AppService` 只接收 `AppConfig`，`SyncService.GetOverview()` 只返回是否已配置的布尔值和模型/表名等非敏感信息（物价列表所需的 `bitableUrl` 非密钥）。
- `config.example.yaml` 与所有测试只能使用占位符/假密钥。
- `build/config.yml` 仅用于 Wails 构建与打包元数据（应用名、版本、包标识等），不属于运行时配置；发版时需与 `config.example.yaml` 保持一致。

### 4. 客户端按区服分表并按唯一索引合并价格

- 每张截图左上角都会显示区服名称（如 `畅玩服-梦幻西游`），DeepSeek 需读取并返回顶层 `server` 字段。目标飞书多维表格数据表名直接等于该区服名；每个区服一张独立数据表，字段结构完全一致。原有“上传记录”表不迁移、不删除，作为历史保留。
- 若该区服的数据表尚不存在，客户端运行时自动按标准 11 字段结构创建该区服表，并更新“唯一索引”公式字段以触发公式计算；不得删除或修改其他已有数据表/字段/记录。
- 每张区服表中每个 `唯一索引`（物品名称+等级+物品详情）只保留一行。客户端每次同步会读取该区服表记录：已存在唯一索引时通过 `records/batch_update` 只更新四项价格字段（摊位售卖最低价/最高价、摊位收购最低价/最高价）以及截图时间、批次ID；不存在时通过 `records/batch_create` 新增一行。
- 普通摊位（`normal`）只更新摊位售卖最低价/最高价；收购摊位（`buying`）只更新摊位收购最低价/最高价；未知摊位不更新任何价格字段。最低价取历史与新识别金额的最小值，最高价取最大值。
- 如果某次截图未识别出区服，客户端必须中止上传并标记识别失败，禁止猜测或回退写入其他表。
- 客户端禁止删除线上记录、禁止修改物品名称/物品详情/等级等其他字段，禁止批量恢复用户删除的数据；用户在飞书中手动删除记录后，客户端不会在启动时补回，只有之后重新识别到该物品时才会按新价格重新创建。
- 成功同步的批次不得再次上传；只有 `upload_failed` 批次允许用户在“同步记录”中手动重试一次/多次，重试使用批次保存的区服名和同一规则幂等重算最低/最高价。
- 启动时不得自动补传历史批次，不得自动修复被改/删的字段或公式字段。

### 5. 每次修改后必须在项目根目录生成最新 exe

- 每次完成任何代码、配置、依赖、构建、脚本或文档修改后，都必须重新执行生产构建，并确保项目根目录存在与当前代码对应的最新 `mhxy.exe`。
- 标准命令为 `wails3 build`：顶层 `Taskfile.yml` 会在 Windows 构建完成后自动把 `bin/mhxy.exe` 复制为项目根目录的 `mhxy.exe`。如果自动复制缺失或失败，必须手动执行 `Copy-Item -LiteralPath bin\mhxy.exe -Destination mhxy.exe -Force` 补齐。
- 完成前必须验证根目录 `mhxy.exe` 存在、可启动，且修改时间不早于本次改动；最终回复中说明已生成根目录 `mhxy.exe`。
- 根目录 `mhxy.exe` 是本地构建产物，已被 `.gitignore` 的 `*.exe` 忽略，仍严禁提交或上传到 GitHub。
- 仅修改文档时也必须重新构建，确保根目录 `mhxy.exe` 不落后于当前工作区。

## 项目概览

- 桌面客户端：Wails v3.1.0，Go 1.26+（当前开发环境 Go 1.27.5）
- 前端：Vue 3 + Vue Router 4 + TypeScript + Vite
- 客户端显示名：`梦幻西游助手`
- 模块路径 / 可执行文件 / 包标识：`github.com/shia404/mhxy` / 根目录 `mhxy.exe`（最新构建产物，另有 `bin/mhxy.exe`）/ `com.shia404.mhxy`
- 版本与公司：`0.1.0` / `shia404`
- 核心能力：
  - 全局快捷键（默认 `Ctrl+Shift+S`）截取触发时的前台活动窗口完整画面；前台为助手自身时拒绝截图并记录提示。快捷键可在“系统设置”中录入修改，保存后立即重新注册并写回本地 `config.yaml`。
  - 通过 DeepSeek 视觉模型 `deepseek-flash` 识别截图中的区服（忽略窗口标题固定开头 `梦幻西游 ONLINE`，规范化为 `平台-服务器`）、摊位类型（普通摊位/收购摊位/未知摊位）、物品名称、物品详情（通用提取部位、类型、属性等附加信息，如打造书对应的“头盔”“项链”）、等级、金额。
  - 按识别到的区服名自动选择飞书多维表格数据表（如 `畅玩服-梦幻西游`），每个区服数据独立；区服表不存在时客户端自动按 11 字段标准结构创建。
  - 每个区服表内按 `唯一索引`（物品名称+等级+物品详情）只保留一行；普通摊位更新摊位售卖最低价/最高价，收购摊位更新摊位收购最低价/最高价，同时更新截图时间与批次ID。
  - 数据表首列为公式字段“唯一索引”，并保存物品名称、物品详情、等级、四项价格区间（售卖/收购最低最高价）、截图时间、批次ID 与记录序号；旧的逐条历史价格公式字段已移除。
  - 截图后在桌面右下角显示系统级同步弹窗：包含截图缩略图、区服、物品数量与同步状态，完成后 3 秒自动关闭，不抢占游戏焦点。
  - 点击主窗口右上角关闭按钮（或 Alt+F4）时隐藏到系统托盘而不退出进程；左键单击托盘图标恢复主窗口，右键菜单选择“退出”才真正结束进程。
  - 本地 SQLite 保存识别与同步历史（默认 `%AppData%\mhxy\history.db`），包含区服字段。
- 默认页面为“物价管理 / 物价列表”；“同步记录”展示本地历史，“系统设置”展示快捷键与同步配置状态；客户端界面不展示技术栈、后端运行环境版本等技术类信息。

## 目录结构

```text
.
├── AGENTS.md                  # 本文件：协作规范与变更记录
├── README.md                  # 使用说明
├── main.go                    # 加载配置、组装服务、注册快捷键与窗口
├── config.go                  # 全局配置结构、查找、解析与校验
├── config_write.go            # 仅更新截图快捷键并保留其他字段/注释/密钥
├── config_embedded.go         # 独立 exe 内置配置解析（production 构建 fallback）
├── config_test.go             # 配置单元测试
├── config_write_test.go       # 快捷键写回配置测试
├── config.example.yaml        # 可提交的全局配置模板（无密钥）
├── config.yaml                # 本地实际配置与密钥（被 Git 忽略，禁止提交）
├── config.embedded.local.go   # 构建时生成的本地内置配置（被忽略，禁止提交；仅 production tag）
├── mhxy.exe                   # 最近一次构建的根目录 exe（被 Git 忽略，禁止提交/上传）
├── appservice.go              # AppService 与 AppInfo
├── syncservice.go             # Wails SyncService、历史视图、同步事件
├── syncservice_test.go        # 同步服务视图与密钥不泄露测试
├── toastservice.go            # 桌面右下角置顶弹窗窗口、状态事件与 3 秒自动关闭
├── tray.go                    # 系统托盘图标、关闭隐藏到托盘与右键退出菜单
├── cmd/
│   ├── embed-config/          # 从本地 config.yaml 生成本地忽略的内置配置 Go 文件
│   └── feishu-setup/          # 一次性检查/按区服名预建或补齐数据表、更新唯一索引公式的工具
├── internal/
│   ├── deepseek/              # DeepSeek 视觉识别请求、提示词、JSON 解析（含区服 server）
│   ├── feishu/                # token 缓存、Bitable 数据表/字段/记录 API、按区服自动建表与模板
│   ├── history/               # SQLite 同步历史存储（含区服）
│   ├── screenshot/            # Windows 前台窗口截图 + 非 Windows stub
│   ├── syncer/                # 截图→识别→上传流水线、队列与手动重试
│   └── thumbnail/             # 截图缩略图内存缩放（JPEG data URL）
├── .gitignore                 # 构建产物与敏感文件忽略规则
├── .gitattributes             # 换行规范（hooks 强制 LF）
├── .githooks/
│   ├── lib/guard.sh           # 禁止提交/推送的路径判定
│   ├── pre-commit             # 提交前拦截
│   └── pre-push               # 推送前检查待推送提交
├── build/                     # Wails 各平台构建/打包资产
├── frontend/
│   ├── src/
│   │   ├── App.vue            # 应用外壳、侧边栏、面包屑、全局同步提示
│   │   ├── router/index.ts    # Hash 路由、默认路由与页面标题
│   │   ├── components/AppIcon.vue
│   │   ├── pages/
│   │   │   ├── PriceListPage.vue          # 飞书多维表格处理说明页
│   │   │   ├── SyncHistoryPage.vue        # 本地同步历史、明细与失败重试
│   │   │   ├── SystemSettingsPage.vue     # 运行信息 + 快捷键 + 同步配置状态
│   │   │   └── ToastNotificationPage.vue  # 右下角系统级同步弹窗页面（缩略图/区服/数量）
│   │   ├── main.ts
│   │   └── style.css
│   ├── bindings/              # Wails 自动生成的 TypeScript 绑定（勿手改）
│   ├── public/favicon.svg
│   └── package.json
├── Taskfile.yml
└── go.mod
```

## 全局配置

配置加载优先级：

1. 环境变量 `MHXY_CONFIG` 指定的文件（必须存在）
2. 当前工作目录 `config.yaml`
3. 可执行文件同目录 `config.yaml`
4. 可执行文件上级目录 `config.yaml`
5. 用户配置目录 `mhxy/config.yaml`（`os.UserConfigDir()`）

没有找到任何配置文件时：若 production 构建包含由本地 `config.yaml` 生成的内置配置，则使用内置配置；否则使用内置默认值。存在配置文件时仍以配置文件为准。文件存在但语法错误、包含未知字段、包含多个 YAML 文档或必填项为空时会明确报错。修改快捷键且配置文件不存在时，创建的配置文件基于当前生效的默认/内置配置，保留内置的密钥与地址。

| 配置项 | 默认值 | 说明 |
| --- | --- | --- |
| `app.name` | `梦幻西游助手` | 应用显示名与窗口标题，必填非空；可执行文件名仍为 `mhxy` |
| `app.version` | `0.1.0` | 运行时展示的版本号；需与 `build/config.yml` 同步 |
| `app.description` | `梦幻西游助手桌面客户端` | 应用描述 |
| `app.environment` | `development` | 运行环境，必填非空 |
| `screenshot.hotkey` | `Ctrl+Shift+S` | Wails 全局快捷键语法，必填非空；可在“系统设置”中录入修改并立即写回该字段，保存失败会恢复旧快捷键；需避免与游戏或其他软件冲突 |
| `deepseek.base_url` | `https://api.deepseek.com` | DeepSeek OpenAI 兼容接口地址，必须是合法 http(s) URL |
| `deepseek.model` | `deepseek-flash` | 支持图片输入的视觉模型 |
| `deepseek.timeout_seconds` | `90` | 单次 DeepSeek 请求超时秒数，必须大于 0 |
| `feishu.app_id` | 空 | 飞书自建应用 App ID（本地配置填写） |
| `feishu.bitable_url` | 空 | 目标飞书多维表格地址（支持 `/base/` 或 `/wiki/` 多维表格链接；数据表名直接使用截图识别到的区服名；本地配置填写） |
| `storage.history_db` | 空 | 空则使用 `<用户配置目录>/mhxy/history.db`，也可填写本地路径 |
| `secrets.deepseek_api_key` | 空 | DeepSeek API Key，仅本地 `config.yaml` 填写 |
| `secrets.feishu_app_secret` | 空 | 飞书 App Secret，仅本地 `config.yaml` 填写 |

`Config.DeepSeekConfigured()` 与 `Config.FeishuConfigured()` 只检查必填项是否非空；缺失时客户端仍可启动，只在触发同步或重试时返回明确错误。

## 前端导航与页面

- 路由使用 `vue-router` 的 Hash 模式（`createWebHashHistory`）。
- 侧边栏位于 `frontend/src/App.vue`：一级菜单“物价管理”（可折叠）下包含“物价列表”“同步记录”“系统设置”。

| 页面 | 路由 | 当前功能 |
| --- | --- | --- |
| 物价列表（默认） | `/price-management/list` | 说明页：显示 `feishu.bitable_url` 飞书多维表格地址，可直接点击在默认浏览器打开；按区服独立数据表，客户端不上拉/展示线上汇总 |
| 同步记录 | `/price-management/sync-history` | 读取本地历史；展示区服、目标数据表、状态、识别物品表、错误/警告；`upload_failed` 批次可手动重试 |
| 系统设置 | `/price-management/settings` | 快捷键录入/修改 + 识别服务/飞书同步配置状态（不展示技术栈、Go/Wails 版本、运行平台等运行环境技术信息） |

- 右下角同步弹窗是独立的 Wails 无边框置顶隐藏窗口（URL `/?toast=1`，页面 `ToastNotificationPage.vue`），不显示任务栏图标且不抢占焦点；`ToastService` 暴露 `GetState()` 供弹窗初始化，并通过 `toast:updated` 事件推送状态。
- `SyncService` 在 `publish()` 中将同步事件同时转发给 `ToastService`，最终状态（`synced` / `*_failed` / `no_items`）后停留 3 秒自动隐藏弹窗。

- `/`、`/price-management` 及未知路由重定向到 `/price-management/list`；标题由路由 `meta.title` 生成。
- `AppInfo` 字段：`name`、`version`、`environment`、`goVersion`、`wailsVersion`、`os`、`arch`；客户端界面不展示这些运行环境/技术栈信息，AppService 仅保留兼容接口。
- `SyncService` 暴露方法仅限：`GetOverview()`、`GetHistory()`、`RetryUpload(batchID)`、`UpdateHotkey(hotkey)`；`SyncOverview` 返回非敏感的 `bitableUrl` 供物价列表展示和打开（不包含密钥）。
- 同步状态事件 `sync:updated` 通过 `application.RegisterEvent[SyncUpdateEvent]` 注册；`App.vue` 监听后显示全局提示（toast），`SyncHistoryPage.vue` 监听后自动刷新；事件包含 `server` 与 `targetTable`。
- 快捷键更新成功后通过 `hotkey:updated`（`HotkeyUpdatedEvent{Hotkey}`）通知前端；`App.vue` 更新侧边栏显示的快捷键并提示，系统设置页重新读取 `GetOverview()`。
- 前端事件监听必须在 `onUnmounted` 中取消，避免路由切换造成重复监听。

## 系统托盘与窗口关闭

- 应用启动时通过 `tray.go` 的 `setupMainWindowTray` 创建系统托盘图标，图标使用内嵌的 `build/appicon.png`，悬停提示为 `app.name`。
- 主窗口通过 `RegisterHook(events.Windows.WindowClosing, ...)` 拦截关闭事件：点击右上角 × 或按 Alt+F4 时取消默认关闭并调用 `Hide()` 将窗口隐藏到系统托盘，不退出进程；隐藏后全局快捷键、截图队列与同步功能继续运行，右下角同步弹窗不受影响。
- 左键单击托盘图标显示并聚焦主窗口（最小化时恢复）；右键单击托盘图标显示菜单，包含“显示主窗口”和“退出”。
- 只有点击托盘菜单的“退出”才调用 `app.Quit()` 真正结束进程，并触发 `OnShutdown` 关闭本地数据库与流水线。

### 快捷键修改流程

1. “系统设置”页点击“录入快捷键”后，在全局 `keydown` 捕获监听中读取按键组合并生成 Wails 快捷键字符串（如 `Ctrl+Shift+S`、`F8`）。支持字母/数字、方向键、Home/End/Page Up/Page Down、Space、Tab、Enter、Backspace、Delete、F1–F24 等；使用字母/数字等普通键时必须至少包含 Ctrl/Alt/Shift 修饰键；Esc 取消录入。
2. 点击“保存快捷键”调用 `SyncService.UpdateHotkey(newHotkey)`。后端按顺序执行：注销旧快捷键 → 注册新快捷键 → 原子写回 `config.yaml` 的 `screenshot.hotkey` → 更新内存配置 → 发送 `hotkey:updated`。
3. 如果新快捷键语法无效、已被其他程序占用或写配置失败：后端恢复旧快捷键（若原先已注册）、不改变内存/文件中的旧配置，并返回可读错误；写入配置失败时还会注销刚注册的新快捷键。
4. `saveHotkey` 只修改 `screenshot.hotkey`，保留 YAML 其他字段、注释和密钥；配置文件不存在时在默认写入路径创建仅含默认值的新配置。`LoadConfigWithPath()` 返回本次配置实际来源路径，供运行时写回使用。
5. 用户也可以直接编辑 `config.yaml` 的 `screenshot.hotkey`，但手动编辑需重启应用后生效。

## 截图识别与同步流程

1. 热键触发（Wails `GlobalShortcutManager`，回调在独立 goroutine）→ 立即截取当前前台窗口，然后进入后台队列串行处理。
2. Windows 截图（`internal/screenshot`）：
   - 校验前台窗口有效、未最小化；如果属于当前进程（助手自身）则返回提示，不调用 OCR。
   - 优先 `PrintWindow(PW_RENDERFULLCONTENT)` 截取整个窗口；若返回空白则回退为只截取该窗口边界的 GDI 屏幕区域，不保存整屏。
   - 非 Windows 返回暂不支持。
3. 截图 PNG 仅在内存中发送给 DeepSeek，不长期保存原图。
4. DeepSeek（`internal/deepseek`）：`POST /chat/completions`，`model=deepseek-flash`，base64 data URL，`detail=original`，`response_format=json_object`，`thinking=disabled`；瞬时错误、空内容或非法 JSON 自动重试一次；401/403/400 不重试。提示词要求识别窗口标题/左上角区服信息：固定开头 `梦幻西游 ONLINE` 不是区服必须忽略，只提取其后的“平台[服务器]”并规范化为“平台-服务器”写入顶层 `server`（如 `畅玩服[建邺城]` → `畅玩服-建邺城`），禁止输出 `梦幻西游 ONLINE`、完整窗口标题或角色名；不做本地 OCR/窗口标题解析。先判断主物品再提取详情，包含收购摊位只显示详情时的归类规则与正反例：普通召唤兽技能名（如夜战/吸血/偷袭）归为 `魔兽要诀`，明确显示或带“高级”前缀的技能归为 `高级魔兽要诀` 且详情完整保留“高级”（如 `高级必杀`）；同时提示制造指南书/上古锻造图策等带部位/类型详情的物品按同样思路判断。装备类物品（武器、头盔、项链、铠甲、腰带、鞋子、灵饰等）摊位通常不显示等级，提示词要求 AI 按装备名称、图标造型与颜色、装备等级规律和游戏知识推断并返回整数等级，不能留空或填 0；只有无等级物品才留空。解析层不做硬编码技能到主物品的映射，仅做通用清洗与校验。
5. 解析校验：区服 `server` 仅做格式整理（清理空白、去掉误带的 `梦幻西游 ONLINE` 前缀/括号/角色尾段、将 `平台[服务器]` 规范为 `平台-服务器`，缺失则识别失败中止上传；识别本身完全由 AI 完成，不做本地 OCR）；摊位类型映射 `normal`/`buying`/`unknown`；提示词要求忽略物品图标左上角的数量/堆叠数字（不输出数量、不按数量重复列出物品），解析时再清洗误带入物品名称的前导数量（如 `98 制造指南书` → `制造指南书`，保留 `70级制造指南书` 这类非数量前缀）并忽略纯数字的物品详情；物品详情通用提取截图中的部位、类型、属性等附加信息（如打造书的“头盔”“项链”），无则为空字符串并清理空白/限制长度；等级转整数，缺失/空字符串/`0`/`0级` 统一视为无等级（内部 `level=0`），上传时等级字段留空，不写入 0；金额支持 `万/萬/亿/億/w/W` 换算为整数游戏币；同一次识别结果内按 **摊位类型 + 物品名称 + 物品详情 + 等级 + 金额** 去重（保留首条，合并数量写入识别提示），不同价格或不同详情/等级保留；无效条目跳过并写入警告；无有效物品不上传。
6. 截图在内存中生成缩略图（`internal/thumbnail`，JPEG data URL），并通过独立置顶弹窗展示截图缩略图、区服、物品数量与同步状态；结果保存到本地历史后，按区服名查找或自动创建对应区服数据表，再按唯一索引读取该表、调用 `records/batch_update` 更新已有行的四项价格字段/截图时间/批次ID，并用 `records/batch_create` 为缺失唯一索引新增行；成功后把 `table_id:record_id,...` 写入 `remote_range`；任何失败都在历史中保留错误信息。最终状态停留 3 秒后自动隐藏弹窗。

## 飞书多维表格与价格聚合规范

- 客户端通过 `tenant_access_token` 调用飞书 Bitable API，token 在内存中缓存并在临近过期或 token 失效错误时刷新。
- 目标地址由 `feishu.bitable_url` 配置，支持 `/base/<app_token>`、`/wiki/<node_token>`（该 token 可直接作为 Bitable app_token 使用，无需 wiki 权限）与 `/bitable/<app_token>`；`/sheets/` 电子表格地址会被拒绝。
- 所需飞书应用权限：`bitable:app`（查看、评论、编辑和管理多维表格）；应用需发布并获取目标多维表格的**可编辑**权限（只读权限会在建表/更新/新增记录时返回 403/91403）。
- 客户端运行时执行：按区服名在 `ListTables` 结果中查找目标数据表；若不存在则调用 `CreateTable` 按标准 11 字段创建该区服表，并调用 `UpdateField` 更新“唯一索引”公式字段以触发公式计算；随后执行 `ListRecords` → `BatchUpdateRecords`（`POST /open-apis/bitable/v1/apps/:app_token/tables/:table_id/records/batch_update`，每次最多 500 条，只更新已有唯一索引的四项价格字段/截图时间/批次ID）→ `BatchCreateRecords`（`POST /open-apis/bitable/v1/apps/:app_token/tables/:table_id/records/batch_create`，每次最多 500 条，为缺失唯一索引新增一行）。不得在运行时删除记录、修改已有其他表/字段或恢复用户删除的数据。
- 区服名称需通过 `ValidateTableName` 校验（非空、不超过 100 字符、不含 `/ \ ? * : [ ]`），校验通过后直接作为数据表名称。
- 多维表格在 Wiki 节点下时，使用的 `/wiki/<token>` 也直接传给 Bitable API；仅当 Bitable API 不再接受该 token 时才需要 `wiki:wiki:readonly` 额外解析（当前目标无需）。

### 区服数据表（每个区服一张单行价格表）

目标数据表名直接使用识别到的区服名（如 `畅玩服-梦幻西游`），每个区服一张结构完全一致的数据表；原有“上传记录”及历史备份表保留不动。每个 `唯一索引` 只保留一行，表格实际列顺序为：`唯一索引`、`物品名称`、`物品详情`、`等级`、`摊位售卖最低价`、`摊位售卖最高价`、`摊位收购最低价`、`摊位收购最高价`、`截图时间`、`批次ID`、`记录序号`。其中 `唯一索引` 为索引列（主字段，飞书不允许移动或替换索引列），是公式字段；有等级时内容为 `物品名称-等级级[-物品详情]`（如 `制造指南书-70级-头盔`）；无等级（等级为空）时为 `物品名称[-物品详情]`（如 `金柳露`、`制造指南书-头盔`）。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| 唯一索引 | 公式（主字段/索引列） | `IF([等级]>0,IF([物品详情]="",[物品名称]&"-"&[等级]&"级",[物品名称]&"-"&[等级]&"级"&"-"&[物品详情]),IF([物品详情]="",[物品名称],[物品名称]&"-"&[物品详情]))`，组合键为物品名称+等级(>0)+物品详情；无等级时不包含等级段 |
| 物品名称 | 文本 | 模型识别结果（如“制造指南书”） |
| 物品详情 | 文本 | 模型通用提取的部位、类型、属性等附加信息（如“头盔”），无则为空 |
| 等级 | 数字 | 整数；无等级时留空，不写入 0 |
| 摊位售卖最低价 | 数字 | 普通摊位（`normal`）历史最低金额；没有售卖记录时为空 |
| 摊位售卖最高价 | 数字 | 普通摊位（`normal`）历史最高金额；没有售卖记录时为空 |
| 摊位收购最低价 | 数字 | 收购摊位（`buying`）历史最低金额；没有收购记录时为空 |
| 摊位收购最高价 | 数字 | 收购摊位（`buying`）历史最高金额；没有收购记录时为空 |
| 截图时间 | 文本 | 最近一次更新该行的截图时间 `YYYY-MM-DD HH:mm:ss` |
| 批次ID | 文本 | 最近一次更新该行的截图批次 |
| 记录序号 | 自动编号 | 飞书自动递增，仅用于记录创建顺序 |

- 匹配维度严格为 **物品名称 + 等级 + 物品详情**（即 `唯一索引`），不包含摊位类型；物品详情为空时按空详情匹配。
- 客户端上传前按唯一索引归并同一批次中的多条识别项：普通摊位金额取最小/最大更新售卖最低/最高价，收购摊位金额取最小/最大更新收购最低/最高价；未知摊位不更新价格字段。与线上已有行合并时，最低价取 `min(原最低价, 新识别价格)`，最高价取 `max(原最高价, 新识别价格)`；字段原本为空时直接写入。
- 同一唯一索引在不同截图/时间出现时只更新同一行，不再新增重复行；用户手动修改价格区间或删除记录后，客户端不会自动修复/恢复，只会在之后重新识别到该物品时按规则创建或更新。
- 旧的“金额/摊位类型”以及历史/当前最低价、价格判定公式字段已移除；原有“上传记录”、历史备份及默认“数据表”等用户数据保持不变。
- 客户端运行时自动创建缺失的区服表时只使用 `UploadTableFields` 的标准 11 字段结构，不删除或覆盖任何已有内容；`feishu-setup apply <区服名>` 也可手动预建/补齐指定区服表，`feishu-setup upgrade-formulas <区服名>` 仅显式更新该表“唯一索引”公式字段定义，不改动记录数据。

### 多维表格模板初始化

- `go run ./cmd/feishu-setup inspect [表名]`：只读检查多维表格名称与数据表列表；提供表名时进一步显示该表字段与唯一索引公式。
- `go run ./cmd/feishu-setup apply <区服名>`：若指定区服的数据表不存在则按 `UploadTableFields` 顺序一次创建全部 11 个字段并初始化“唯一索引”公式；若数据表已存在则只补充缺失字段（按字段类型校验），已存在的字段跳过不覆盖。客户端运行时也会自动完成同样的区服表创建。
- `go run ./cmd/feishu-setup upgrade-formulas <区服名>`：显式更新该区服表的 `唯一索引` 公式字段定义，不改动记录数据或其他字段。
- 该工具是一次性初始化/升级命令，不属于客户端运行时逻辑。

## 本地同步历史

- SQLite 文件（`modernc.org/sqlite`，纯 Go，`CGO_ENABLED=0` 可用），表 `sync_batches` 与 `sync_items`；`sync_batches` 保存 `server`（区服）与 `target_sheet`（区服数据表名），`sync_items` 保存 `detail`（物品详情）；旧数据库打开时自动补充 `server` / `detail` 列。
- 状态：`processing`、`uploading`、`synced`、`upload_failed`、`recognition_failed`、`no_items`、`capture_failed`。
- 启动时把上次遗留的 `processing/uploading` 批次转为失败状态（有物品 → `upload_failed` 可手动重试，无物品 → `recognition_failed`），不会自动重传。
- `SyncService.RetryUpload(batchID)` 仅允许 `upload_failed` 且有物品且已有区服信息的批次，使用原子状态更新防止重复并发重试；重试使用批次保存的区服名按唯一索引幂等重算四项价格区间并新增/更新缺失行，不改动已同步成功的批次。

## 常用命令

```powershell
wails3 dev                                        # 开发模式
wails3 build                                      # 生产构建：生成 bin/mhxy.exe 并自动复制为根目录 mhxy.exe
Copy-Item -LiteralPath bin\mhxy.exe -Destination mhxy.exe -Force  # 仅在未自动复制时手动补齐
wails3 generate bindings -ts -i                   # 重新生成前端类型绑定
go vet ./...                                      # Go 静态检查
go test ./...                                     # Go 测试（需 frontend/dist 已存在）
cd frontend; npm run typecheck                    # 前端类型检查
go run ./cmd/feishu-setup inspect [表名]          # 只读检查数据表列表 / 指定表字段与公式
go run ./cmd/feishu-setup apply <区服名>          # 预建/补齐指定区服数据表（客户端也会自动创建）
go run ./cmd/feishu-setup upgrade-formulas <区服名> # 显式更新该区服表唯一索引公式（不改记录数据）
wails3 task common:update:build-assets            # 同步 build/config.yml 到构建资产
git config core.hooksPath .githooks               # 启用防误传与敏感文件 hooks
```

## 开发约定

- Go 代码保持 `gofmt` 格式化；后端并发任务使用 goroutine、channel 和 `context`；网络请求必须带超时。
- 新增后端能力：在服务结构体上添加导出方法，在 `main.go` 注册服务并注入配置，然后运行 `wails3 generate bindings -ts -i` 或直接 `wails3 build`。
- 不要把完整 `Config`、`SecretsConfig` 或任何密钥作为 Wails 服务方法的返回值；只暴露前端确实需要的非敏感数据。错误消息不得包含密钥、Authorization 头或图片 Base64。
- 前端使用 Vue 3 `<script setup lang="ts">`；绑定文件由 Wails 生成，禁止手动修改 `frontend/bindings/`。
- 新增页面：在 `frontend/src/pages/` 创建页面组件，在 `frontend/src/router/index.ts` 注册路由并设置 `meta.title`，同时更新侧边栏菜单、本文件与 README。
- 菜单与页面保持可访问性（语义化导航、`aria-current`、`aria-expanded`、键盘焦点样式）；不引入未使用的 UI 组件库。
- 修改配置加载或写回逻辑时更新 `config_test.go` / `config_write_test.go`；修改 DeepSeek/飞书/历史/流水线逻辑时更新对应 `internal/*` 测试；涉及同步时保证客户端只按唯一索引新增或更新四项价格字段/截图时间/批次ID，不删除线上记录、不修改其他字段。
- 配置写回必须保留用户的其他配置、注释与密钥，使用临时文件原子替换；不得把密钥写入日志或返回前端。
- 应用图标仍为模板默认图标，替换时更新 `build/appicon.png` 并同步生成各平台图标。

## 修改流程与完成前检查

1. 阅读本文件并查看 `git status`。
2. 实施变更；如涉及配置，同步更新 `config.go`、`config.example.yaml`、本地 `config.yaml`、文档与本文件。
3. 编辑 `AGENTS.md` 受影响章节，并在“变更记录”追加记录。
4. 按影响范围运行：`go vet ./...`、`go test ./...`、`cd frontend; npm run typecheck`、`wails3 build`（必须同时生成 `bin/mhxy.exe` 与根目录 `mhxy.exe`）。
5. 验证根目录 `mhxy.exe` 存在、可启动，且修改时间已更新为本次构建时间；若自动复制未发生，手动从 `bin\mhxy.exe` 复制到根目录。
6. 执行 `git status --short --ignored`，确认没有 `mhxy.exe`、`bin/` 等构建产物、`config.yaml`、临时截图或 `.env` 被暂存；必要时用 `git check-ignore -v mhxy.exe bin/mhxy.exe config.yaml` 复核。
7. 除非用户明确要求，否则不要提交或推送；提交时 hooks 必须启用且通过，禁止绕过。

## 变更记录

| 日期 | 变更 |
| --- | --- |
| 2026-12-22 | 初始化 Wails v3.1.0 + Vue 3 + TypeScript 基础脚手架，新增 `AppService.GetAppInfo()` 与状态首页。 |
| 2026-12-22 | 新增 `AGENTS.md`、全局 YAML 配置（`config.yaml` / `config.example.yaml` / `config.go`）与 Git hooks 防误传规则。 |
| 2026-12-22 | 客户端显示名改为“梦幻西游助手”；新增左侧“物价管理”一级菜单及“物价列表 / 同步记录 / 系统设置”二级页面（Vue Router Hash 路由）；`AppInfo` 新增 `environment` 字段，系统设置页展示真实运行信息。 |
| 2026-12-22 | 实现全局快捷键前台窗口截图（Windows）、DeepSeek `deepseek-flash` 摊位识别、飞书电子表格 A:F 追加上传、本地 SQLite 同步历史与手动重试、历史页/系统设置配置状态、Feishu 文档模板命令 `cmd/feishu-setup`；配置新增 screenshot/deepseek/feishu/storage 与对应 secrets 字段。 |
| 2026-12-22 | 新增强制规则：每次修改完成后必须在项目根目录生成最新 `mhxy.exe`；`Taskfile.yml` 的 `build` 任务自动将 `bin/mhxy.exe` 复制到根目录；根目录 exe 仍被忽略、禁止提交或上传。 |
| 2026-12-22 | 截图快捷键支持在“系统设置”中录入修改：新增 `SyncService.UpdateHotkey`、`hotkey:updated` 事件、`saveHotkey` 配置写回（保留其他字段/注释/密钥）及失败回滚；新增快捷键配置写回测试与界面录入逻辑。 |
| 2026-12-22 | 飞书同步从电子表格改为飞书多维表格（Bitable）：配置改为 `feishu.bitable_url` / `feishu.upload_table`；客户端改用 `batch_create` 新增记录；通过 `feishu-setup` 在“上传记录”数据表配置自动编号与 5 个公式字段（历史/当前最低最高价、价格判定）；同步历史与失败重试逻辑保持不变。 |
| 2026-12-22 | 新增“物品详情”支持：DeepSeek 通用提取部位/类型等附加信息（如制造指南书 70 级“头盔”/“项链”）；本地历史与同步记录页展示物品详情；Bitable 新增“物品详情”文本字段，价格公式匹配维度改为 物品名称 + 等级 + 物品详情；`feishu-setup` 新增 `upgrade-formulas` 子命令显式更新公式定义。 |
| 2026-12-22 | 调整多维表格列顺序为“物品信息在前、时间/ID 在后”：新表模板改为 物品名称（索引列）、物品详情、等级、金额、摊位类型、5 个公式字段、截图时间、批次ID、记录序号；重建并迁移现有“上传记录”表（32 条记录与公式结果校验一致，旧表保留为 `上传记录_旧备份_*`）；本地同步记录页物品表同步调整列为物品信息优先。 |
| 2026-12-22 | 将多维表格索引列改为公式字段“唯一索引”：值为 物品名称-等级级[-物品详情]（如 `制造指南书-70级-头盔`，无详情时为 `制造指南书-70级`），列顺序调整为 唯一索引、物品名称、物品详情、等级、金额、摊位类型、5 个价格公式字段、截图时间、批次ID、记录序号；重建并迁移现有“上传记录”表（54 条记录及公式与唯一索引校验一致，旧表再次保留为备份）。 |
| 2026-12-22 | 处理重复记录：流水线对同一截图识别结果按 摊位类型+物品名称+物品详情+等级+金额 去重后再保存上传，并在识别提示中记录合并条数；清理线上“上传记录”表 41 条完全重复记录（同批次、同时间、同物品/详情/等级/金额，74→33 条），保留不同价格记录，剩余完全重复项为 0。 |
| 2026-12-22 | 改为单行价格聚合模式：每个唯一索引全表只保留一行，新增摊位售卖最低价/最高价、摊位收购最低价/最高价，移除旧金额/摊位类型与 5 个历史价格公式字段；客户端改为按唯一索引查找线上记录并批量更新已有行（四项价格字段/截图时间/批次ID）或新增缺失行，未知摊位不写入价格；重建“上传记录”表并将 33 条记录按唯一索引聚合迁移为 30 行（旧表保留为 `上传记录_旧备份_*`），完成真实新增/更新端到端验证。 |
| 2026-12-22 | 忽略物品图标左上角数量：DeepSeek 提示词明确要求忽略堆叠数量、不输出数量且不按数量重复物品；解析时清洗误带入物品名称的前导数量并忽略纯数字详情，新增对应测试。 |
| 2026-12-22 | 无等级物品（0级/无等级）等级留空：DeepSeek 提示词要求无等级时 level 填空字符串而非 0；解析将缺失/空字符串/0/0级统一为无等级；上传新行时省略等级字段，唯一索引公式改为无等级时输出 `物品名称[-物品详情]` 并省略等级段；已更新线上表唯一索引公式并验证现有记录键值无变化，实测无等级物品新增/更新后等级为空且唯一索引正确。 |
| 2026-12-22 | 丰富 DeepSeek 物品归类提示词：要求先判断主物品再提取详情，收购摊位仅显示详情时按游戏知识推断所属主物品；补充魔兽要诀技能、高级魔兽要诀（详情完整保留“高级”前缀，如 `高级必杀`）、制造指南书/上古锻造图策等示例与正反例；实测模拟收购摊位输出 `魔兽要诀/夜战`、`高级魔兽要诀/高级必杀` 均正确；合并清理线上错误行 `夜战/吸血/偷袭` 到 `魔兽要诀-*`（价格合并、误建行删除并备份）。 |
| 2026-12-23 | 装备等级推断提示词：要求 AI 对武器、头盔、项链、铠甲、腰带、鞋子、灵饰等装备类物品，即使摊位未显示等级文字，也根据装备名称、图标、等级规律和游戏知识推断并返回整数等级，不能留空或填 0；无等级物品仍留空，新增对应提示词测试。 |
| 2026-12-23 | 新增区服自动分表与桌面右下角同步弹窗：DeepSeek 读取截图左上角区服写入 `server`，目标 Bitable 表名直接使用区服名（如 `畅玩服-梦幻西游`），缺失时客户端自动按 11 字段标准结构创建并初始化唯一索引公式；原有“上传记录”表不迁移不删除；移除 `feishu.upload_table` 配置；同步历史新增区服字段；新增无边框置顶不抢焦点弹窗窗口（缩略图、区服、物品数量、状态，完成后 3 秒自动关闭）及 `ToastService`/`ToastNotificationPage.vue`；`feishu-setup` 改为按表名参数 inspect/apply/upgrade-formulas；完成真实 Bitable 自动建表＋更新端到端验证。 |
| 2026-12-23 | 物价列表页显示飞书多维表格地址：`SyncOverview` 增加非敏感 `bitableUrl`，页面展示完整地址并支持点击链接或“在浏览器中打开”按钮通过默认浏览器直接访问。 |
| 2026-12-23 | 隐藏客户端技术类信息：移除顶部 `Wails v3 · Vue 3 · TypeScript` 技术栈徽标；系统设置页移除后端连接状态、应用运行环境/Go 版本/Wails 版本/运行平台等运行信息卡片及开发命令提示，仅保留快捷键与同步配置状态，并简化界面文案。 |
| 2026-12-23 | 支持单文件独立 exe：新增 `cmd/embed-config`，`wails3 build` 构建前从本地 `config.yaml` 生成被忽略的 `config.embedded.local.go`（仅 `production` 构建标签）并编译进 exe；无配置文件时使用内置配置，存在 `config.yaml` 时仍优先使用配置文件；快捷键写回配置不存在时保留内置配置；同步更新 `.gitignore` 与 `.githooks/lib/guard.sh` 拦截内置配置文件；已用单文件 exe 验证无需外置配置即可启动。 |
| 2026-12-23 | 修正区服识别提示词：明确窗口标题固定开头 `梦幻西游 ONLINE` 不是区服，AI 只提取其后的区服并规范化为 `平台-服务器`（如 `畅玩服[建邺城]` → `畅玩服-建邺城`），禁止输出固定前缀/完整标题/角色名；解析层仅对 AI 返回的 `server` 做格式整理（去误带前缀/括号/尾段、括号转短横），不做本地 OCR 或窗口标题解析；模拟截图实测 AI 返回 `畅玩服-建邺城` 正确。 |
| 2026-12-23 | 新增系统托盘与关闭到托盘逻辑：点击主窗口右上角 ×（或 Alt+F4）隐藏主窗口到任务栏右下角托盘图标而不退出进程，隐藏后快捷键与同步继续运行；左键单击托盘图标恢复并聚焦主窗口；右键菜单提供“显示主窗口”和“退出”，仅点击“退出”才真正结束进程。 |
