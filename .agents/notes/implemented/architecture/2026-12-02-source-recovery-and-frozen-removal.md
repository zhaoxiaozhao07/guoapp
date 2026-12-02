# Agent Note: 站源协议修复、启用与黄果冻结内容剔除

Status: implemented

## Problem

在 [2026-12-01 站源路由冻结与降级决策](2026-12-01-source-routing-freeze-and-downgrade.md) 之后，多站源线上行为出现新的变化，且此前仅做路由级冻结的黄果旧路线需要正式清理：

1. **红果（`hongguo`）**：App 主接口（`fqnovel.com`）已强制要求请求同时携带 `X-Argus`、`X-Ladon` 与 RC4 版 `X-Gorgon`；原有旧版 `signHongguoRequest` 仅发送简化 `X-Gorgon`，导致目录与详情接口返回 HTTP 200 空体、`video_tab/multi_video_model/v1/` 返回 `100103`。此外单次 `nativeCatalog` 直接沿用 `MaxPagesPerSort=50` 对 3 个频道各拉 50 页，在 App 通道恢复后导致首页与体检超时；官网 `/search/{keyword}` HTML 也已改为客户端渲染壳，原 `_ROUTER_DATA` 解析失效。
2. **观果（`guanguo`）**：`api.drama.9ddm.com` 精准屏蔽了 `version_code=1500`（详情接口返回空数据），且 `version_code >= 1700` 返回 `HTTP 403`；同时 `/drama/home/search` 若在搜索请求中附带 `audience` / `order` / `subject` 会忽略 `searchWord`，目录 `hasMore` 误用 30 条上限（部分题材与接口页实际每页 10 条），并缺少对 `videoClarityList[].name` 与 `playSetting` 的清晰度解析。
3. **发果（`faguo`）**：`www.xzyx168.com` 在未携带浏览器 HTML `Accept` 头时返回 950 字节伪装页；旧分页路径 `/xzyxvt/{page}zmn.html` 重定向回首页；短剧页卡片类名为 `stui-vodlist__box` 未被 MacCMS 解析器识别；详情页混杂多线路 `n{line}m{ep}` 链接且线路 1 常指向返回 HTTP 444 的失效线路（`play.hhuus.com`），需要启用并支持自动故障转移。
4. **野果（`yeguo`）**：发布页 `https://ygdj7.com/` 解密脚本改为输出 JSON 转义数组 `lineAry` / `backupLine`（当前指向 `.ukbitjmg.cc` / `.qpvqrlnn.cc`），原有正则与 `.buxefaex.cc` / `.fzchosdi.cc` 硬编码白名单导致发布页解析为空；同时旧入口 `analyze.buxefaex.cc` 已 301 重定向至 `analyze.ukbitjmg.cc`，客户端未将重定向目标持久化为当前入口，也未在配置发现或失败时优先拉取发布页及时切换。
5. **黄果已冻结内容**：此前对 `huangguo-video` 与 `cloudfront`（黄果旧版）仅做了路由级冻结，确认不再恢复后，需要彻底删除其协议代码、遗留文件、路由与枚举，仅保留活跃的 `huangguoai`，同时避免老用户本地配置、下载记录与历史同步数据因旧 ID 失效而报错锁定。

## Decision

1. **红果 App 统一签名升级、单页目录有界化与官网 JSON 搜索切换**：
   - 将普通红果 App 请求（`signHongguoRequest`）升级为与弹幕接口共用底层加密原语（SM3、Feistel、AES-CBC、RC4 `X-Gorgon`、`X-Argus`、`X-Ladon`），携带真实 `body` MD5（写入 `X-SS-STUB`、Gorgon 与 Argus 摘要）及当前应用标识 `aid=8662`、`version_name=7.3.5.32`，不混入评论专属头（`Comment-Source`、`Server-Channel`）。
   - 在 `nativeCatalog` 中通过 `libraryPageLimitKey` 将单次红果目录拉取约束为每频道 1 页（3 频道合计约 52-54 部），后台站源更新仍由 `updateSource` 外层循环受控翻页。
   - `fetchHongguoSearchPage` 切换至官网 JSON 搜索接口 `GET https://hongguoduanju.com/api/search/result/?query={keyword}&page=1`（发送 `Accept: application/json`，按 30 字符上限安全截断超长关键词），并保留对 `_ROUTER_DATA` 响应的兼容解析。
