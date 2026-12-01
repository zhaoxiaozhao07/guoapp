# 真果鉴开发约定

## 项目目标

构建 Flutter 多端独立应用。站源请求、解析、在线播放及后续下载、合并均在设备端完成；成品不依赖旧短剧库程序、旧项目路径或远程自建服务。可以迁移已经验证的业务逻辑，并将依赖一并纳入本项目。

## 技术栈与目录职责

- 技术栈：Flutter `3.47.4` / Dart `3.12+`（跨端界面与播放器控制）、Go `1.24.1+`（原生核心与 C ABI / FFI 桥接）、Python `3.10+`（多端构建、签名、打包与源码同步脚本）、Node.js `24`（仅用于运行决策笔记校验脚本，不建根目录 npm 项目）。
- `lib/`：Flutter 页面、播放器、本地用户、FFI 桥接、下载与媒体处理。
- `native/core/`、`native/bridge/`：设备端站源抓取解析、本机流代理、缓存、下载调度、目录迁移与 C ABI 导出。
- `android/`、`windows/`、`ios/`、`macos/`：各平台原生工程与品牌资产。
- `assets/`、`packages/`：品牌图标、Windows 画质增强 Shader 与固定媒体依赖插件。
- `scripts/`、`.github/workflows/`：多端构建、签名、打包、验证、源码同步脚本与 GitHub Actions 工作流。
- `test/`、`integration_test/`、`test_driver/`：Dart 单元测试、组件测试与设备端集成回归用例。
- `.agents/skills/write-notes-like-deepseek/`：决策笔记 Skill 实体副本（`.claude/skills/write-notes-like-deepseek` 为相对软链接）。
- `.agents/notes/`：项目决策笔记目录，按生命周期与类别存放架构、行为、站源与流程决策。

## 优先级与交付

1. Android 手机和 Windows 电脑同为第一优先级。
2. Android TV 第二优先级，适配遥控焦点与电视布局。
3. iOS 最后实施，单独处理原生媒体库和后台任务限制（macOS 为已接入的桌面辅助平台）。
4. 首版优先完成可用的在线播放闭环：浏览、搜索、剧集详情、选集、播放、错误重试。
5. 其他功能按 README.md 中的待办顺序逐项实现，完成后更新状态。不要为了未到优先级的功能推迟首版。

## 决策笔记规范

决策笔记体系来自 czm15053/write-notes-like-deepseek，安装于 2026-12-01。

- 改行为、架构、跨文件契约、工具链、测试策略、存储/传输/配置格式前，先读 `.agents/skills/write-notes-like-deepseek/SKILL.md`，检索并更新对应决策笔记；纯格式、样式或机械改动不立笔记。
- 路径规范：`.agents/notes/{proposed,implemented,rejected,archived}/<类别>/yyyy-mm-dd-主题.md`。类别只能是 `feature`、`bug-fix`、`simplification`、`architecture`、`process`、`testing`。只建用到的目录；不加 `INDEX.md`。
- 生命周期：新决策先写 `proposed`；落地后与相应变更同步转入 `implemented`，保留首次提出日期。写真实备选，先写最强理由，再解释取舍；没有就写「无」。被否但具防坑价值的提案转 `rejected` 冻结；被完全取代且仍有历史参考价值的 `implemented` 笔记通过归档脚本封存至 `archived`。
- 写完或更新笔记以及提交前，从项目根目录运行 `./scripts/verify-notes.sh`；失败先修。重要提交只需指向相关笔记，不把长篇理由搬进提交说明。
- 提交风格沿用中文约定式提交前缀（`feat:`、`fix:`、`docs:`、`refactor:`、`chore:`、`style:`），简洁说明变更事实并可附带对应笔记路径。

## 常用命令

