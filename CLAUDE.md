# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## 启动与运行

```bash
# 开发启动（需要 GROQ_API_KEY 环境变量）
GROQ_API_KEY=... go run main.go

# 构建二进制（运行时需在项目根目录执行，模板从工作目录读取）
go build -o inkwell .

# 代码检查
go vet ./...
```

环境变量：
- `GROQ_API_KEY`（必填）— Groq API 密钥
- `DB_PATH`（可选）— SQLite 文件路径，默认 `ewords.db`
- `GROQ_MODEL_PRIMARY` / `GROQ_MODEL_FALLBACK`（可选）— 覆盖默认 AI 模型

监听端口目前固定为 `9090`（`config.go` 尚未读取 `PORT` 环境变量）。

无测试文件，无需运行测试命令。

## 架构概述

Inkwell 是英语单词收集与解释 Web 应用：**添加单词 → AI 生成解释 → 按词库/星标浏览**。复习（SRS）功能已永久下线；数据库中的 `review_logs` 表和 SRS 相关列仅作为历史数据保留，不再写入。

技术栈：Go 标准库 HTTP + SQLite（`go-sqlite3`）+ HTMX（前端无构建步骤）。

### 包职责

| 包 | 职责 |
|---|---|
| `config` | 从环境变量加载配置 |
| `db` | 打开 SQLite，embed 执行全部迁移 SQL |
| `models` | 所有 SQL 操作函数（无 ORM） |
| `freq` | embed 词频 CSV，查词的 CEFR/频率/推荐度 |
| `handlers` | HTTP 处理器 |

### 关键设计决策

**handlers/db.go 包装层**：`handlers` 通过 `handlers/db.go` 调用 `models` 包，该文件用小写函数名做一层转发，目的是避免 handler 直接引用大写导出名，同时保持 `models` 对外可用。修改数据层时两处都需要看。

**HTMX 双模式**：每个 handler 都检查 `isHTMX(r)`（检测 `HX-Request` header），同一路由对普通请求返回完整页面，对 HTMX 请求用 `Renderer.Fragment()` 只返回 partial。

**模板系统**：`Page()` 和 `Fragment()` 都是每次请求时 `ParseFiles`（按需加载），不缓存，避免多页面 `{{define}}` 命名冲突。`Page()` 始终加载全部 partials 供内嵌 HTMX 调用使用。

**AI 两级模型**：主调用默认 `openai/gpt-oss-20b`，JSON 解析失败时自动降级到 `openai/gpt-oss-120b` 重试；模型名可用 `GROQ_MODEL_PRIMARY` / `GROQ_MODEL_FALLBACK` 覆盖。上下文翻译优先用 fallback 模型（质量优先）。

**数据库迁移**：SQLite 不支持 `ADD COLUMN IF NOT EXISTS`，`db.applyMigration()` 通过捕获 `"duplicate column name"` 错误来实现幂等迁移。新增字段需创建新迁移文件并在 `db/db.go` 的 slice 中追加。

**外部 API 接口**：`POST /words` 同时支持 `application/json`（浏览器扩展调用）和 `application/x-www-form-urlencoded`（表单提交），根据 `Content-Type` header 区分响应格式。

**词频评级优先级**：`EnsureAI()` 中先查本地 `freq` 词表（原形和原词），命中则用本地数据，未命中才用 AI 返回的 CEFR 等级生成评级。

**词库**：内置 1=NGSL 1.2 核心词表（默认浏览）、2=我的词库（默认写入）、3=不够熟练（`kind='starred'` 的星标视图，不是独立存储桶）。`words.word` 全局唯一（COLLATE NOCASE），同一个词只能属于一个词库。

### 数据库

单文件 SQLite，WAL 模式，`MaxOpenConns=1`。AI 字段拆存为多处 JSON 字符串（`ai_meaning`、`ai_examples`、`ai_scenarios`、`ai_collocations`）+ 纯文本（`ai_memory_tip`、`ai_etymology`），解析在 `handlers/ai.go` 的 `parseAI()` 中进行。复习相关表和字段仅作为历史数据保留，不再写入。
