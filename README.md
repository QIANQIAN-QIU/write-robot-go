# 写字机器人 Go 版 · Write Robot Go

基于 **Go 1.26 + Wails v2 + WebView2** 的 Windows 桌面写字机器人应用，覆盖「文字 → 排版 → `.gfont` 字形轨迹 → GRBL G-code → 串口书写」全链路，交互体验向 Word 靠齐。

**绿色软件**：所有配置、字体、数据库都放在 `WriteRobotGo.exe` 所在目录，不向 `%APPDATA%`、用户主目录或注册表写入运行数据。

---

## 下载预编译程序

[GitHub Releases](https://github.com/QIANQIAN-QIU/write-robot-go/releases) 提供 Windows x64 安装程序与绿色程序，二选一：

- **`WriteRobotGo_Setup.exe`（推荐）**：双击安装，自动创建桌面快捷方式、开始菜单项和安装目录下的 `font/` 文件夹，装完即可使用。
- **`WriteRobotGo.exe`（绿色免安装）**：下载后放到任意目录直接运行，软件会在 exe 同级创建 `font/` 等配置目录；把 `.gfont` 字体放进去，或在软件中从任意路径导入（会自动复制到 `font/`）。

两种形式均为绿色数据策略：所有配置、字体与数据库都在程序所在目录，不写入 `%APPDATA%` 或用户主目录。

---

## 核心特性

### 纸面编辑（Word 式）
- 直接点纸面任意一行输入；点击已有文字下方的空行会自动补行并落光标。
- 原生输入法（IME）友好：组合期间冻结光标与选区，拼音不会把光标推到后面的空行。
- 框选、拖选、双击选行、复制粘贴、`Tab` 制表、回车换行；失焦或调整字号后蓝色选区仍保留。
- `Ctrl + 滚轮` 缩放纸面；主页快捷条提供字号、行距、每页行数、行对齐、逐字字号、所选文字对齐（靠上 / 居中 / 靠下 / 分散）。
- 多页独立：输入、切页、设置均返回**当前页**预览，页面之间不串台；长文输入时视角稳定不跳动。

### 排版与字形引擎（`internal/engine`）
- `.gfont` 解析与写出：QQ TEA 16 轮 CBC 解密、Java UTF 元数据、ZIP 字形包、贝塞尔曲线采样。
- 确定性伪随机流：MT19937（`pymath`）与 `_randbelow` / `getrandbits` 语义，保证相同参数下排版与 G-code 可复现。
- 统一行定义契约：相邻横线之间成行，屏幕预览与 G-code 共用同一 `ProcessedChar.segments`，杜绝"所见非所写"。
- 横线本、方格纸、表格、自由绘制线条；表格支持合并单元格、对齐与字号钳制；长文本软换行与自动分页。
- **标点特殊处理**（缩放 + 顶/中/底对齐）在横线、方格、表格三种模式均生效，且优先于主页「所选对齐」。默认所有标点缩放倍率为 `1.0`，可在设置中心逐条编辑或删除。
- 逐字字号、逐字垂直对齐、分散对齐、字符微调、混排字体回退、缺字替换、旋转页面、坐标轴映射。

### 设备、书写与验证
- GRBL 串口连接（Win32 `CreateFile`，注册表枚举端口，毫秒级刷新）、`ok` 流控、超时保护、Jog / 回零 / 设原点 / 复位 / 续写。
- 34 项 GRBL `$$` 固件参数读写、`.wrd` / `.json` / `.txt` 项目导入导出、G-code / 轨迹 / 日志导出。
- `cmd/serialsim` 虚拟 GRBL 设备：TCP（`tcp://127.0.0.1:2323`）或 COM，接收全部下行数据，绘制 `drawing.png`，输出 `received.nc`、`segments.json` 与 `report.txt`，自动检查出界和笔迹偏差。
- `cmd/verify` 生成单页 G-code 与预期线段 JSON，供离线校验使用。

---

## 目录结构

```
go-wails/
├── main.go                    # Wails 入口，嵌入式前端资源与 WebView2 配置
├── app*.go                    # 应用控制器：Bootstrap / 预览 / 软换行 / 设备 / 文件
├── internal/
│   ├── engine/                # 排版、字体、G-code、GRBL、串口、规则、固件
│   │   ├── gfont.go           # .gfont 加解密与解析
│   │   ├── pipeline.go        # 统一排版管线（预览与 G-code 共用）
│   │   ├── table_layout.go    # 表格排版
│   │   ├── rowdefs.go         # 行定义与多页行坐标
│   │   ├── grbl.go            # GRBL 协议与发送状态机
│   │   ├── serial_windows.go  # Win32 串口
│   │   ├── pymath/rand.go     # 确定性 MT19937 伪随机流
│   │   └── settings.go        # 绿色路径与 setting.ini
│   └── store/store.go         # SQLite 模板 / 线条 / 预设（modernc.org/sqlite）
├── frontend/                  # 纯静态 HTML / CSS / JS，无 npm 构建步骤
│   ├── index.html
│   ├── style.css
│   ├── app.js
│   └── wailsjs/               # 由 wails generate module 生成的绑定
├── cmd/
│   ├── serialsim/             # 串口 / TCP 模拟器与笔迹绘图校验
│   └── verify/                # G-code 与线段校验工具
├── installer/WriteRobotGo.iss # Inno Setup 安装脚本
└── go.mod / go.sum / wails.json
```

---

## 环境要求

- Windows x64
- [Go 1.26+](https://go.dev/dl/)（纯 Go 依赖，无需 cgo）
- [Wails v2 CLI](https://wails.io/docs/gettingstarted/installation/)（v2.17.5）
- Microsoft Edge WebView2 Runtime（或带有内嵌 WebView2 内核的 Edge）
- 可选：[Inno Setup 6](https://jrsoftware.org/isinfo.php)（仅打包安装程序时需要）

---

## 构建

前端为纯静态资源，通过 `//go:embed all:frontend` 嵌入二进制，**不需要 npm install / npm run build**。

```bash
cd go-wails

# 构建主程序（输出 build/bin/WriteRobotGo.exe）
wails build -o WriteRobotGo.exe

# 构建串口模拟器
go build -o build/bin/serialsim.exe ./cmd/serialsim

# 构建 WiFi 转串口桥（给只支持串口的其它写字机软件用；Wails 程序必须带 desktop,production 标签）
go build -tags "desktop,production" -ldflags "-H=windowsgui" -o build/bin/WifiSerialBridge.exe ./cmd/wifiserial

# 运行测试与静态检查
go test ./...
go vet ./...
```

> 若 `wails` 找不到 `go`，把 Go 的 `bin` 目录加入 `PATH`（例如 `C:\Program Files\Go\bin`）。
> 单元测试默认从仓库上级目录的 `gfont/` 读取示例字体，也可通过 `WR_TEST_FONT` 指定任意 `.gfont` 路径。

### 打包安装程序（可选）

```bash
"E:\Program Files (x86)\Inno Setup 6\ISCC.exe" installer/WriteRobotGo.iss
```

脚本将主程序打到 `installer/output/WriteRobotGo_Setup.exe`，可选创建桌面快捷方式，安装目录含 `font/` 子目录；卸载时不删除用户字体。

---

## 使用说明

1. **加载字体**：可从任意路径选择 `.gfont`，软件会自动复制一份到 `<exe>/font/`，支持在字体列表中删除。
2. **直接打字**：点击纸面任意行即可输入；点击下面的空行会补齐换行并定位。
3. **主页快捷条**：字号、行距、每页行数、行对齐、所选字号、所选对齐；按住 `Ctrl` 滚动鼠标滚轮缩放。
4. **标点规则**：设置中心 →「标点」，可为每个标点单独设置缩放倍数与垂直对齐；默认全部为 `1.0`。
5. **连接设备**：「连接设备」里选 USB 转串口对应的 COM 口（115200），或连本机模拟器 `tcp://127.0.0.1:2323`，或走 WiFi（见下节）。
6. **书写**：生成 G-code 后可预览笔迹、检查出界与偏差，再发送到 GRBL。

### WiFi 连接（BtWriter WiFi 固件，TCP 23）

支持 WiFi 固件的写字机在热点 / 路由器网络中监听 **TCP 23**，直接收发 GRBL 协议，与 USB 串口 115200 完全一致。软件「连接设备」顶部新增 **WiFi 连接** 卡片：

- **手动输入 IP**：默认热点地址 `192.168.0.1`、端口 `23`（也接受 `192.168.0.1:23`、`tcp://ip:23`、`http://grblesp.local/` 等写法），点「连接 WiFi」即可。连上后书写、续写、手动控制、固件参数等全部功能照常走该连接。
- **扫描局域网**：点「扫描局域网」，软件会并发扫描本机各网卡所在 /24 网段（以及 `192.168.0.1`）的 23 端口，并用 GRBL 状态查询 `?` 验证设备，列出找到的 `IP:23 · 状态`，点一下即连接并填入地址。
- 使用前提：电脑先连上写字机热点 `GRBL_ESP`（密码 `12345678`）或与写字机连同一路由器；ESP32 仅支持 2.4GHz。
- 同一时间固件只接受一个 TCP 客户端，连接新设备前软件会自动断开旧连接。

### WiFi 转串口桥（给只支持串口的其它写字机软件用）

`build/bin/WifiSerialBridge.exe`（源码 `cmd/wifiserial`）把 WiFi 写字机的 **TCP 23** 变成一对**虚拟串口**，让只认 COM 口的旧软件（串口助手、老版上位机等）通过 WiFi 连接写字机。它只做原样的字节转发，不解析 G 指令，所以任何 GRBL 串口软件都能用。

`WifiSerialBridge.exe` **已内置 com0com 3.0.0.0 签名版驱动安装包**（源码 `internal/vserial/assets/`），不用单独下载安装：

- **没装驱动时**：② 虚拟串口会显示「未检测到 com0com（可一键安装）」，点「安装驱动并创建串口对」会弹出 UAC 管理员授权，程序自动把内置安装包解到临时目录并静默安装驱动（`/S`），装好后立刻用空闲 COM 号创建端口对（例如 `COM20 ⇄ COM21`）。
- **已装驱动时**：按钮变为「自动创建串口对」，再点一次会用新的空闲 COM 号再建一对。
- **卸载驱动**：② 卡片右上角「卸载驱动」会调用 com0com 自带的 `uninstall.exe /S`（同样弹 UAC），卸载全部虚拟串口对；卸载前需先停止桥接。

说明：内置安装包是 com0com 3.0.0.0 signed（来源 <https://github.com/vovsoft/com0com>，SHA256 与签发者信息见 `internal/vserial/assets/README.txt`）；NSIS 安装器外壳本身未签名，但安装出的 `com0com.sys` / `com0com.cat` 驱动签名有效（签发者 Christos Nikolaou）。如果你已用其它虚拟串口软件（如 VSPD）建好端口对，也可以在「手动选择端口」里直接选本程序要占用的一端。程序会：

1. **① WiFi 写字机**：填 IP（默认 `192.168.0.1`）或点「扫描局域网」从列表选设备（与主程序同一套扫描逻辑）。
2. **② 虚拟串口**：选好端口对即可——本程序占用一端（如 `COM21`），**其它软件连接另一端 `COM20`**（界面会明确写出哪个给其它软件用）。
3. **③ 启动桥接**：选好波特率（默认 115200）后点「开始桥接」，界面显示 `✓ 桥接运行中` 及双向字节计数；其它软件里打开提示的串口（如 `COM20`、115200 8N1）即可正常书写。

注意：
- 固件在 Alarm（`$22=1` 回零使能且未回零）状态下不执行移动指令，需要先在其它软件里发一次 `$X` 解锁（或先回零）。
- 同一时间固件只接受一个 TCP 客户端；桥接运行期间不要让主程序或其它软件再直接连 WiFi IP。
- 驱动/工具均为绿色：桥接工具不写注册表配置，只在自己的 `.webview2_bridge/` 存放 WebView2 缓存。

### 绿色软件文件位置

全部位于 `WriteRobotGo.exe` 同级目录，可在设置中心查看：

| 文件 / 目录 | 用途 |
|---|---|
| `setting.ini` | INI 格式主配置 |
| `font.json` | 字符微调 |
| `char_sizes.json` | 逐字字号 |
| `char_align.json` | 逐字垂直对齐与分散区间 |
| `write_robot.db` | SQLite：模板、线条、预设 |
| `font/` | 用户导入的 `.gfont` 字体 |
| `.webview2/` | WebView2 本地数据 |

---

## 串口排障

- **选对端口**：Windows 上 `COM3` / `COM4` 经常是蓝牙虚拟串口（设备路径含 `BthModem`），打开会报 `Access is denied` 或「信号灯超时」。请在设备管理器 →「端口 (COM 和 LPT)」找带 `USB-SERIAL` / `CH340` / `PL2303` 的 COM 号；软件在误选蓝牙端口时会直接给出提示。
- **端口被占用**：Windows 串口同一时间只能被一个程序独占打开。关闭其它正在使用该串口的程序（串口助手、另一个写字机器人窗口等），必要时重新插拔 USB。

### 为什么之前「怎么都连不上」（已修复）

早期版本在真实 GRBL 设备上始终连不上 COM 口，根因是串口参数与读取超时三处问题叠加，现已全部修复并加入回归测试：

1. **DTR/RTS 被清零**：打开串口时 DCB 控制位只保留了 `fBinary`，`fDtrControl` / `fRtsControl` 被置为 DISABLE；部分 USB 转串口板在 DTR/RTS 为低时不响应。现改为 `Flags = 0x1011`（`fBinary | fDtrControlEnable | fRtsControlEnable`）并显式 `SETDTR` / `SETRTS`。
2. **停止位设成了 1.5 位**：Win32 中 `ONESTOPBIT = 0`、`ONE5STOPBITS = 1`，旧代码写 `StopBits = 1` 实际是 8N1.5，设备帧格式不匹配。现改为 `StopBits = 0`（标准 8N1）。
3. **读取超时配置导致连接卡死**：旧 `CommTimeouts` 为 `(20, 5, 1000)`，无数据时同步 `ReadFile` 会阻塞 `5 × 4096 + 1000 ≈ 21.5 秒` 后返回「0 字节、无错误」；`bufio.Reader.ReadString` 收到 `(0, nil)` 会继续读取，导致连接时读启动 banner 永久卡住，界面表现为「一直连不上」。现改为 `(MAXDWORD, MAXDWORD, 2000)`（空闲 2 秒返回），`Read` 读到 0 字节时返回 `os.ErrDeadlineExceeded`，并为串口实现了 `SetReadDeadline`。

排查时可用下面的命令在真实设备上验证串口参数与 GRBL 握手（无设备或端口被占用时测试会自动跳过）：

```bash
go test -v -run "TestOpenSerialDCBLayout|TestGRBLRealDeviceHandshake" ./internal/engine
```

---

## 验证工具

### 1. 模拟器端到端校验

```bash
# 终端 1：启动虚拟 GRBL 设备（监听 TCP 2323，输出到本地目录）
serialsim.exe -addr 127.0.0.1:2323 -out ./sim_output

# 在软件「连接设备」中点「连接本机串口模拟器」，发送 G-code
```

模拟器会把收到的全部数据保存为 `received.nc`，按 G-code 复现笔迹绘制 `drawing.png`，并与预期预览线段（`-expected segments.json`）比对，输出 `report.txt`（笔画数、墨迹长度、出界点数、最大偏差）。

离线模式（直接验一份 G-code 文件）：

```bash
serialsim.exe -gcode path/to/out.nc -out ./sim_output -expected segments.json
```

### 2. 排版与 G-code 生成校验

```bash
go run ./cmd/verify -font path/to/font.gfont -text "写字机器人" -segments-json segments.json -out out.nc
serialsim.exe -gcode out.nc -expected segments.json -out ./sim_output
```

`cmd/verify` 输出排版后的 G-code 与纸面坐标系预期线段 JSON，`serialsim` 会按真实笔迹复现并给出偏差报告，用来验证"预览即所写"。

---

## 许可

源码按仓库声明使用；第三方依赖见 `go.mod`（Wails v2、golang.org/x/sys、modernc.org/sqlite 等各自遵循其上游许可证）。导入的 `.gfont` 字体版权归各自所有者所有。
