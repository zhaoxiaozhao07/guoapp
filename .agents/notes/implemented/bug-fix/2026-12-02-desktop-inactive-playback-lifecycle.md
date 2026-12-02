# Agent Note: 桌面端窗口失焦保持播放与最小化暂停边界

Status: implemented

## Problem

在 Windows（以及 macOS / Linux）桌面端，当用户点击浏览器或其他桌面应用窗口以便边看剧边处理其他事务时，Flutter 桌面引擎会将应用生命周期状态从 `AppLifecycleState.resumed` 切换为 `AppLifecycleState.inactive`（此时窗口仍可见，仅失去输入焦点）。此前 `lib/player_screen.dart` 的 `_applyLifecycleVisibility` 将非画中画场景下除 `resumed` 之外的全部生命周期状态一律判定为不可见（`_foreground = false`）并立即触发暂停与进度落盘，导致 Windows 播放窗口无法在失焦状态下继续播放、渲染弹幕、维持画质增强或自动连播下一集。

## Decision

1. **按平台区分 `AppLifecycleState.inactive` 的可见性**：
   - 在 `lib/player_screen.dart` 中通过 `defaultTargetPlatform` 判定桌面端（Windows / macOS / Linux），桌面端在 `AppLifecycleState.inactive` 状态下保持 `visible = true`（`_foreground = true`），视频播放、弹幕、下一集预加载、画质增强、自动连播与异常恢复均不中断。
   - 桌面端窗口真正最小化或不可见时，引擎进入 `AppLifecycleState.hidden`，此时 `visible = false`，沿用既有的自动暂停、进度落盘与画质增强挂起逻辑，避免最小化后漏看剧情或空耗 GPU。
2. **解耦输入焦点取消与可见性判定**：
   - 只要 `_lifecycleState != AppLifecycleState.resumed`（包含桌面端失焦进入 `inactive`），立即调用 `_interactions.cancel()` 清理可能处于按住状态的 3 倍速或长按快进手势/按键，避免切走窗口丢失按键抬起事件导致交互状态粘滞，同时不暂停播放。
3. **保持移动端与画中画既有边界**：
   - Android 与 iOS 维持原行为：非画中画状态下进入 `inactive`、`hidden` 或 `paused` 均视为不可见并暂停；Android 进入画中画（`_pictureInPictureVisible`）时保持可见并继续播放。

## Alternatives considered

- **桌面端在所有生命周期状态（包括 `hidden`）都不暂停** — 优点是最小化到任务栏后也可纯听音频；但短剧属于强视觉内容，窗口最小化（例如临时切走或老板键）时继续推进会导致漏剧，且 Windows 端开启实时画质增强 Shader 后在最小化期持续渲染会徒增 GPU 负载，而“被其他窗口部分或完全覆盖但未最小化”在 Windows 引擎下仍停留在 `inactive`，因此以 `hidden` 作为桌面端暂停边界更合理。
- **在桌面端完全移除 `WidgetsBindingObserver` 生命周期监听** — 优点是实现极简；但会丢失最小化暂停与失焦清理长按倍速交互态的能力，且与移动端共享同一 `PlayerScreen` 状态机时分支割裂，不如在 `_applyLifecycleVisibility` 中显式表达可见性语义。

## Consequences

- **收益**：修复 Windows 播放期间点击浏览器或其他应用立即暂停的问题，支持分屏、副屏与并排窗口边看边工作，且连播下一集、弹幕、预加载与画质增强均保持连续；最小化时仍能安全暂停并保存播放进度。
- **代价与已知边界**：桌面端最小化窗口仍会暂停（非纯后台听剧模式）；桌面端失焦后若发生网络瞬断恢复，会继续在可见窗口内自动重试播放。

## Verification

- 源码变更：`lib/player_screen.dart`（`_desktopPlatform` 与 `_applyLifecycleVisibility`）。
- 组件测试：`test/player_screen_test.dart` 新增 Windows 失焦继续播放/自动连播及最小化暂停用例，并验证 Android 非画中画下 `inactive` 仍保持暂停。
