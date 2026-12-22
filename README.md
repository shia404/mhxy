# 梦幻西游助手

**梦幻西游助手**（仓库与可执行文件名仍为 `mhxy`）是基于 **Wails v3 + Go + Vue 3 + TypeScript** 的桌面客户端，用于通过全局快捷键截取前台窗口中的梦幻西游摊位画面，使用 DeepSeek 视觉模型识别摊位信息，并按唯一索引把价格区间写入飞书多维表格（Bitable）。

> 协作规范见 [AGENTS.md](AGENTS.md)。每次修改项目都必须同步编辑 `AGENTS.md` 并在“变更记录”中追加记录。

## 功能特性

- **全局快捷键截图**：默认 `Ctrl+Shift+S`，截取按下快捷键时的**前台活动窗口**完整画面，不截取整个桌面；前台是助手自身时会拒绝截图并记录提示。可在“系统设置”中点击“录入快捷键”修改组合键，保存后立即生效并写入本地 `config.yaml`。
- **DeepSeek 视觉识别**：使用 `deepseek-flash` 识别普通摊位/收购摊位，先判断主物品再提取物品名称、物品详情（如打造书的装备部位“头盔”“项链”、魔兽要诀技能等附加信息）、等级、金额，并把“12万”“9.5万”等金额换算为整数游戏币；收购摊位只显示“夜战”“吸血”“偷袭”等详情时会按游戏知识归为 `魔兽要诀` 对应详情，高级技能归为 `高级魔兽要诀` 且详情保留完整“高级”前缀（如 `高级必杀`）；装备类物品即使摊位未显示等级，也会根据装备名称、图标造型/颜色和游戏知识推断并返回等级；自动忽略物品图标左上角的数量/堆叠数字，不写入表格、不按数量重复输出物品。
- **区服自动分表**：由 DeepSeek 从截图中识别区服（忽略窗口标题固定开头 `梦幻西游 ONLINE`，规范化为 `平台-服务器`，如 `畅玩服-建邺城`），目标数据表直接使用该区服名，每个区服独立一张表；首次遇到新区服时客户端自动按标准 11 字段结构创建该区服表。原有“上传记录”表不迁移、不删除。
- **飞书多维表格价格聚合**：每个区服表内按 `唯一索引`（物品名称+等级+物品详情）只保留一行；普通摊位更新“摊位售卖最低价/最高价”，收购摊位更新“摊位收购最低价/最高价”，不删除、不重复新增。
- **单行价格表**：表格首列为公式字段“唯一索引”，保存物品名称、物品详情、等级、四项价格区间（售卖/收购最低最高价）、截图时间、批次ID 与记录序号。
- **右下角系统级同步弹窗**：截图后在桌面右下角显示无边框置顶弹窗，包含截图缩略图、区服、物品数量与同步状态，完成后停留 3 秒自动关闭，不抢占游戏焦点。
- **关闭到系统托盘**：点击主窗口右上角 ×（或按 Alt+F4）不会退出进程，而是隐藏到任务栏右下角的托盘图标；左键单击托盘图标可恢复窗口，右键菜单选择“退出”才真正结束进程。隐藏后全局快捷键与同步功能继续运行。
- **本地同步历史**：使用本地 SQLite 保存每次截图、识别和上传历史，记录区服；展示物品明细、错误/警告，支持对上传失败批次手动重试。
- **不删除线上数据**：同步成功的批次不会再次上传；用户手动删除多维表格记录后客户端不会在启动时补回，只会在之后重新识别到该物品时按新价格创建/更新。

## 技术栈

- **后端**：Go + Wails v3.1.0 + SQLite（`modernc.org/sqlite`，纯 Go）
- **前端**：Vue 3 + Vue Router 4 + TypeScript + Vite
- **外部服务**：DeepSeek Vision API、飞书开放平台（Bitable 多维表格）

## 环境要求

- Go 1.26 或更高版本
- Node.js 与 npm
- Windows 10/11 + WebView2 Runtime（截图功能当前在 Windows 上实现）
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

# 3. 填写 config.yaml 中的飞书、DeepSeek 配置和密钥

