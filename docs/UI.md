# NodeHub 界面与操作

## 先选用途

| 需求 | 操作 | 结果 |
| --- | --- | --- |
| 临时导入 Clash Verge Rev 或 OpenClash | [打开浏览器版](https://mini3535.github.io/nodehub/)，粘贴节点或拖入文件，选客户端，下载 YAML | 输入和转换结果只在当前页面处理。手动选择模板包含节点、策略组和基本规则 |
| 路由器已有分流规则 | 在「转换模板」选择「仅节点 Provider」 | 下载节点列表，在现有配置中[引用集合](COMPATIBILITY.md) |
| 多台设备各用一条链接 | 自托管面板打开「订阅转换」，检查节点后切到「订阅链接」，设置设备和有效期 | 生成时保存节点、发布订阅、签发设备链接。其他设备可在同一订阅上单独授权 |
| 更新已发出的配置 | 在「节点管理」编辑节点，在「订阅管理」预览变更并重新发布 | 客户端刷新原链接即可。再次点击「生成订阅链接」会新建一份独立订阅 |

![桌面转换页](images/convert.png)

## 转换过程

- 浏览器版停止输入片刻后自动预览。自托管版只在预览、导出或签发时提交输入。远程订阅地址需核对来源并点击「读取并预览」。
- 电脑上左右对照输入与结果。用 Ctrl + Enter 或 ⌘ + Enter 预览本地内容。手机上点预览会移动到结果区，点「返回输入」可继续编辑。修改内容、客户端或筛选条件会清除旧结果。
- 预览隐藏节点凭据，可放大查看。不要把预览文本直接导入客户端，请使用「复制配置」或「下载配置」。源输入、完整配置和设备链接都可能包含敏感信息。
- 解析出错时查看「解析明细」。能匹配原文行号时，点击「定位输入」会选中出错行。Base64、远程文件或竖线分隔的内容可能使用不同的行号。跳过错误需明确勾选。

[手机转换](images/convert-mobile.png) · [签发订阅](images/link.png) · [浏览器版](images/browser.png)

## 管理节点和设备

- 从「工作台」点击协议名称可直接查看该类节点。节点列表中的「转换」会带入当前节点，批量管理支持跨页勾选筛选结果。只转换已启用的节点。
- 默认显示列表，可切换卡片。常用的编辑、转换和分享直接显示，排序、停用、删除等操作在每个节点的更多菜单里。手机上可用上移和下移调整排序。
- 订阅和设备可按名称、状态筛选。订阅被筛选隐藏时会从待发布清单移除。撤销设备授权只能阻止后续下载。
- 用 Ctrl + K 或 ⌘ + K 搜索功能、节点和订阅。手机菜单打开时，背景内容暂停响应。Esc 可关闭菜单和预览窗口。

[工作台](images/overview.png) · [节点列表](images/nodes.png) · [节点卡片](images/cards.png) · [手机节点管理](images/mobile.png) · [深色主题](images/dark.png)

## 服务器、链路和用户

- 工作台的「探针在线」「可用链路」「有效用户」都可以点击进入对应页面。服务器卡片也能直接进入探针中心。
- 在「节点管理」勾选 2–6 个已启用节点，点「建链路」，调整顺序。预览选定的格式和策略会带到新订阅草稿。网络可用性需在客户端核对。
- 「用户与访问」分为订阅用户和设备授权。点用户名旁的设备数量可筛选名下设备。从这里添加设备时只列出此人能用的订阅。
- 订阅用户通过与管理员相同的登录页进入「我的订阅」，为已授权的订阅生成设备链接。演示模式直接显示管理员界面。

[面板操作指南](PANEL.md) · [链式代理](images/chains.png) · [手机探针中心](images/probes-mobile.png) · [用户与访问](images/users.png) · [我的订阅](images/portal-mobile.png)

## 设计参考

| 开源实现 | NodeHub 采用的交互思路 |
| --- | --- |
| [IT-Tools 的 FormatTransformer](https://github.com/CorentinTh/it-tools/blob/d505845f918e946ec300af7b36efc107e2f66e9e/src/components/FormatTransformer.vue) | 同屏展示输入和输出，浏览器版在本地更新结果 |
| [Sub-Store 前端的 PreviewPanel](https://github.com/sub-store-org/Sub-Store-Front-End/blob/e6ddb9352e449336a21244bace262e7ebca461df/src/components/PreviewPanel.vue) | 按客户端选择格式，将检查、复制和下载放到对应结果附近 |
| [shadcn-vue 的 Sidebar](https://github.com/unovue/shadcn-vue/blob/834601f3d2dc8ac892d6a6966e00f1711051c706/apps/v4/registry/new-york-v4/ui/sidebar/Sidebar.vue) | 电脑可折叠侧栏，手机使用抽屉，保留相同的导航顺序 |
| [Komari 探针采集](https://github.com/komari-monitor/komari-agent/blob/29c8e7385631a9a206e12b91412ac2097e177c3e/monitoring/monitoring.go) 与 [主机上报](https://github.com/komari-monitor/komari/blob/f96d4ff6d1fa335f0a379e0272979ce3909ce471/database/clients/report.go) | 每台主机单独接入，围绕心跳呈现资源和最近趋势 |
| [Clash Config Manager 的链路测试](https://github.com/mrlihx/clash-config-manager/blob/d26d6472bf5511e355e364cad1d8713d6ac9edac/internal/config/chain_group_test.go) | 将链路顺序、关联成员和客户端输出分开核对 |
| [Gitea 的资源访问判断](https://github.com/go-gitea/gitea/blob/79184a52881f0234945855c0b641c824133f63a9/models/perm/access/repo_permission.go) | 按用户和分配的资源确定访问范围，服务端独立检查每次操作 |

上表链接固定到参考时阅读的源文件。组件、样式、标识与空白状态插图在 NodeHub 中独立实现。新界面沿用 Vue、Lucide 和项目内的 CSS，无需额外安装组件库或第三方转换服务。
