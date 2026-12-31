# NodeHub 界面与操作

## 先选用途

| 需求 | 操作 | 结果 |
| --- | --- | --- |
| 临时导入 Clash Verge Rev 或 OpenClash | [打开浏览器版](https://mini3535.github.io/nodehub/)，粘贴节点或拖入文件，选客户端，下载 YAML | 输入和转换结果只在当前页面处理。手动选择模板包含节点、策略组和基本规则 |
| 从网页生成订阅 | [在线转换](https://mini3535.github.io/nodehub/#subscribe)选择「订阅链接」，填写自己的 HTTPS 面板地址 | 确认后在新页面登录并签发，保留客户端和转换模板。可复制网址、显示二维码或将完整 YAML 导入 Clash Verge Rev |
| 路由器已有分流规则 | 在「转换模板」选择「仅节点 Provider」 | 下载节点列表，在现有配置中[引用集合](COMPATIBILITY.md) |
| 多台设备各用一条链接 | 自托管面板打开「订阅转换」，检查节点后切到「订阅链接」，设置设备和有效期 | 生成时保存节点、发布订阅、签发设备链接。用「添加其他设备」从同一订阅签发独立链接 |
| 更新已发出的配置 | 在「节点管理」编辑节点，在「订阅管理」预览变更并重新发布 | 客户端刷新原链接即可。要添加设备时，从已发布订阅分配设备 |

![桌面转换页](images/convert.png)

## 字体与密度

桌面页面标题使用 18px，区块标题 14px，常用正文和侧栏导航 13px，工作台统计数字 20px。标题通过字号、位置和留白区分层级，减少连续粗体。侧栏宽度为 186px，保留折叠操作。

手机页面标题为 17px，编辑框保留 16px 字号，主要操作的触控高度至少为 44px。工作台不重复展示相同总数，有停用节点、草稿或失效授权时才补充状态。未配置的资源直接说明当前状态。

## 转换过程

- 浏览器版停止输入片刻后自动预览。自托管版只在预览、导出或签发时提交输入。远程订阅地址需核对来源并点击「读取并预览」。
- 输入和输出方式放在同一个工作区。用 Ctrl + Enter 或 ⌘ + Enter 预览本地内容。结果在下方，可收起、放大或点「返回输入」。修改内容、客户端或筛选条件会清除旧结果。
- 切换页面保留本标签页的输入和选择，退出或刷新会清除草稿。已读取的远程快照在离开转换页时释放，再用时需要重新读取。
- 预览隐藏节点凭据，可放大查看。不要把预览文本直接导入客户端，请使用「复制配置」或「下载配置」。源输入、完整配置和设备链接都可能包含敏感信息。
- 解析出错时查看「解析明细」。能匹配原文行号时，点击「定位输入」会选中出错行。Base64、远程文件或竖线分隔的内容可能使用不同的行号。跳过错误需明确勾选。

[手机转换](images/convert-mobile.png) · [签发订阅](images/link.png) · [浏览器版](images/browser.png)

## 管理节点和设备

- 从「工作台」点击协议名称可直接查看该类节点。节点列表中的「转换」会带入当前节点，批量管理支持跨页勾选筛选结果。只转换已启用的节点。
- 默认显示列表，可切换卡片。常用的编辑、转换和分享直接显示，排序、停用、删除等操作在每个节点的更多菜单里。手机上可用上移和下移调整排序。
- 订阅和设备可按名称、状态筛选。订阅被筛选隐藏时会从待发布清单移除。撤销设备授权只能阻止后续下载。
- 手机底部固定工作台、转换、节点和订阅。点「更多」打开其余功能。用 Ctrl + K 或 ⌘ + K 搜索功能、节点和订阅，Esc 可关闭菜单和预览窗口。

[工作台](images/overview.png) · [手机导航](images/mobile-menu.png) · [订阅列表](images/subscriptions.png) · [节点列表](images/nodes.png) · [节点卡片](images/cards.png) · [手机节点管理](images/mobile.png) · [深色主题](images/dark.png)

## 服务器、链路和用户

- 工作台的「探针在线」「可用链路」「有效用户」都可以点击进入对应页面。服务器列表也能直接进入探针中心。
- 在「节点管理」勾选 2–6 个已启用节点，点「建链路」，调整顺序。预览选定的格式和策略会带到新订阅草稿。网络可用性需在客户端核对。
- 「用户与访问」分为订阅用户和设备授权。点用户名旁的设备数量可筛选名下设备。从这里添加设备时只列出此人能用的订阅。
- 订阅用户通过与管理员相同的登录页进入「我的订阅」，为已授权的订阅生成设备链接。达到上限时直接显示设备列表，可重发或撤销旧链接。演示模式直接显示管理员界面。

[面板操作指南](PANEL.md) · [链式代理](images/chains.png) · [手机探针中心](images/probes-mobile.png) · [用户与访问](images/users.png) · [我的订阅](images/portal-mobile.png)

## 设计参考

- [Apple 的设计建议](https://developer.apple.com/design/tips/)强调信息层次和可辨识的操作。[标签栏指南](https://developer.apple.com/design/human-interface-guidelines/tab-bars)用于移动端主入口的位置与常驻方式。
- [Tesla Model 3 触屏手册](https://service.tesla.com/docs/Public/OwnersManual/model3/en_us/GUID-518C51C1-E9AC-4A68-AE12-07F4FF8C881E.html)展示了常用入口如何固定在底栏。NodeHub 用同一思路让转换、节点和订阅随时可达。
- 转换页优先显示输入、客户端和交付动作，筛选及有效期按需展开。服务器、探针和分流策略共用紧凑的资源列表，减少页面间的操作差异。

| 开源实现 | NodeHub 采用的交互思路 |
| --- | --- |
| [IT-Tools 的 FormatTransformer](https://github.com/CorentinTh/it-tools/blob/d505845f918e946ec300af7b36efc107e2f66e9e/src/components/FormatTransformer.vue) | 同屏展示输入和输出，浏览器版在本地更新结果 |
| [Sub-Store 前端的 PreviewPanel](https://github.com/sub-store-org/Sub-Store-Front-End/blob/e6ddb9352e449336a21244bace262e7ebca461df/src/components/PreviewPanel.vue) | 按客户端选择格式，将检查、复制和下载放到对应结果附近 |
| [shadcn-vue 的 Sidebar](https://github.com/unovue/shadcn-vue/blob/834601f3d2dc8ac892d6a6966e00f1711051c706/apps/v4/registry/new-york-v4/ui/sidebar/Sidebar.vue) | 电脑可折叠侧栏，手机用「更多」打开其余导航 |
| [Komari 探针采集](https://github.com/komari-monitor/komari-agent/blob/29c8e7385631a9a206e12b91412ac2097e177c3e/monitoring/monitoring.go) 与 [主机上报](https://github.com/komari-monitor/komari/blob/f96d4ff6d1fa335f0a379e0272979ce3909ce471/database/clients/report.go) | 每台主机单独接入，围绕心跳呈现资源和最近趋势 |
| [Clash Config Manager 的链路测试](https://github.com/mrlihx/clash-config-manager/blob/d26d6472bf5511e355e364cad1d8713d6ac9edac/internal/config/chain_group_test.go) | 将链路顺序、关联成员和客户端输出分开核对 |
| [Gitea 的资源访问判断](https://github.com/go-gitea/gitea/blob/79184a52881f0234945855c0b641c824133f63a9/models/perm/access/repo_permission.go) | 按用户和分配的资源确定访问范围，服务端独立检查每次操作 |

上表链接固定到参考时阅读的源文件。组件、样式、标识与空白状态插图在 NodeHub 中独立实现。新界面沿用 Vue、Lucide 和项目内的 CSS，无需额外安装组件库或第三方转换服务。