# 4. （可选）检查飞书多维表格，或按区服名预建/补齐该区服数据表
go run ./cmd/feishu-setup inspect
go run ./cmd/feishu-setup apply 畅玩服-梦幻西游
# 需要更新指定区服表的唯一索引公式定义时执行（仅修改公式，不改动记录数据）
go run ./cmd/feishu-setup upgrade-formulas 畅玩服-梦幻西游

# 5. 启动开发模式
wails3 dev
```

## 全局配置

运行时配置、应用元数据和密钥统一放在根目录的 `config.yaml`：

- `config.yaml`：本地实际配置，**已被 `.gitignore` 忽略**，可以填写真实密钥，禁止提交或上传。
- `config.example.yaml`：提交到仓库的无密钥模板，密钥字段保持为空。
- `build/config.yml`：仅用于 Wails 构建、打包和平台资产，不属于运行时配置。
- 独立 exe：`wails3 build` 会先运行 `cmd/embed-config`，把本地 `config.yaml` 生成为被忽略的 `config.embedded.local.go` 并编译进 production exe；因此把 `mhxy.exe` 单独复制到没有配置文件的电脑也能运行。若目标目录存在 `config.yaml`，仍优先使用该文件。`config.embedded.local.go` 与 `mhxy.exe` 均禁止提交或上传到 GitHub；exe 内含敏感配置，只应发给可信对象。

模板内容：

```yaml
app:
  name: "梦幻西游助手"
  version: "0.1.0"
  description: "梦幻西游助手桌面客户端"
  environment: "development"

screenshot:
  hotkey: "Ctrl+Shift+S"

deepseek:
  base_url: "https://api.deepseek.com"
  model: "deepseek-flash"
  timeout_seconds: 90

feishu:
  app_id: ""
  bitable_url: ""

storage:
  history_db: ""

secrets:
  deepseek_api_key: ""
  feishu_app_secret: ""
