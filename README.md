<div align="center">
  <img src="./app-icon.png" width="160" height="160" alt="Arknights Gacha Logo" />

  <h1>Arknights Gacha</h1>

  <p>
    <strong>“博士，寻访记录已归档。”</strong><br>
    一个《明日方舟》寻访记录同步与统计工具<br>
    本地优先 · 数据不出本机 · Windows
  </p>

  <p>
    <img src="https://img.shields.io/github/v/release/WinterChocolates/Arknights-Gacha?style=flat-square&label=Release&color=%23383838&labelColor=%2322c55e" />
    <img src="https://img.shields.io/github/downloads/WinterChocolates/Arknights-Gacha/total?style=flat-square&label=Downloads&color=%23383838&labelColor=%2322c55e" />
    <img src="https://img.shields.io/github/last-commit/WinterChocolates/Arknights-Gacha/main?style=flat-square&color=%23383838&labelColor=%2322c55e" />
    <img src="https://img.shields.io/github/license/WinterChocolates/Arknights-Gacha?style=flat-square&color=%23383838&labelColor=%2322c55e" />
  </p>
</div>

---

## 功能特性

### 账号与服务器

- **多账号管理**：支持多个账号，并可在顶部下拉框快速切换查看。
- **官服 / B 服支持**：按绑定信息识别官服（`arknights`）与 B 服（`arknights_bilibili`），同一 token 下的多个角色分别存档。
- **账号信息本地保存**：账号身份凭证（Token）、统计数据与同步状态均保存在本地 `userData/`，不依赖第三方云服务。

### 寻访记录同步

- **添加账号同步**：粘贴 Token 添加账号，自动拉取绑定角色列表，选择角色后立即开始首次同步。
- **增量同步**：逐卡池翻页，遇到本地已有记录即停止（后续页只会更旧），秒级拿到最新记录。
- **全量同步**：一直翻到 `hasMore = false`，用于补齐本地缺失的历史记录。**（在顶栏「更多同步选项」菜单里）**
- **重复记录自动去重**：以 `gachaTs|pos|charId` 为键合并，已存在记录保留本地 `isNew`（不会回退），并接受官方对干员名 / 卡池名 / 星级的修正。
- **同步进度可视化**：同步过程中显示阶段、当前卡池（第 N / 共 M）、页码与新增条数，可随时取消。
- **会话隔离**：每轮同步使用独立 HTTP 会话与 Cookie Jar，避免沿用上一个账号的角色会话。
- **错误分级**：Token 失效 / 401 / 403 / 用户取消会中断整轮同步；单个卡池失败只让该轮记为「部分成功」。

### 统计与展示

- **总览看板**：总抽数、6★ 数量、6★ 出率、平均出 6★、当前垫抽、新干员数、卡池数。
- **稀有度分布图表**：环形图，按 1★ ~ 6★ 展示数量与占比。
- **历史出货统计**：最近的 6★ 最多 12 条，附「这发出货垫了多少抽」与所属卡池，并标记首次获得的「New」。
- **卡池明细**：按卡池聚合抽数、6★ 数量、6★ 率与最近一抽时间（最多 15 行）。
- **分类视图**：统计页与记录页都支持按官方卡池分类（限定 / 常驻 / 中坚…）筛选；选中分类后所有指标按该分类重算。

### 数据与导出

- **本地数据存储**：账号配置、同步设置与寻访记录均保存在本地 `userData/` 目录。
- **Excel 导出**：导出 CSV（UTF-8 BOM + CRLF，Excel 双击不乱码），列为时间 / 卡池 / 分类 / 干员 / 星级 / 首次获得 / 记录键。
- **JSON 备份**：导出 `arknights-gacha/v1` 格式的原始记录（含 `uid`、`exportedAt`、`settings`），便于自行迁移或分析。
- **导出位置**：统一写入系统「下载」目录，完成后提示真实路径。

## 技术栈

- **语言与框架**：Go 1.27 + NSGo v0.8.0（`github.com/nsgo-dev/nsgo`，各平台原生控件绘制，Windows 桌面端无 WebView2 依赖）
- **网络**：Go `net/http`（独立 Cookie Jar + 系统代理 `systemproxy`）
- **图表**：NSGo `base/plot` 环形图

