# Agent Note: 引入决策笔记与校验门禁

Status: implemented

## Problem

随着多端功能、播放性能改造与站源适配持续演进，原有的项目文档方式存在两个结构性问题：

1. 旧版 `README.md` 长期累积至 1466 行（约 268 KB），将项目简介、架构调研、站源记录与历史版本流水账混排在一份文档中，且章节间版本与状态频繁出现前后不一致。
2. 零散记录文档缺乏统一目录结构与自动格式校验，跨会话开发时难以快速定位现有架构与跨模块契约。

## Decision

本仓库采用 `czm15053/write-notes-like-deepseek` 决策笔记体系，并完成项目文档与校验门禁改造：

1. **Skill 实体与多端入口**：在 `.agents/skills/write-notes-like-deepseek/` 保存实体副本并纳入版本控制；`.claude/skills/write-notes-like-deepseek` 为相对软链接（`../../.agents/skills/write-notes-like-deepseek`，Git mode `120000`）；根目录维护 `CLAUDE.md`（首行 `@AGENTS.md`）与 `AGENTS.md` 共享开发约定。
2. **本地校验入口**：本项目为 Flutter + Go + Python 仓库，根目录不设 `package.json`。通过可执行脚本 `scripts/verify-notes.sh`（Git mode `100755`）在仓库根目录串跑目录树与相对链接校验、格式校验、归档封印校验三项脚本。
3. **GitHub Actions 门禁**：`.github/workflows/verify-notes.yml` 在 `push`（默认分支 `main`）和 `pull_request` 触发时，以 `fetch-depth: 0`、Node.js 24 及 `AGENT_NOTE_ARCHIVE_BASE_REF` 基线执行同款三条校验命令。
4. **文档拆分**：
   - 在 `.agents/notes/{proposed,implemented,rejected,archived}/<类别>/yyyy-mm-dd-主题.md` 按需维护决策笔记，不预建空目录，不建 `INDEX.md`。
   - 既有核心架构记录已沉淀为结构化笔记：[mpv 播放性能改造](../architecture/2026-09-27-mpv-playback-performance.md)、[画质增强收窄至仅 Windows 桌面端](../architecture/2026-09-22-video-enhancement-desktop-only.md)、[站源路由冻结与动态线路策略](../architecture/2026-12-01-source-routing-freeze-and-downgrade.md)。
   - `README.md` 重写为简短项目介绍，不再在其中堆叠历史版本流水账。
5. **源码同步与忽略规则**：`.gitignore` 单独忽略 `board.html` 与 `demo.html`；`scripts/sync_source.py` 收录 `.agents/`、`CLAUDE.md` 与 `skills-lock.json`。

## Alternatives considered

- **继续在单一 `README.md` 中维护全部记录** — 优点是入口唯一、无需配置额外校验脚本；但单一文档随迭代快速膨胀，难以检索且容易产生内容冲突，因此拆分为精简 README 与结构化决策笔记。
- **在仓库根目录新增 `package.json` 并通过 `npm run verify-notes` 执行校验** — 优点是直接沿用上游 npm script 命令；但本项目为 Flutter + Go + Python 仓库，使用独立的 `scripts/verify-notes.sh` 可避免引入无关的根目录 Node 项目文件。

## Consequences

- **收益**：`README.md` 保持简洁清晰；跨会话开发可通过 `.agents/notes/` 与 `rg --hidden` 快速检索现行架构与跨文件契约；本地 `./scripts/verify-notes.sh` 与远程 GitHub Actions 自动拦截目录结构、格式与相对链接错误。
- **代价与已知上限**：首次运行 `./scripts/verify-notes.sh` 时 `npx tsx` 需联网拉取 `tsx` 缓存；Windows 开发者检出 `.claude/skills/write-notes-like-deepseek` 符号链接时需开启系统软链接支持或 `core.symlinks=true`。

## Verification

- 本地运行 `./scripts/verify-notes.sh` 输出目录树、格式与归档封印三线通过，运行 `python3 -m unittest discover -s scripts -p 'test_*.py'` 全部 18 项通过。
- 推送 `234f8bcc9cfcdbb37ed493033e7159221a0a4dfa` 至 `origin/main` 后，远程 GitHub Actions `Verify Agent Notes`（run `46594703218`，job `verify`）已执行成功。