```

配置说明：

- `screenshot.hotkey`：Wails 全局快捷键语法，例如 `Ctrl+Shift+S`、`F8`；需避免与游戏或其他软件冲突。推荐在“系统设置”中直接录入修改并立即生效；手动编辑 `config.yaml` 后需要重启应用。
- `deepseek.*`：DeepSeek 视觉识别设置，默认使用支持图片输入的 `deepseek-flash`。
- `feishu.bitable_url`：目标飞书多维表格地址，支持 `/base/<app_token>` 或 `/wiki/<node_token>`；多维表格位于知识库中时可直接使用 `/wiki/` 链接，不需要额外开通 wiki 权限。数据表名直接使用截图识别到的区服名（如 `畅玩服-梦幻西游`），无需配置表名映射。
- `storage.history_db`：留空时使用 `<用户配置目录>/mhxy/history.db`（Windows 下为 `%AppData%\mhxy\history.db`）。
- `secrets.deepseek_api_key`、`secrets.feishu_app_secret`：仅保存在本地 `config.yaml`，不会写入日志、不会返回给前端，也不会显示在系统设置页。

配置加载顺序：

1. 环境变量 `MHXY_CONFIG` 指定的文件（显式指定时必须存在）
2. 当前工作目录 `config.yaml`
3. 可执行文件同目录 `config.yaml`
4. 可执行文件上级目录 `config.yaml`
5. 用户配置目录 `mhxy/config.yaml`

未找到任何配置文件时：production 构建优先使用 exe 内置配置，否则使用内置默认值；存在配置文件时优先使用配置文件。YAML 格式错误、未知字段、多个 YAML 文档或必填项为空时会报错并阻止启动。

## 快捷键截图与识别流程

1. 如需更换快捷键，在“系统设置”中点击“录入快捷键”，按下新的组合键（例如 `Ctrl+Shift+X` 或 `F8`），再点击“保存快捷键”。保存后立即重新注册并写入本地 `config.yaml`，无需重启。
2. 打开并切换到梦幻西游摊位界面（使目标窗口成为前台活动窗口）。
3. 按全局快捷键 `Ctrl+Shift+S`（或你设置的新快捷键）。
4. 客户端立即截取当前前台窗口，并在桌面右下角显示同步弹窗（缩略图、区服、物品数量与状态，完成后 3 秒自动关闭）：
   - 优先使用 `PrintWindow(PW_RENDERFULLCONTENT)` 截取整个窗口；对部分游戏窗口会回退为只截取该窗口边界的屏幕区域，不抓取整个桌面。
   - 如果前台窗口是“梦幻西游助手”自身，截图会被拒绝并提示切换到目标窗口。
   - 最小化窗口无法截图；当前仅支持 Windows。
5. 截图以 PNG Base64 发送给 DeepSeek `deepseek-flash`（不上传到图床，不长期保存原始截图）。
6. DeepSeek 返回 JSON 后，客户端校验并转换：
   - 区服：由 AI 识别窗口标题/左上角中的区服信息，忽略固定开头 `梦幻西游 ONLINE`、括号、角色名和角色 ID，统一返回 `平台-服务器` 格式（如 `畅玩服[建邺城]` → `畅玩服-建邺城`），用于选择/创建对应区服数据表；未识别到区服时中止上传并弹窗提示（不做本地 OCR）
   - 摊位类型：`普通摊位` / `收购摊位` / `未知摊位`
   - 物品图标左上角的数字是物品数量/堆叠数量，识别时完全忽略：不输出数量、不按数量重复列出物品，并清洗误带入物品名称的前导数量（保留“70级”这类等级前缀）
   - 先判断主物品再提取详情：收购摊位只显示“夜战/吸血/偷袭”等召唤兽技能名时归类为 `物品名称=魔兽要诀`、`物品详情=技能名`；显示“高级必杀”等高级技能时归类为 `物品名称=高级魔兽要诀`、`物品详情=高级必杀`（完整保留“高级”前缀）；制造指南书/上古锻造图策等带部位或类型信息的物品按同样思路判断
   - 物品名称、物品详情（通用提取部位、类型、属性等附加信息，如制造指南书的“头盔”“项链”等；没有则为空）、等级（整数；装备类物品摊位不显示等级时由 AI 根据装备名称、图标和游戏知识推断返回整数，不能留空或填 0；无等级物品或 0 级时留空，不写入 0）、金额（整数游戏币），同时保留原始金额文本
   - 同一次识别结果内若出现相同摊位类型、物品名称、物品详情、等级和金额的重复项，会自动合并并只保存/上传一条，同时在识别提示中显示合并数量；不同价格、详情或等级不会合并
   - 无有效物品时不调用飞书接口，历史记录标记为“未识别到物品”
7. 有效结果先写入本地历史（含区服），再在区服对应的飞书多维表格数据表中按唯一索引新增或更新四项价格区间；区服表不存在时自动创建。

快捷键录入规则：

- 支持字母、数字、方向键、`Home` / `End` / `Page Up` / `Page Down`、`Space`、`Tab`、`Enter`、`Backspace`、`Delete`、`F1–F24` 等按键。
- 使用字母、数字等普通键时必须同时按住 `Ctrl` / `Alt` / `Shift` 中的至少一个；`F1–F24` 可单独使用。
- 录入过程中按 `Esc` 取消。若新快捷键格式无效、已被其他程序占用或写入配置失败，会保留/恢复原快捷键并显示错误。
- 保存只修改 `config.yaml` 的 `screenshot.hotkey`，不会改动其他配置、注释或密钥。

## 飞书多维表格与同步规则

### 应用权限与文档授权

飞书自建应用需要开通以下应用身份权限并发布版本：

- `bitable:app`：查看、评论、编辑和管理多维表格

同时需要把该应用添加为目标多维表格的**可编辑协作者**（右键/`...` → 更多 → 添加文档应用，或在分享面板中授权）；只读权限会在创建数据表、更新或新增记录时返回 403/91403。目标地址可以是 `/base/<app_token>` 或 `/wiki/<node_token>`；位于知识库中的多维表格可直接用 `/wiki/` 链接作为 Bitable `app_token` 访问，无需 `wiki` 权限。`/sheets/` 电子表格地址会被拒绝。

### 客户端按区服分表并新增或更新

- 目标数据表名直接等于识别到的区服名，例如 `畅玩服-梦幻西游`；原有“上传记录”表不迁移、不删除，继续保留。
- 客户端先列出数据表查找同名区服表；不存在时调用 `CreateTable` 按现有 11 字段结构自动创建该区服表，并初始化“唯一索引”公式字段。
- 找到区服表后读取记录并按 `唯一索引` 查找已有行：
  - 已存在：调用 `POST /open-apis/bitable/v1/apps/:app_token/tables/:table_id/records/batch_update` 只更新四项价格字段、截图时间与批次ID。
  - 不存在：调用 `POST /open-apis/bitable/v1/apps/:app_token/tables/:table_id/records/batch_create` 新增一行（单次最多 500 条）。

价格更新规则：

| 摊位类型 | 更新字段 | 规则 |
| --- | --- | --- |
| 普通摊位（`normal`） | 摊位售卖最低价、摊位售卖最高价 | 最低价取历史与新识别金额的最小值，最高价取最大值 |
| 收购摊位（`buying`） | 摊位收购最低价、摊位收购最高价 | 最低价取历史与新识别金额的最小值，最高价取最大值 |
| 未知摊位（`unknown`） | 不更新价格字段 | 仅保留物品行信息与最近截图时间/批次ID |

客户端不会：

- 删除线上记录或批量清空内容
- 修改已有行的物品名称、物品详情、等级等其他字段
- 在启动时自动补回用户手动删除的记录（只有之后重新识别到该物品时才会重新创建）
- 对已同步成功的批次自动重传
- 删除或修改其他已有数据表/字段；运行时仅会在指定区服表缺失时自动创建该区服的标准表

### 单行价格表结构

每个区服数据表（包括客户端自动创建的区服表）都使用如下 11 个字段（`go run ./cmd/feishu-setup apply <区服名>` 可手动预建或补齐缺失字段，不覆盖已有内容；飞书索引列本身不可移动）：

表格实际列顺序为：唯一索引、物品名称、物品详情、等级、摊位售卖最低价、摊位售卖最高价、摊位收购最低价、摊位收购最高价、截图时间、批次ID、记录序号。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| 唯一索引 | 公式（主字段/索引列） | 物品名称+等级+物品详情组合键：`制造指南书-70级-头盔`；物品详情为空时为 `制造指南书-70级`；无等级时为 `金柳露` 或 `制造指南书-头盔`（不含等级段） |
| 物品名称 | 文本 | 模型识别出的物品名称 |
| 物品详情 | 文本 | 模型通用提取的部位、类型、属性等附加信息（如打造书对应“头盔”），没有则为空 |
| 等级 | 数字 | 整数；无等级时留空，不写入 0 |
| 摊位售卖最低价 | 数字 | 普通摊位历史最低金额；没有售卖记录时为空 |
| 摊位售卖最高价 | 数字 | 普通摊位历史最高金额；没有售卖记录时为空 |
| 摊位收购最低价 | 数字 | 收购摊位历史最低金额；没有收购记录时为空 |
| 摊位收购最高价 | 数字 | 收购摊位历史最高金额；没有收购记录时为空 |
| 截图时间 | 文本 | 最近一次更新该行的截图时间 |
| 批次ID | 文本 | 最近一次更新该行的批次标识 |
| 记录序号 | 自动编号 | 飞书自动递增，仅用于记录创建顺序 |

- 匹配维度与索引组合键均为 **物品名称 + 等级(>0) + 物品详情**，不包含摊位类型；物品详情为空时按空详情匹配（例如 70 级“制造指南书·头盔”和“制造指南书·项链”分别占一行）；无等级（0 级）物品等级留空，密钥省略等级段，不与有等级物品混算。
- 同一唯一索引在不同截图或时间重复识别时只更新同一行，不会新增重复行；同一批次内多条相同唯一索引的识别金额会先归并再取最小/最大值。
- 已有区服数据表更新“唯一索引”公式定义时可执行 `go run ./cmd/feishu-setup upgrade-formulas <区服名>`；只会更新该公式字段，不会删除或改动记录数据。
- 若手动删除线上记录、字段或公式，客户端不会在启动时恢复或修复；只有之后重新识别到该物品时才会按规则创建或更新。多维表格单表上限为 20,000 条记录。

### 桌面右下角同步弹窗

- 独立的无边框、置顶、隐藏任务栏图标的弹窗窗口，不抢占游戏窗口焦点，位于主屏幕工作区右下角（避开任务栏）。
- 显示内容：截图缩略图（内存缩放生成，不保存原图）、区服、物品数量、同步状态（`识别中…` / `上传中…` / `同步完成 · N 条物品` / 错误信息）。
- 截图完成后立即弹出；识别完成更新区服；最终状态（成功、失败、未识别到物品）后停留 3 秒自动关闭；连续截图会更新当前弹窗并重置计时。

## 系统托盘与退出

- 应用启动后会在任务栏右下角显示“梦幻西游助手”托盘图标。
- 点击主窗口右上角关闭按钮或按 Alt+F4 时，主窗口隐藏到系统托盘，进程继续运行，全局快捷键仍可正常截图与同步。
- 左键单击托盘图标显示并聚焦主窗口（窗口最小化时会先恢复）；右键单击托盘图标弹出菜单，可选择“显示主窗口”或“退出”。
- 只有点击托盘右键菜单中的“退出”才会真正退出进程并关闭本地数据库与后台流水线。

## 同步记录与系统设置

- **物价列表**：说明页，显示本地配置的飞书多维表格地址（`feishu.bitable_url`），点击地址或“在浏览器中打开”按钮可直接在默认浏览器访问。
- **同步记录**：
  - 展示最近 100 条本地同步批次：时间、状态、窗口标题、物品数量、摊位数量、区服、目标数据表、远端写入记录、错误与识别提示；旧记录也会自动补充区服字段。
  - 展开可查看每条物品：物品名称、物品详情、等级、金额、摊位类型、摊位名称、原始金额。
  - 只有 `upload_failed` 批次显示“重试上传”按钮；重试使用批次保存的区服名按同一规则幂等重算该批对应的价格区间，不会删除线上记录。
  - 监听后端 `sync:updated` 事件自动刷新。
- **系统设置**：
  - 截图快捷键修改：点击“录入快捷键”捕获新的组合键，点击“保存快捷键”后立即重新注册并写回 `config.yaml`；侧边栏显示的快捷键同步更新。
  - 识别服务与飞书多维表格配置状态，飞书提示按区服自动分表，不显示任何密钥。
  - 客户端界面不展示技术栈、后端运行环境、Go/Wails 版本、运行平台等技术类信息。

## 构建产物与安全规则

- 禁止将 `bin/`、`dist/`、`release/` 目录，以及可执行文件、安装包、压缩包、动态库上传到 GitHub（包括 Git 仓库与 Releases）。
- 每次修改完成后必须重新构建，项目根目录的 `mhxy.exe` 是最新构建产物；它已被 `.gitignore` 的 `*.exe` 忽略，与 `bin/mhxy.exe` 一样禁止提交或上传。
- 禁止使用 `git add -f`、`--no-verify` 等方式绕过限制。
- `.gitignore` 默认忽略构建产物、本地配置和密钥文件。
- `.githooks/` 提供两层校验：`pre-commit` 阻止暂存可执行文件、构建目录、`config.yaml`、`.env` 等；`pre-push` 检查待推送提交历史。
- 启用 hooks：`git config core.hooksPath .githooks`。
- 不要把真实 API Key、App Secret 写入源码、文档、测试、日志或提交信息。

## 常用命令

```powershell
# 开发模式（前端热更新，Go 代码变更自动重建）
wails3 dev