2. **观果版本参数修正、精准搜索与重新启用**：
   - 将 `guanguoQuery` 的 `version_code` / `version_name` 调整为 `1600` / `1.6.0`；`searchGuanguo` 移除会屏蔽 `searchWord` 的 `audience`/`order`/`subject` 字段；增强 `guanguoEpisodeURL` 同时解析 `videoClarityList[].name`（如 `1080P`、`720P`）及 `playSetting` 兜底；修正目录分页 `hasMore` 判定为 `len(items) >= 10`。
   - 重新在 Go 核心 `duanjuProviderCatalog` 与 Flutter `SourceSite.duanjuValues` / `duanjuPaged` 启用观果，并补充实测有效的 8 个中文题材静态分类。
3. **发果启用、短剧分类分页与多线路自动故障转移**：
   - 在 `fetchProviderPage` 与 `resolveDuanjuWebPage` 为 HTML 网页抓取补充桌面浏览器 `Accept` 与 `User-Agent`；将 `vodlist__box` 加入 `maccmsCardClasses`。
   - 将发果目录默认与分类分页切换至 `/xzyxvs/{prefix}{page}zmn.html`，接入 6 个原生短剧子分类，并重新在 Go 核心与 Flutter 启用发果。
   - 针对发果 `/xzyxvp/{vodID}n{line}m{ep}.html` 按集号 `ep` 归并分集，记录同集多条线路并在 `resolveFaguoMedia` 中按线路可用性顺序尝试解析与 M3U8 校验，自动跳过 HTTP 444 等失效线路并记住偏好线路与坏媒体域名以加速后续选集。
4. **野果发布页新版解析与动态入口及时更新**：
   - 修复 `yeguoTransitSites` 先反转义 `\/` 并优先提取 `lineAry` / `backupLine` 数组，向下兼容旧版 `words` + 后缀拼接格式；解除 `.buxefaex.cc` / `.fzchosdi.cc` 硬编码域名限制，通过 `Downloader.yeguoRoutes` 与 `providerHosts[sourceYeguo]` 动态采信发布页下发和 301 重定向落地的公网域名（排除非线路外链）。
   - 默认兜底入口更新为 `https://analyze.ukbitjmg.cc`（保留 `analyze.buxefaex.cc` 为次级兜底）；无显式 `YeguoURL` 覆写时，`discoverConfiguration` 优先在 6 秒子超时内请求 `ygdj7.com` 拉取最新入口，失败则回退最近可用域名与默认入口；`discoverConfigurationAt` 始终记录重定向后的最终 `pageOrigin`；`yeguoAPIClient.call` 在网络错误、403/5xx、拦截响应或解码失败时清空缓存触发重新发现并重试。
5. **彻底剔除黄果已冻结内容并保持通用前向/后向配置容错**：
   - 删除 7 个黄果旧版专属遗留文件（`provider_discovery.go`、`provider_legacy*.go` 与对应测试），将公共 `pkcs7Pad` / `pkcs7Unpad` 迁至 `provider_web.go`；清理 Go 核心与 Flutter 中全部 `huangguo-video` / `cloudfront` 常量、路由、预览凭证（`previewSession` / `X-Preview-Token`）、多入口分组折叠逻辑与冗余 `SourceSite` 枚举，仅保留 `huangguoai`（保留 `network_browser.go` 与 `network_media.go` 中供 `piguo` 与 `huangguoai` 使用的浏览器指纹与 TLS 兜底能力）。
   - 为避免老用户升级报错锁定，`LocalProfile.fromJson` 在校验站源标识格式合法（`^[a-z0-9-]{1,32}$`）后静默过滤已退市的站源 ID；`LanDocument.fromJson` 与备份恢复对历史记录启用 `allowRetired: true` 反序列化并在展示与同步时按 `allowsSource` 自动隐藏；原生下载索引保留已退市站源记录且不调度。

