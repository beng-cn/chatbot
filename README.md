# Claude Chat - Go 聊天机器人

基于 Go 语言和 Claude API 的 Web 聊天机器人，支持流式对话和 Markdown 渲染。

## 功能

- 🚀 **流式响应** — 实时显示 Claude 的回复，无需等待完整生成
- 💬 **多轮对话** — 自动管理会话上下文，支持连续对话
- 📝 **Markdown 渲染** — 支持代码高亮、表格、列表等格式
- 🎨 **暗色主题** — 现代化 UI 设计，响应式布局，支持移动端
- 🔑 **安全** — API Key 仅存储在服务端，不暴露给前端

## 快速开始

### 1. 克隆项目

```bash
cd D:\chatbot
```

### 2. 配置环境变量

```bash
# 复制环境变量模板
copy .env.example .env

# 编辑 .env 文件，填入你的 Claude API Key
# CLAUDE_API_KEY=sk-ant-api03-你的密钥
```

### 3. 运行

```bash
go run main.go
```

### 4. 访问

打开浏览器访问 http://localhost:8080

## 技术栈

- **后端**: Go 1.25+ (标准库 net/http + embed)
- **AI**: Anthropic Claude Messages API (流式 SSE)
- **前端**: 原生 HTML/CSS/JS + marked.js

## 项目结构

```
chatbot/
├── main.go              # 入口
├── config/              # 配置
├── handler/             # HTTP 处理器
├── service/             # Claude API 服务
├── session/             # 会话管理
└── static/              # 前端静态文件
```

## API 端点

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/` | 聊天界面 |
| POST | `/api/chat` | 发送消息 (SSE 流式) |
| GET | `/api/health` | 健康检查 |

## 环境变量

| 变量 | 必填 | 说明 |
|------|------|------|
| `CLAUDE_API_KEY` | 是 | Anthropic API 密钥 |
| `PORT` | 否 | 服务端口 (默认 8080) |
| `CLAUDE_MODEL` | 否 | 模型名称 (默认 claude-sonnet-4-6) |
| `SYSTEM_PROMPT` | 否 | 系统提示词 |
