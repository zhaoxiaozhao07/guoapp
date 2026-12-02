# Agent Note: 全站可播性剔除、全站集数补齐与桌面播放追剧模式

Status: implemented

## Problem

1. 站源清单中存在明确需下线的无效站点（黄豆 `huangdou`），且部分已接入站源仅校验前 1 集可播无法暴露“前几集免费试看、后集全锁收费或循环回放第 1 集”的假可用问题；全站实测发现河果（`heguo`，河马剧场 `www.kuaikaw.cn`）91 集剧仅第 1~5 集返回视频流，第 6~91 集全标 `isCharge: "1"`，原正则兜底还会把第 1 集视频误返给后续所有集数。
2. 多个有效站源在首页目录或搜索结果卡片上缺失集数，或将“已完结”“全集”“2026年”“爽劇短劇”等非数字文案错误兜底显示为 `共 1 集`，用户必须点进详情页才能看到真实集数（包括野果探索列表接口无集数字段、皮果左下角年份标签遮挡右下角集数、猫果搜索 `total_num` 未解析、花果/发果/网果/伍果假 `1` 集兜底、黄果 AI 搜索混入分页假条目，以及红果联想词空元数据）。
3. Windows/桌面端点击剧集直接进入 `PlayerScreen` 播放，但非全屏顶栏、全屏顶栏与右侧边栏（原先仅展示纯选集面板）均缺少追剧与观看状态入口，导致桌面用户在观看过程中无法直接加入追剧或切换「想看 / 在看 / 已看 / 取消追剧」。

## Decision

### 1. 剔除黄豆与仅试看站源河果，保留 15 个后集完整可播站源

- 彻底删除黄豆（`huangdou`）与河果（`heguo`）的全部 Go/Dart 专属文件、路由、枚举、榜单映射与孤立组件（`provider_huangdou*.go`、`provider_duanju_heguo.go`、`provider_paywall_live_test.go`、`lib/vip_icon.dart`）。
- 仅保留经首/中/后/末集真实媒体流与首尾分片实测通过的 15 个有效站源：`hongguo`、`huangju`、`yeguo`、`huangguoai`、`dsd`、`yaguo`、`maoguo`、`fanguo`、`guanguo`、`xingguo`、`huaguo`、`wangguo`、`faguo`、`piguo`、`wuguo`。
- 沿用 [2026-12-02 站源协议修复、启用与黄果冻结内容剔除](2026-12-02-source-recovery-and-frozen-removal.md) 建立的退市站源兼容机制：用户配置、备份与局域网同步静默过滤已退市站源 ID，并保留 `LocalStore` / `LocalSnapshot` 中的历史 `hideVip` 字段反序列化兼容性。

### 2. 三层全站集数准确解析、持久化缓存与静默补齐

- **解析层纠偏**：
  - 在 `native/core/provider_duanju_client.go` 新增 `duanjuCardEpisodeCount`，仅匹配明确的集数表述（`第N集`、`共N集`、`全N集`、`N集`、`更新至N` 等），非集数文案返回 `0`，消除原先 `duanjuEpisodeNumber(remark, 0)` 误标假 `1` 集的问题。
  - 在 `native/core/provider_duanju_maccms.go` 升级 `maccmsCardRemark` 遍历全部卡片候选标签并优先选取含集数文案的标签（修复皮果年份标签遮挡集数），同时兼容伍果搜索卡片类 `MTagBookList_tagBookItem` 与 `img alt`。
  - 修复猫果搜索结果解析 `total_num`（`native/core/provider_duanju_api.go`）、帝果单集长片显式写入 `EpisodeCount: 1`（`native/core/provider_dsd_catalog.go`）、黄果 AI 搜索跳过 `/search/` 分页链接（`native/core/provider_huangguo.go`），以及红果空 `video_data` 搜索词的本地缓存回填（`native/core/provider_hongguo_search.go`）。
- **原生持久化缓存与通用详情补齐**：
  - 在 `catalogs.json` 中新增 `episodeCounts` 映射（上限 20000 条，向下兼容旧缓存文件），`saveDetailMetadata` 与 `saveCatalogCache` 自动沉淀有效集数，`nativeCatalog` 与 `nativeRanking` 返回前调用 `fillCachedEpisodes` 零请求回填。
  - 将 `nativeNeedsExtraMetadata` 与 `nativeExtraMetadata`（`native/core/app_metadata.go`）扩展至全部 15 个有效站源，任意有效站源缺失集数（`Episodes <= 0`）时均可通过对应详情接口补齐并写回持久化缓存。
- **Flutter 全局静默补齐队列与角标实时刷新**：
  - 在 `AppRepository`（`lib/core_bridge.dart`）新增受控静默补齐队列 `scheduleEpisodeSupplement`（最大并发 3、LIFO 优先当前视口、去重、失败冷却 2 分钟、队列上限 64；仅在 `supportsEpisodeSupplement == true` 时启用，单测 stub 仓库默认关闭）；`NativeRepository.supplementMetadata` 改用独立 `_call` 避免并发补齐相互取消。
  - `DramaCover` 角标（`lib/widgets.dart`）与 `PlayerScreen` 推荐/简介区实时订阅 `repository.catalogUpdates`，缺集数时自动入队补齐并在返回后即时渲染 `共 N 集`。

