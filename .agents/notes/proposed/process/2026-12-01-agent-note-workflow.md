# Agent Note: 引入决策笔记与校验门禁

Status: proposed

## Problem

随着多端功能、播放性能改造与站源适配持续演进，原有的项目文档方式存在两个结构性问题：

1. 旧版 `README.md` 长期累积至 1466 行（约 268 KB），将项目简介、架构调研、站源记录与历史版本流水账混排在一份文档中，且章节间版本与状态频繁出现前后不一致。
2. 零散记录文档缺乏统一目录结构与自动格式校验，跨会话开发时难以快速定位现有架构与跨模块契约。

## Proposal

在本仓库引入 `czm15053/write-notes-like-deepseek` 决策笔记体系，并以此重构项目文档结构：

1. **Skill 实体与多端入口**：在 `.agents/skills/write-notes-like-deepseek/` 安装实体副本并纳入版本控制；建立相对软链接 `.claude/skills/write-notes-like-deepseek` 供 Claude Code 复用；新增根目录 `CLAUDE.md`（仅含 `@AGENTS.md`）并更新 `AGENTS.md` 共享规则。
2. **本地校验入口**：本项目为 Flutter + Go + Python 多端仓库，根目录不建 `package.json`。新增可执行脚本 `scripts/verify-notes.sh`，串跑目录树与相对链接校验、格式校验、归档封印校验三项脚本。
3. **GitHub Actions 门禁**：新增 `.github/workflows/verify-notes.yml`，在 `push`（默认分支 `main`）和 `pull_request` 时以 `fetch-depth: 0`、Node.js 24 及 `AGENT_NOTE_ARCHIVE_BASE_REF` 基线执行同款三条校验命令。
4. **文档拆分**：
   - 在 `.agents/notes/{proposed,implemented,rejected,archived}/<类别>/yyyy-mm-dd-主题.md` 按需维护决策笔记，不预建空目录，不建 `INDEX.md`。
   - 将既有核心架构文档提炼为结构化笔记：[mpv 播放性能改造](../../implemented/architecture/2026-09-27-mpv-playback-performance.md)、[画质增强收窄至仅 Windows 桌面端](../../implemented/architecture/2026-09-22-video-enhancement-desktop-only.md)、[站源路由冻结与动态线路策略](../../implemented/architecture/2026-12-01-source-routing-freeze-and-downgrade.md)。
   - 重写 `README.md` 为简短项目介绍，不再在其中堆叠历史版本流水账。
5. **源码同步与忽略规则**：在 `.gitignore` 中单独忽略 `board.html` 与 `demo.html`；同步更新 `scripts/sync_source.py` 收录 `.agents/`、`CLAUDE.md` 与 `skills-lock.json`。

## Alternatives considered

- **继续在单一 `README.md` 中维护全部记录** — 优点是入口唯一、无需配置额外校验脚本；但单一文档随迭代快速膨胀，难以检索且容易产生内容冲突，因此拆分为精简 README 与结构化决策笔记。
- **在仓库根目录新增 `package.json` 并通过 `npm run verify-notes` 执行校验** — 优点是直接沿用上游 npm script 命令；但本项目为 Flutter + Go + Python 仓库，使用独立的 `scripts/verify-notes.sh` 可避免引入无关的根目录 Node 项目文件。

## Acceptance criteria

- `.agents/skills/write-notes-like-deepseek/` 为实体目录，`.claude/skills/write-notes-like-deepseek` 相对软链接解析正确。
- `AGENTS.md`、`CLAUDE.md`、`scripts/verify-notes.sh`（可执行）、`.github/workflows/verify-notes.yml` 与 `.gitignore` 配置齐备。
- 本地运行 `./scripts/verify-notes.sh` 与 `python3 -m unittest discover -s scripts -p 'test_*.py'` 全部通过。
- 推送至 `origin/main` 后，GitHub Actions 的 `Verify Agent Notes` 工作流在远程运行通过。

## Risks

- 首次运行 `./scripts/verify-notes.sh` 时 `npx tsx` 需联网拉取 `tsx` 缓存；离线环境需预先缓存。
- Windows 检出 `.claude/skills/write-notes-like-deepseek`（符号链接 mode `120000`）时需开启系统软链接支持或 `core.symlinks=true`。
