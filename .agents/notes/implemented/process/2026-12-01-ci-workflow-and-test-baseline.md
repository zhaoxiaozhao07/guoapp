# Agent Note: 拆分 CI 检查与多端打包工作流并修复全量测试基线

Status: implemented

## Problem

仓库原有的 `.github/workflows/build.yml` 存在三类问题导致 GitHub Actions 长期失败或冗余取消：

1. 日常推送（含纯文档/决策笔记修改）均触发完整的 `checks` 与 4 端 × 2 变体发布打包任务，连续推送频繁产生 `cancelled` 记录并浪费构建时长；且 GitHub Actions 不支持在同一 `push` 触发块下同时配置 `tags` 与 `paths-ignore`。
2. `checks` 阶段存在两批历史未同步的测试失败，阻断所有构建：Go 侧 5 项红果游标持久化测试未固定 `MaxPagesPerSort=1`、1 项榜单缓存测试未处理第 1 页无 `page` 查询参数、2 项全站源授权测试未跟进 0.2.84 恢复 `dsd`；Flutter 侧 18–19 项旧用例仍断言已改版的 UI（下载合集折叠、详情选集折叠、追剧菜单、`RemoteEpisodeButton`、多用户管理员密码校验、统一 AAC-LC 规范编码、移除 VIP 确认弹窗等）。
3. `build.yml` 的 Android job 仍配置 JDK `17`，与当前工程 Gradle `9.3.1` + AGP `9.1.0` 要求的 JDK `21` 不匹配；旧版 `actions/checkout@v4` 等 Action 在 Node.js 24 Runner 上持续产生弃用告警。

## Decision

1. **工作流职责拆分**：
   - 新增 `.github/workflows/ci.yml`（`CI Checks`）：监听 `push`（`main` / `master`）与 `pull_request`，通过 `paths-ignore` 排除 `README.md`、`AGENTS.md`、`CLAUDE.md`、`skills-lock.json`、`.agents/**`、`.claude/**`、`scripts/verify-notes.sh` 与 `.github/workflows/verify-notes.yml`，专门执行全套双版本静态检查与自动化测试（Python 单测、`dart format`、`dart analyze`、双版本 `flutter test`、双版本 `go test -race`）。
   - 保留并调整 `.github/workflows/build.yml`（`Build app packages`）：改为仅由 `v*` 标签推送与手动 `workflow_dispatch` 触发，先跑全量 `checks`，再并行打包 Android、Windows、iOS、macOS 双版本制品。
   - `.github/workflows/verify-notes.yml` 保持独立并作为 `main` 分支保护的必需状态检查 `verify`。
2. **构建环境与 Action 升级**：
   - Android job 升级至 `java-version: '21'`，匹配 Gradle `9.3.1` 与 AGP `9.1.0`。
   - `ci.yml` 与 `build.yml` 中的官方 Action 升级至原生支持 Node.js 24 的主版本（`checkout@v7`、`setup-go@v7`、`setup-python@v7`、`setup-java@v6`、`upload-artifact@v7`）。
3. **测试基线同步与测试钩子**：
   - 在 `lib/player_screen.dart` 为 `PlayerScreen` 增加 `@visibleForTesting` 静态注入点 `debugPlayerFactory` 与 `debugVideoBuilder`（默认 `null`，不影响运行时行为），使经由 `DetailScreen` / `PlaybackLaunchScreen` 间接跳转 `PlayerScreen` 的测试能够注入 `ScriptedPlayer`。
   - 同步更新 Go（`app_build_test.go`、`app_catalog_persistence_test.go`、`provider_rankings_test.go`）与 Flutter（`app_build_test.dart`、`downloads_test.dart`、`interface_test.dart`、`library_features_widget_test.dart`、`media_library_test.dart`、`sources_test.dart`、`television_test.dart`、`theme_test.dart`、`widget_test.dart`）测试夹具和断言至现行实现。

## Alternatives considered

- **在单一 `build.yml` 中用 job 级 `if` 控制是否跳过构建且不做 `paths-ignore`** — 优点是只维护一个 YAML 文件；但纯文档/笔记改动仍会启动 Runner 跑完整 `checks`，且无法同时在 `push` 中使用 `tags` 与 `paths-ignore`，因此拆分为 `ci.yml` 与 `build.yml`。
- **暂时在 CI 中关闭或跳过失败的 Flutter / Go 测试** — 优点是改动最小；但会失去日常回归保护，维护者明确要求全量修绿并保持双版本测试门禁，因此完整修复所有失败测试。

## Consequences

- **收益**：纯文档/笔记提交只触发轻量的 `Verify Agent Notes`（约 15 秒），不再浪费多端构建队列；代码提交触发 `CI Checks` 全量双版本测试保护；发版打 `v*` 标签或手动触发 `Build app packages` 即可产出 4 端双版本安装包且 Android JDK 版本正确。
- **代价与已知上限**：`ci.yml` 与 `build.yml` 共用同一套 `checks` 步骤定义，后续调整检查命令时需同步维护两处（或抽成可复用工作流）；`build.yml` 4 端实际打包结果仍待打标签或手动 `workflow_dispatch` 实测确认。

## Verification

- 本地全套命令全部通过：
  - `./scripts/verify-notes.sh`
  - `python3 -m unittest discover -s scripts -p 'test_*.py'`
  - `dart format --output=none --set-exit-if-changed lib test integration_test test_driver`
  - `dart analyze lib test integration_test test_driver`
  - `flutter test --dart-define=DISABLE_REMOTE_IMAGES=true`（165 项全过）
  - `flutter test --dart-define=DISABLE_REMOTE_IMAGES=true --dart-define=ALL_SOURCES=true`（165 项全过）
  - `cd native && go test -race ./...` 与 `go test -race -ldflags="-X duanjuapp/native/core.buildAllSources=true" ./...`