- 校验决策笔记：`./scripts/verify-notes.sh`
- 构建 Android / Windows / macOS / iOS：
  - `python3 scripts/build_android.py [--all-sources] [--abi arm64-v8a] [--cn-mirrors]`
  - `python3 scripts/build_windows.py [--all-sources]`
  - `python3 scripts/build_macos.py [--all-sources]`
  - `python3 scripts/build_ios.py [--all-sources]`
- 集中检查命令：
  - `python3 -m unittest discover -s scripts -p 'test_*.py'`
  - `dart format --output=none --set-exit-if-changed lib test integration_test test_driver`
  - `dart analyze lib test integration_test test_driver`
  - `flutter test --dart-define=DISABLE_REMOTE_IMAGES=true [--dart-define=ALL_SOURCES=true]`
  - `cd native && go test -race ./...`
- 收尾同步：`python3 scripts/finish_task.py --message "本次实际完成的变更"` 与 `python3 scripts/sync_source.py --check`

## 实施与验证

按用户 2026-09-21 的要求，目前完成功能优先，暂停测试与回归，待用户安排后集中执行。源码格式整理、决策笔记校验及任务收尾同步仍执行；未验证的实现明确标为开发快照，不作为通过验收的版本。

恢复集中验证后，先完整实现当前交付范围，再集中执行静态检查、构建、自动化和设备验证；不要每改一个小功能就测试。集中验证发现问题后，修复并执行相关复验。未验证的平台和行为必须明确标注，不得将生成源码等同于可用成品。

直接在本项目中维护源码。临时目录仅放工具、构建缓存和验证产物，不在临时目录维护另一份正式实现。不要修改旧短剧库和果果剧库。

## 任务收尾同步

每次完成开发、修复或文档修改后，在必要检查通过、最终回复之前，必须执行 `python3 scripts/finish_task.py --message "本次实际完成的变更"`。脚本只将干净源码同步到本项目同级的 `../guoapp`，并生成 `真果·鉴-YYYYMMDDHHMM.zip` 纯源码压缩包；不要求目标存在 `.git`，不执行提交、tag、分支、推送或其他 Git 操作。同一分钟内重复执行会追加序号，不覆盖已有压缩包，作为可恢复的版本。有后续修改时重新执行收尾，并用 `python3 scripts/sync_source.py --check` 确认一致；失败先处理原因，不要声称已完成。

`guoapp` 是面向 GitHub 的纯源码镜像，不依赖本地 Git 仓库；其余文件与导出源码保持一致，包含源码、必要资源、构建配置、锁文件、测试、决策笔记和 Actions，排除 SDK、第三方依赖目录、缓存、编译产物、签名文件和个人配置。目标目录若已有 `.git`，同步时原样保留但不读取、不修改、不删除。新增源码根目录或构建输入时同步维护脚本的收录规则。

功能版本递增 `pubspec.yaml` 的版本号和构建号。源码恢复以版本号、源码压缩包和 README 记录为依据；未通过检查的代码不得标为已完成版本。

如果正在 `guoapp` 本身工作，不向自身同步；脚本会跳过此情况。不要为了同步另建临时源码副本。

## 代码与资料

- `README.md` 保持简短项目介绍，仅维护应用定位、编译方式、核心特性、快速构建与校验命令及目录概览；架构选型、行为变更、站源策略与流程演进统一记入 `.agents/notes/`，不再在根目录新增零散记录文档，也不在 `README.md` 堆叠历史版本流水账。
- `AGENTS.md` 仅记录开发约定，`CLAUDE.md` 通过 `@AGENTS.md` 复用同一份规则。
- 不新增解释性代码注释，必要的编译或工具指令除外。采用清晰命名和模块边界。不要提交密钥、个人配置、下载的视频、SDK 或构建缓存。
- 不要查看、下载、分析或处理站源图片。页面可正常显示海报地址；开发验证使用合成数据或拦截图片请求。用户直接提供的界面截图可以查看。
- 遵守先实现后集中验证的节奏；未经用户明确要求，不启动子 AGENT。