### 3. Windows/桌面端播放页观看时追剧模式与多模式侧栏

- `PlayerScreen`（`lib/player_screen.dart`）监听 `widget.store.libraryChanges` 保持所有追剧控件状态实时一致，并抽象 `_followStatusMenuButton` 统一提供「加入追剧 / 想看 / 在看 / 已看 / 标记更新已读 / 取消追剧」操作。
- 桌面非全屏顶部 `AppBar` 新增追剧状态菜单按钮（`player-desktop-follow-status`）与播放设置入口（`player-desktop-settings`）；全屏模式下通过 `PlayerControls.topAction`（`lib/player_controls.dart`）在视频顶栏右侧展示同款追剧菜单（`player-fullscreen-follow-status`），菜单展开时置 `_panelOpen = true` 保持控制条常显，关闭后恢复 `_playerFocus` 焦点。
- 桌面宽屏右侧边栏（`width >= 840`，312px）与桌面窄竖窗底栏统一升级为 `_playbackSidePanel` 四 Tab（`选集 / 简介 / 推荐 / 下载`，默认选中 `选集`；极窄横屏 210px 侧栏维持纯选集避免拥挤）；`PlayerMenu`（`lib/player_menu.dart`）设置页同步提供 `想看 / 在看 / 已看` 模式芯片并保留原有 `player-favorite` 按钮。

## Alternatives considered

- **保留河果（`heguo`）并在列表或播放页标注“仅前 5 集试看”** — 最强理由是可维持片库数量覆盖，至少允许用户试看前 5 集。但用户明确要求剔除后几集仅试看的站源，河果第 6~91 集全部锁收费流会导致观众追到中途强制中断，留存反而损害可用性，因此彻底剔除。
- **在 Go `nativeCatalog` 中同步阻塞拉取整页所有缺集数剧集的详情后再返回** — 最强理由是前端首帧即可拿到全部集数、无需维护客户端补齐队列。但单页 20~50 部剧同步并发请求上游详情会显著拖慢首屏加载并容易触发源站限频，因此改为“落盘 `episodeCounts` 0ms 回填 + 视口优先 3 并发静默补齐”。
- **桌面端仅在右侧“简介”Tab 提供追剧入口，不在顶栏和全屏顶栏暴露** — 最强理由是界面变动小、顶栏更克制。但桌面端默认停留在“选集”Tab 且全屏时侧栏不可见，用户观看时必须切换页面或退出全屏才能标记追剧模式，因此选择在非全屏顶栏、全屏顶栏、侧栏简介和设置菜单四处统一联动。

## Consequences

- **收益**：
  - 全部 15 个保留站源均完成首/中/后/末集实流验证，彻底消除黄豆与河果收费试看陷阱。
  - 消除 MacCMS 假 `1` 集误导，各站源列表、搜索、排行与推荐均能显示准确集数，二次打开命中 `episodeCounts` 零网络开销。
  - Windows/桌面用户在窗口、窄竖窗与全屏观影时均可一键加入追剧并切换「想看 / 在看 / 已看 / 取消追剧」。
- **代价与已知上限**：
  - `catalogs.json` 新增 `episodeCounts` 持久化表，超过 20000 条上限时会按缓存淘汰规则收敛。
  - 对上游目录接口天然不含集数字段的站源（如野果探索列表、无集数标签的 MacCMS 卡片），首次浏览新条目时会按视口发出至多 3 并发的详情补齐请求；若列表与详情均无集数，前端保持不显示而不虚标 `1` 集。
  - 站源直连受本机网络 DNS 环境影响（本机实测中 `api-store.qmplaylet.com` 被代理软件解析为 Fake-IP `127.255.0.1`，经 DoH 查真实 IP `8.139.74.175` 直连确认猫果全集完整可播）。
- **对旧笔记的影响**：
  - 取代 [2026-12-01 站源路由冻结、动态线路与分类清洗策略](2026-12-01-source-routing-freeze-and-downgrade.md) 中关于黄豆（`huangdou`）的动态线路发现与付费解析策略；该笔记中的黄果 AI、剧果、网果策略继续生效。
  - 同步更新 [2026-12-02 站源协议修复、启用与黄果冻结内容剔除](2026-12-02-source-recovery-and-frozen-removal.md) 中涉及黄豆仍在生效的说明并补充双向链接。

## Verification

- 本机线上全站实测覆盖 16 个非黄豆站源（不请求任何站源图片）：确认河果第 6~91 集锁收费无流并予以剔除；确认其余 15 个保留站源首/中/后/末集真实音视频流与首尾分片均完整可播。
- 本地双版本（默认红果版与 `ALL_SOURCES=true` 全站源版）静态与自动化验证全部通过：`dart format --output=none --set-exit-if-changed`、`dart analyze`、Flutter 全量单测（168/168）、Go 双版本单测及决策笔记三线校验全部通过；推送至 `main` 后需确认远端 GitHub Actions CI（含 Linux `-race` 与 Python 脚本单测）全部合格。