整体架构参考了 [endfield-gacha](https://github.com/bhaoo/endfield-gacha)，接口链路按明日方舟官方寻访页适配。

## 下载与安装

本工具支持 **Windows**

1. 前往 [Releases](https://github.com/WinterChocolates/Arknights-Gacha/releases) 页面。
2. 下载最新版本中的安装包或便携版：
   - 安装版：Release 中的 `*-setup.exe`（NSGo 生成的当前用户安装包，自带卸载器，无需管理员权限）
   - 便携版：Release 中的便携版 `.exe`（单独的可执行文件，双击直接运行）
3. 运行即可（便携版请确保应用所在目录具备写入权限，以便创建 / 写入 `userData/`）。

覆盖升级会保留原 `userData/`（账号、设置、寻访记录）。

### 使用 `install.ps1` 一键安装（PowerShell）

不想手动打开 Releases 页面下载时，可以在 Windows 的 **PowerShell**（Windows PowerShell 5.1 或 PowerShell 7 均可）中运行一行命令，自动下载最新安装包并静默安装：

```powershell
irm https://github.com/WinterChocolates/Arknights-Gacha/releases/latest/download/install.ps1 | iex
```

脚本会自动完成以下步骤：

1. 识别 CPU 架构，拼出对应的安装包名 `arknights-gacha-<版本>-windows-<架构>-setup.exe`。
2. 从 GitHub Release 下载安装包与 `.sha256` 校验文件到临时目录。
3. 校验 SHA-256 哈希，不一致会报错中止。
4. 以 `/S` 静默模式运行安装器（按当前用户安装、无需管理员权限；若程序正在运行会自动关闭），完成后清理临时文件。

覆盖升级同样保留原 `userData/`（账号、设置、寻访记录）。此方式只安装安装版（`setup.exe`），如需便携版请手动下载 `.exe`。

可选环境变量：

- **指定安装某个版本**（不设置则默认使用脚本所属 Release 的版本）：

  ```powershell
  $env:ARKNIGHTS_GACHA_VERSION = "1.1.0"
  irm https://github.com/WinterChocolates/Arknights-Gacha/releases/latest/download/install.ps1 | iex
  Remove-Item Env:\ARKNIGHTS_GACHA_VERSION
  ```

- **使用镜像或下载加速地址**（设为 Release 文件所在目录的 URL，不带末尾斜杠）：

  ```powershell
  $env:ARKNIGHTS_GACHA_DOWNLOAD_URL = "https://你的镜像前缀/https://github.com/WinterChocolates/Arknights-Gacha/releases/download/v1.1.0"
  irm https://github.com/WinterChocolates/Arknights-Gacha/releases/latest/download/install.ps1 | iex
  Remove-Item Env:\ARKNIGHTS_GACHA_DOWNLOAD_URL
  ```

## 数据存储位置

**exe 同级目录下的 `userData/`**（会创建 `gachaData` 子目录并写入测试文件验证目录确实可写）；该目录不可写时（例如装在受保护路径）退回 `%LOCALAPPDATA%\com.winterchocolates.arknightsgacha`。

```
userData/
├─ config.json           账号与同步设置（含 token，不要提交到仓库）
├─ config.json.bak       上一版备份
└─ gachaData/
   ├─ <uid>.json         寻访记录（{ version, uid, updatedAt, records }）
   └─ <uid>.json.bak     上一版备份
```

- 写入采用「临时文件 + rename」的原子替换，并保留上一版 `.bak`；主文件损坏或为空时读取自动回退到备份。
- 设置页会显示当前实际使用的数据目录。
- 开发态（`go tool nsgo dev`）落在项目根目录的 `userData/`（通过开发环境变量自动识别，不落到临时构建目录，并已被 `.gitignore` 忽略）；安装后默认是「安装目录\userData\」（默认 `%LOCALAPPDATA%\Programs\Arknights Gacha`）。
- 桌面端使用原生控件绘制，不再使用 WebView2，因此不再产生 `EBWebView/` 目录。

## 本地开发与构建

需要 Go 1.27.5+。仓库通过 `go.mod` 的 `tool` 指令锁定 NSGo v0.8.0，统一使用 `go tool nsgo` 执行命令：

```sh
go tool nsgo dev            # 桌面开发（热重载；在 Windows 开发机上直接运行本机原生窗口）
go tool nsgo check -target windows_x64
go tool nsgo test ./internal/gacha ./internal/appui
go tool nsgo build -target windows_x64
```

- `nsgo dev` 的 `dev.target` 为 `native`：在 Windows 机器上直接 `go tool nsgo dev` 即可打开本机窗口并热重载；在 Linux/macOS 上编译本机原生后端则需要对应桌面环境依赖。
- 构建 Windows 发布包无需 Windows 机器（纯 Go 交叉编译与安装包生成）：运行 `go tool nsgo build -target windows_x64` 后，安装包（`*-setup.exe`）与便携版 `.exe` 都会输出到 `dist/releases/`。

## 使用说明

### 获取 Token

1. 浏览器登录 <https://web-api.hypergryph.com/account/info/hg>。
2. 页面返回的 JSON 里 `content` 字段就是需要的 Token（一长串字母数字）。
3. 确认鹰角账号已绑定明日方舟角色：<https://user.hypergryph.com/bindCharacters>。

### 添加账号同步

点击右上角「添加账号」：

1. 粘贴 Token，点「验证并获取角色」。
2. 从角色列表中选择要同步的角色（默认角色已预选）。
3. 点「添加并同步」，本地没有记录时会立刻跑一次增量同步。

添加成功后，可在顶部账号下拉框切换角色进行同步与查看。Token 只写入本机 `config.json`，不会上传到任何第三方服务。

> [!CAUTION]
> Bilibili 渠道服 ⚠ 注意
>
> 使用 `添加账号同步` 前，请先前往鹰角网络用户中心 [角色绑定](https://user.hypergryph.com/bindCharacters) 处绑定 Bilibili 服帐号哦~

### 同步寻访数据

1. 先在顶部选择需要查看的角色账号。
2. 点击 **增量同步**，仅拉取新的寻访记录（秒级完成）。
3. 如果怀疑本地记录缺失，点击顶栏「更多同步选项」→ **全量同步（重抓全部历史）**。
4. 同步完成后，可在抽卡统计 / 寻访记录页面查看结果。

同步链路：Token → 账号 app token → 绑定角色列表 → `u8_token_by_uid` → 角色登录（`X-Role-Token`）→ `gacha/cate` 卡池分类 → 每个分类按 `gachaTs + pos` 游标翻页 `gacha/history`。

### 同步设置

设置页可调整同步参数，写入前会做范围钳制：

| 设置 | 默认 | 写入钳制范围 | 说明 |
| --- | --- | --- | --- |
| `pageSize` | 50 | 1 ~ 50 | 每页条数，官方接口上限 50 |
| `delayMinMs` / `delayMaxMs` | 400 / 900 | 0 ~ 10 000 / ≥ 下限 ~ 20 000 | 翻页之间的随机延迟，防风控 |
| `maxRetries` | 3 | 0 ~ 10 | 单页失败重试次数（仅 0 / 408 / 425 / 429 / 5xx 重试） |
| `requestTimeoutMs` | 15 000 | 1 000 ~ 120 000 | 单次请求超时（毫秒） |
| `maxPagesPerCategory` | 400 | 1 ~ 5 000 | 单卡池翻页上限，防止异常响应死循环 |

重试退避为 `400ms × 2^(n-1) + 抖动`（上限 8s）；响应带 `Retry-After` 时优先采用（上限 10s）。

### 导出数据

记录页与设置页都有「导出 CSV」与「JSON 备份」，导出的是当前账号的全部记录（不受当前筛选条件影响），写入系统「下载」目录：

- CSV：`arknights-gacha-<uid>-<时间戳>.csv`
- JSON：`arknights-gacha-<uid>.json`

## 注意事项

- 为了防止频繁请求触发 API 风控，同步过程中连续的请求之间会设置一定的延迟，因此若所需拉取页数较多，拉取时间会稍长一些，请耐心等待 ❤。
- Token 会过期：提示「Token 可能已失效」时，重新登录 <https://ak.hypergryph.com> 复制最新 Token 再添加一次即可（同名角色按 uid 覆盖凭证，记录不丢）。
- 同步按卡池串行执行，取消会立刻中断后续请求，已写入的记录保留。

## 免责声明

本项目为非官方工具，与 **鹰角网络 (Hypergryph)** 及其旗下组织/团体/工作室没有任何关联。游戏图片与数据版权归各自权利人所有。

- 本软件按“现状”提供，不保证可用性、稳定性或数据准确性；使用过程中造成的任何数据损失、功能异常或经济损失均由用户自行承担。
- 本软件仅供个人学习与研究使用，禁止商业化使用、再分发或提供任何增值服务；因违反上述限制产生的责任由使用者自行承担。
- 使用本软件需遵守所在地法律法规、游戏/平台服务条款及知识产权要求；如有合规/安全疑虑，请立即停止使用并卸载。
- 本项目不会采集或上传任何个人隐私，所有用户数据与登录凭据仅存储在本地；涉及的游戏数据均由用户自行选择导入/导出。

## 最后

如有建议或者问题，可以在 [Issues](https://github.com/WinterChocolates/Arknights-Gacha/issues) 提出。

Copyright &copy; 2026 [WinterChocolates](https://github.com/WinterChocolates), under MIT License.
