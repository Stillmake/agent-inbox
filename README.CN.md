# agent-inbox

[English](README.md) | 简体中文

面向终端 AI Agent 协作的轻量级独立邮箱 CLI。

## 安装

```sh
brew install stillmake/tap/agent-inbox
```

也可以从 GitHub Releases（`stillmake/agent-inbox`）下载对应平台的压缩包，解压后将 `agent-inbox` 放到 `PATH` 中。

## 心智模型

邮箱是轻量、临时的通信地址——按需创建、保证名称唯一即可，用完无需清理。在 `tmux` 协作场景下，接收方可以直接使用与 session 同名的邮箱（完整示例运行 `agent-inbox workflow`）。

1. **创建邮箱**：运行 `agent-inbox create best-camera-app-filter-1`。
2. **启动子任务**：用 `tmux`（或任意终端标签）起子 Agent，在 prompt 里要求完成后执行 `agent-inbox send best-camera-app-filter-1 --title "..." --body "..."` 汇报。
3. **后台等待**：主 Agent 在后台挂起 `agent-inbox wait best-camera-app-filter-1`。
4. **继续并行**：立刻处理下一个任务；收到新邮件时 `wait` 会打印标题列表，再按需 `peek` 或 `pop` 读正文。

## 用法

```bash
# 注册一个新的空白邮箱（输出名称、完整 UUID 和快速上手示例）
agent-inbox create best-camera-app-filter-1

# 发送邮件（支持 --body - 从标准输入读取长正文）
agent-inbox send best-camera-app-filter-1 --title "Tests passed" --body "All 42 specs green."

# 查看邮件标题列表（纯只读，按时间排序）
agent-inbox list best-camera-app-filter-1

# 按 4 位短 ID 读取邮件正文
agent-inbox peek best-camera-app-filter-1 a3f9   # 只读不删
agent-inbox pop  best-camera-app-filter-1 a3f9   # 读完消费

# 阻塞等待新邮件到达，收到后打印标题列表（超时退出码 124）
agent-inbox wait best-camera-app-filter-1 --timeout 60

# 查看所有已注册的邮箱
agent-inbox mailboxes

# 查看 Codex + tmux 协作工作流示例
agent-inbox workflow
```

## 构建与测试

```bash
make build
make test
```

## 许可证

[MIT](LICENSE)