## Alternatives considered

- **红果仅使用官网网页通道或第三方解析站回退** — 优点是无需升级 App 签名算法；但官网 `/detail` 已截断为 3 集且 `/player` 强制加密，第三方站已宕机，只有升级 App 统一签名才能恢复完整目录、全集与 1080P 原流。
- **在代码内继续保留 `huangguo-video` 与 `cloudfront` 的只读枚举或退市名白名单做兼容** — 优点是不改 `LocalProfile.fromJson` 的严格 `isKnown` 判断；但会在核心模型中永久残留已剔除站源的定义。采用“格式校验 + 过滤不在活跃列表中的历史站源 ID”既能彻底清除冻结内容，又能兼容未来任意站源下线。
- **野果只在当前默认域名失败后才访问发布页 `ygdj7.com`** — 优点是省去一次启动请求；但当旧域名仍可访问但已被 301 或滞后于最新线路时，无法第一时间切换到最新入口。改为在配置发现时以短超时优先拉取发布页、不可达时无感回退缓存/默认域名，兼顾及时性与可用性。

## Consequences

- **收益**：红果目录、全集、1080P 播放与官网综合搜索全部恢复；观果与发果重新启用并具备有效分类、分页、搜索与稳定播放；野果自动跟随发布页与 301 及时切换最新域名；代码库彻底去除黄果冻结遗留实现，且老用户配置与历史同步平滑迁移。
- **代价与约束**：红果 App 与官网直连依赖本机网络直连 `fqnovel.com`、`hongguoduanju.com`；发果多线路首集探测在遇到坏线路时会多一次轻量 HTML/M3U8 探测并缓存坏域规避；野果冷启动配置发现会增加一次短超时发布页请求；老用户历史配置中曾授权的已退市站源 ID 会在加载后被过滤。
- **对旧笔记的影响**：部分取代 [2026-12-01 站源路由冻结与降级决策](2026-12-01-source-routing-freeze-and-downgrade.md) 中的第 1 条“黄果旧路线路由级冻结”；其中黄豆（`huangdou`）策略后续亦于 [2026-12-02 全站可播性剔除、全站集数补齐与桌面播放追剧模式](2026-12-02-site-audit-episode-count-and-desktop-follow.md) 中被彻底剔除取代，其余黄果 AI、剧果与网果策略仍然有效，保留该笔记并添加双向链接。

## Verification

- Go 双版本（默认红果版与 `--all-sources` 全站源版）`go test -race ./...` 全部通过。
- `dart format --output=none --set-exit-if-changed`、`dart analyze` 及双版本定向测试（`catalog_categories_test.dart`、`app_build_test.dart`、`profiles_test.dart`、`sources_test.dart`）全部通过。
- 本机原生核心导出接口线上文本链路实测确认：红果（52 部目录 / 75 集 / 1080P 取流 / 媒体 206 / 官网搜索 17 条）、观果（30 部目录 / 56 集 / 媒体 206 / 翻页与 8 题材 / 精准搜索 30 条）、发果（35 部目录 / 自动避开坏线路切至健康 M3U8 / 密钥 200 / 媒体 206 / 6 子分类与分页 / 搜索 20 条）、野果（发布页自动更新入口 / 20 部目录 / 10 集 / 密钥与媒体 206 / 搜索 20 条）、黄果 AI（5 步体检全通过），且 `huangguo-video` 与 `cloudfront` 已被彻底拒绝。设备端 UI 与播放器回归待集中验证阶段执行。