# 生产构建：生成 bin/mhxy.exe 并自动复制为根目录 mhxy.exe（均已被忽略，禁止上传）
wails3 build

# 仅在根目录 exe 未自动更新时手动复制
Copy-Item -LiteralPath bin\mhxy.exe -Destination mhxy.exe -Force

# 生成前端类型绑定（dev/build 也会自动执行）
wails3 generate bindings -ts -i

# Go 检查与测试（需要 frontend/dist 已存在，可先执行 wails3 build）
go vet ./...
go test ./...

# 前端检查
cd frontend
npm run typecheck
npm run build

# 飞书多维表格检查 / 按区服名预建或补齐数据表 / 更新唯一索引公式
go run ./cmd/feishu-setup inspect
go run ./cmd/feishu-setup apply 畅玩服-梦幻西游
go run ./cmd/feishu-setup upgrade-formulas 畅玩服-梦幻西游

# 检查忽略规则是否生效
git check-ignore -v mhxy.exe bin/mhxy.exe config.yaml
```

> 打包 Windows 安装包需要额外安装 NSIS，执行 `wails3 package`；安装包同样禁止提交或上传到 GitHub。

## 项目结构

```text
.
├── AGENTS.md                  # 协作规范、开发约定与变更记录
├── README.md
├── main.go                    # 加载配置、组装服务、注册快捷键与窗口
├── config.go                  # 全局配置结构、查找、解析与校验
├── config_write.go            # 快捷键写回配置（保留其他字段/注释/密钥）
├── config_embedded.go         # 独立 exe 内置配置解析（production 构建 fallback）
├── config_test.go
├── config_write_test.go
├── config.example.yaml        # 可提交的全局配置模板（无密钥）
├── config.yaml                # 本地配置与密钥（被忽略，禁止提交）
├── config.embedded.local.go   # 构建时生成的本地内置配置（被忽略，禁止提交）
├── mhxy.exe                   # 最近一次构建的根目录 exe（被忽略，禁止提交/上传）
├── appservice.go              # AppService 与 AppInfo
├── syncservice.go             # SyncService、历史视图、同步事件、手动重试
├── syncservice_test.go
├── toastservice.go            # 桌面右下角同步弹窗窗口、状态推送与 3 秒自动关闭
├── tray.go                    # 系统托盘图标、关闭隐藏到托盘与右键退出菜单
├── cmd/
│   ├── embed-config/          # 从本地 config.yaml 生成被忽略的内置配置 Go 文件
│   └── feishu-setup/          # 多维表格检查 / 按区服名预建或补齐数据表 / 更新唯一索引公式
├── internal/
│   ├── deepseek/              # DeepSeek Vision 请求、提示词、JSON 解析（含区服 server）
│   ├── feishu/                # token、Bitable 数据表/字段/记录 API、按区服自动建表与模板
│   ├── history/               # SQLite 同步历史（含区服）
│   ├── screenshot/            # Windows 前台窗口截图
│   ├── syncer/                # 截图→识别→上传流水线与重试
│   └── thumbnail/             # 截图缩略图内存缩放（JPEG data URL）
├── .gitignore
├── .gitattributes
├── .githooks/
│   ├── lib/guard.sh
│   ├── pre-commit
│   └── pre-push
├── build/                     # Wails 构建/打包配置与图标资源
├── frontend/
│   ├── src/
│   │   ├── App.vue            # 应用外壳、侧边栏、全局同步提示
│   │   ├── router/index.ts    # Hash 路由、默认路由与页面标题
│   │   ├── components/AppIcon.vue
│   │   ├── pages/
│   │   │   ├── PriceListPage.vue
│   │   │   ├── SyncHistoryPage.vue
│   │   │   └── SystemSettingsPage.vue
│   │   ├── main.ts
│   │   └── style.css
│   ├── bindings/              # Wails 生成的 TypeScript 绑定（勿手改）
│   ├── public/favicon.svg
│   └── package.json
├── Taskfile.yml
└── go.mod
```

## 开发与扩展

- 新增配置项时，同步更新 `config.go`、`config.example.yaml`、本地 `config.yaml`、`AGENTS.md` 和本文件。
- 新增后端服务方法后在 `main.go` 注册，并执行 `wails3 generate bindings -ts -i`。
- 不要将 `Config`、`SecretsConfig` 或密钥作为 Wails 服务返回值；同步错误信息不得包含密钥或 Authorization 头。
- 修改 DeepSeek、飞书、历史或流水线逻辑时，运行对应单元测试：

```powershell
go test ./internal/... .
```

- 修改通知/快捷键行为时，确认全局快捷键只截取前台窗口，不抓取整个桌面；修改快捷键后要验证旧快捷键已注销、新快捷键已生效，并确认 `config.yaml` 中其他字段与密钥未被改写。

## 应用元数据

| 字段 | 值 | 来源 |
| --- | --- | --- |
| 客户端显示名 | `梦幻西游助手` | `config.yaml` 的 `app.name`，缺省为内置默认值；`build/config.yml` 的 `productName` 同步 |
| 版本 | `0.1.0` | `config.yaml` 的 `app.version`，需与 `build/` 元数据同步 |
| 公司 | `shia404` | `build/config.yml` |
| 包标识 | `com.shia404.mhxy` | `build/config.yml` |
| 可执行文件 | 根目录 `mhxy.exe` / `bin/mhxy.exe` | `Taskfile.yml` 的 `APP_NAME`；每次 `wails3 build` 自动复制到根目录（均被忽略，禁止上传） |

替换应用图标时更新 `build/appicon.png`，再执行构建或 `wails3 task common:generate:icons` 生成各平台图标。
