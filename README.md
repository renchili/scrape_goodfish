# scrape（闲鱼监控 Demo）

一个基于 `chromedp` 的闲鱼搜索结果监控程序：启动浏览器后由用户在闲鱼页面内完成登录、输入搜索词与筛选条件，程序锁定搜索结果页 URL 后按固定间隔刷新并输出“新增商品”列表。

## 功能

- 自动寻找本机 Chrome/Chromium 可执行文件（支持 `CHROME_PATH` 指定）
- Windows 下支持内置 `chrome-win64.zip`（构建时启用 tag）
- 复用浏览器 Profile 目录以尽可能保留登录态
- 用户在闲鱼页面内手动设置搜索词/筛选条件后自动开始监控
- 定时刷新、去重输出新增商品
- `-debug/--debug` 输出脱敏调试日志到本机缓存目录

## 环境要求

- Go（模块方式）
- 可用的 Chrome/Chromium（Windows 推荐安装 Chrome；WSL/Linux 可安装 chromium）

依赖：
- `github.com/chromedp/chromedp`

## 运行（WSL / Linux）

1) 安装 Chromium（示例）：
- Debian/Ubuntu：`sudo apt-get install -y chromium-browser`（不同发行版包名可能不同）

2) 运行：
- 推荐（编译整个包）：`go run .`

可选：显式指定浏览器路径
- `export CHROME_PATH=/usr/bin/chromium-browser`
- `go run .`

## 运行（Windows）

推荐把 `scrape.exe` 放到本地磁盘路径（例如 `C:\scrape\`），不要在 `\\wsl.localhost\...` 这种 UNC 路径下双击运行。

- 直接运行：`scrape.exe`
- 开启调试日志：`scrape.exe -debug` 或 `scrape.exe --debug`

## Windows 内置 Chromium（可选）

项目提供了 [build_exe.sh](file:///home/rody/project/scrape/build_exe.sh) 用于在构建前自动下载 `chromium/chrome-win64.zip`（Chrome for Testing，win64），然后使用 `-tags embed_chromium` 构建：

- `bash build_exe.sh`

可选：为了可复现构建，你也可以固定下载链接：
- `CHROME_ZIP_URL="https://..." bash build_exe.sh`

不使用内置时可直接构建（依赖系统 Chrome/Edge 或 CHROME_PATH）：
- `GOOS=windows GOARCH=amd64 go build -o scrape.exe .`

## 使用方式（页面内操作）

1) 程序会打开闲鱼首页
2) 你在页面里完成：
   - 登录（首次运行）
   - 在搜索框输入关键词并点搜索
   - 设置筛选条件（例如价格区间、排序等）
3) 程序检测进入搜索结果页并锁定 URL 后开始监控
4) 后续按刷新间隔自动刷新并输出新增商品

## 登录态说明

- 程序使用 `chromedp.UserDataDir(...)` 指定 Profile 目录来尽可能复用登录态。
- 登录是否能跨会话长期保留取决于站点策略（例如是否勾选“记住登录/免登录”）。
- 不要同时运行多个实例共用同一个 Profile 目录，否则可能触发 Chrome Profile Lock 导致启动失败。

## 调试日志（脱敏）

使用 `-debug/--debug` 后会生成日志文件（路径会在控制台打印），日志不会记录用户敏感信息：
- 不写入包含 query 的完整 URL（会做脱敏）
- 不写入真实 profile 路径（仅记录 hash）

## 常见问题

### 1) `go run main.go` 报未定义符号
请用 `go run .`，不要只跑单文件。

### 2) `chrome failed to start`
常见原因：
- Profile 目录无权限/被占用（多实例共用、残留锁）
- 从 `\\wsl.localhost\...` 目录双击运行（路径限制/权限问题）

建议：
- 把 exe 放到 `C:\scrape\` 这类本地目录
- 关闭所有由本程序打开的 Chrome 窗口后再启动
- 必要时删除 Profile 目录里的 `Singleton*` 锁文件（谨慎）

## 免责声明

本项目仅供学习与个人研究使用。使用前请遵守目标网站的服务条款与当地法律法规。