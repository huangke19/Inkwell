# Inkwell

Inkwell 是一个给中文母语者使用的英语单词收集与解释应用：划词收词、AI 生成解释，并按词库和星标整理查看。复习（SRS）功能已永久下线。

技术栈很直接：Go 标准库 HTTP + SQLite + HTMX，无前端构建步骤，默认运行在 `9090` 端口。

## 核心功能

- 添加单词并保存上下文、页面标题、来源 URL
- 调用 Groq 生成音标、英中文释义、例句、使用场景和记忆提示
- 词形归一化，优先解释原形词条
- 本地词表 + CEFR 评级，给出频率和推荐等级
- 词库切换（NGSL 核心词表 / 我的词库）与「不够熟练」星标视图
- 支持按英文、中文释义和 CEFR 等级组合筛选，按评级、时间或字母排序
- 按 `/` 聚焦搜索框，点击单词旁的扬声器可直接听发音
- 收词时可选填语境，点击右上角的月亮切换深色模式
- 例句翻译自测，纯客户端练习
- 浏览器扩展支持划词收词和右键收词

## 项目结构

```text
.
├── main.go
├── config/
├── db/
├── handlers/
├── models/
├── freq/
├── templates/
├── static/
├── extension/
├── start.sh
├── stop.sh
└── deploy-vps.sh
```

## 运行要求

- Go 1.26.1 或更高
- 可用的 `GROQ_API_KEY`

## 快速开始

```bash
git clone https://github.com/huangke19/Inkwell.git
cd Inkwell
cp .env.example .env
```

编辑 `.env`：

```bash
GROQ_API_KEY=your_groq_api_key_here
DB_PATH=ewords.db
```

启动：

```bash
./start.sh
```

访问 [http://localhost:9090](http://localhost:9090)

停止：

```bash
./stop.sh
```

如果不用脚本，也可以直接运行：

```bash
export GROQ_API_KEY=your_groq_api_key_here
go run main.go
```

## 开发说明

- 数据库默认是 `ewords.db`
- 服务端口当前固定为 `9090`
- 启动时会自动执行 SQLite migration
- 模板在启动时编译，修改 HTML 后需重启服务。更新长期缓存的静态资源时需同步更新对应的 `?v=` 版本号
- 前端以服务端模板 + HTMX 为主，样式集中在 `static/style.css`

## 浏览器扩展

扩展目录在 `extension/`，默认连接远程部署地址 `http://204.44.87.100:9090`。

如果你把 Inkwell 部署到别的地址，可以在扩展里用 `chrome.storage.local.inkwellBase` 覆盖服务地址，或同步修改：

- `extension/content.js`
- `extension/popup.js`
- `extension/manifest.json`

## 部署

仓库内置 VPS 部署脚本：

```bash
./deploy-vps.sh
```

如果要把本地数据库一并同步到服务器：

```bash
./deploy-vps.sh --with-db
```

可通过这些环境变量覆盖默认部署目标：

- `INKWELL_REMOTE_HOST`
- `INKWELL_REMOTE_DIR`
- `INKWELL_REMOTE_SERVICE`
- `INKWELL_REMOTE_URL`

## 当前限制

- 没有用户系统，默认单机使用
- 没有鉴权，不适合直接暴露到公网
- 扩展默认连接远程地址
- SRS 复习功能已下线，只保留收词、解释浏览和星标整理
