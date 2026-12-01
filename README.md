# 真果鉴 / 红果鉴

基于 Flutter 与 Go 原生核心构建的多端独立短剧应用。站源请求、解析、本机流代理、在线播放、下载合并及 Emby 导出均在设备端本地完成，不依赖远程自建服务。

- 当前源码版本：`0.2.84+2090`（开发快照）
- 支持平台：Android 手机 / Android TV / Windows x64 / macOS (Apple Silicon) / iOS

## 编译版本

| 编译方式 | 应用名称 | 说明 |
| --- | --- | --- |
| 默认（不加参数） | 红果鉴 | 单站源版（仅红果） |
| 追加 `--all-sources` | 真果鉴 | 全站源版（内置多站源聚合、独立站源管理与健康检测） |

## 核心特性

- **在线播放**：多端浏览、分类筛选、搜索与联想、直达播放、弹幕、画中画（Android）及桌面端画质增强（Windows）。
- **离线与导出**：批量分集下载、断点续传、校验合并本地成品与 Emby 目录 / NFO 导出。
- **本地多用户与互联**：分用户权限隔离、追剧与观看历史、配置备份恢复及局域网同步 / 推送播放。

## 快速构建与校验

依赖工具链：Flutter `3.47.4`、Dart `3.12+`、Go `1.24.1+`、Python `3.10+`、Node.js `24`（决策笔记校验）。

```sh
# 多端构建（省略 --all-sources 为红果鉴）
python3 scripts/build_android.py --all-sources --abi arm64-v8a --cn-mirrors
python3 scripts/build_windows.py --all-sources
python3 scripts/build_macos.py --all-sources
python3 scripts/build_ios.py --all-sources

# 决策笔记校验（修改笔记及提交前运行）
./scripts/verify-notes.sh
```

## 目录与工程规范

- `lib/`：Flutter 跨端界面、播放器控制、本地存储与 FFI 桥接
- `native/`：Go 原生核心（站源解析、本机流代理、缓存、下载调度与 C ABI）
- `android/`、`windows/`、`macos/`、`ios/`：各平台原生工程与品牌资产
- `scripts/`、`.github/workflows/`：多端构建、打包、测试、同步脚本与 CI 工作流
- `.agents/notes/`：架构与工程决策笔记；开发约定见 [AGENTS.md](AGENTS.md) 与 [CLAUDE.md](CLAUDE.md)
