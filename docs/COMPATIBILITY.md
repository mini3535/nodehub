# 订阅转换和客户端接入

使用配置文件时，选择目标客户端，预览后复制或下载即可。需要长期链接时，可从[在线转换页接收节点](PANEL.md#从在线转换页接收节点)，或直接在面板的「订阅转换」切到「订阅链接」。默认使用当前面板地址，另设下载域名时在「系统设置」填入设备能访问的 HTTPS 根地址。每台设备签发一条独立链接。`127.0.0.1` 指向客户端自己，从路由器访问时请使用实际域名。

| 用途 | 在面板中选择 | 客户端操作 |
| --- | --- | --- |
| 新电脑希望获得一份可选节点的配置 | 完整配置 | 在 Clash Verge Rev 的订阅页添加远程配置，粘贴设备链接，更新并选择该配置 |
| OpenClash 已维护本地规则 | 仅节点 Provider | 在现有配置中加入下面的集合定义，把集合加入相应策略组，更新集合 |
| OpenClash 希望使用面板的策略和规则 | 完整配置 | 在配置订阅中添加独立链接，检查是否启用了额外的订阅转换或覆写 |
| sing-box 客户端 | sing-box JSON | 生成本机 127.0.0.1 端口 2080 的混合入站，使用系统 DNS 和手动选择器。请先确认端口空闲。不会主动切换系统代理 |
| v2rayN、v2rayNG、Shadowrocket 等 | 通用 Base64 | 每行一个分享链接，再对整段文本进行 Base64 编码。请核对客户端实际支持的协议 |
| 单个节点或支持批量导入的客户端 | 通用分享链接 | 复制或下载纯文本。订阅链接返回每行一个节点的 URI |

Clash Verge Rev、OpenClash、FlClash、Nikki 和 Mihomo Party 选项共用 Mihomo 输出。客户端选项用于选择格式、提供操作提示和设备名称。Mihomo 之外的客户端不会继承面板里的分流模板。转换保持原节点使用的协议，无法给客户端增加其内核缺少的协议支持。

完整 YAML 的签发结果可点击「导入 Clash Verge Rev」。浏览器将订阅网址交给系统注册的 [Clash Verge 链接处理程序](https://github.com/clash-verge-rev/clash-verge-rev/blob/21ae064b79d3b64817a46173dd03ff930df2a1c8/crates/clash-verge-subscription/src/deep_link.rs)。只在信任该程序时允许打开。若未安装客户端或浏览器阻止唤起，请复制设备链接。二维码内容与复制的订阅网址一致，扫码前请确认客户端可访问该地址。

## 多跳链路

在[自托管面板的链式代理](PANEL.md#链式代理)中，按入口到出口选择 2–6 个已启用节点。可以直接下载，也可以把订阅的节点范围选为「链式代理」，按勾选顺序发布多个出口。

| 输出 | 客户端处理 |
| --- | --- |
| Mihomo 完整 YAML | 各跳用 [`dialer-proxy`](https://github.com/MetaCubeX/Meta-Docs/blob/3554e256b3f64b6eadd1876b3dafdbbaa91b267b/docs/config/proxies/dialer-proxy.md) 指向上一跳。Clash Verge Rev 或 OpenClash 需保留这些字段和中转节点，避免额外覆写或扁平化转换 |
| sing-box JSON | 各跳用 [`detour`](https://github.com/SagerNet/sing-box/blob/1914b7044e237153661c19205a4f9f9fc525354d/common/dialer/detour.go) 连接上一跳，手动选择器只列出口 |

每条链路在选择组中只占一个位置，完整配置仍含中转节点的凭据。仅节点 Provider、通用 Base64 和逐行链接不支持此功能。普通转换器只处理节点，无法从导入的客户端配置自动还原链路、规则或选择组。请保留原链路草稿。

内核能加载配置不保证各跳实际可达。请在自己的客户端检查连接顺序、UDP 支持和分流规则。本文的验证使用虚构节点，未接入实际线路或实体路由器。

## 从自建节点开始

1. 在转换页粘贴每行一个节点链接。也可使用竖线分隔链接。在「节点管理」直接点节点行的「转换」，或在「批量管理」勾选多个节点后点「转换格式」。粘贴顺序会保留，节点库选择按库内顺序输出。
2. 可选填「高级设置」。名称包含和名称排除按不区分大小写的子串匹配。浏览器版自动预览，自托管版点击「预览配置」或按 Ctrl/⌘ + Enter。识别出错误时会显示来源、行号和原因。能对应原文行号时可点「定位输入」，跳过错误需明确勾选。空结果不会发布。
3. 发布前可点预览区右上角的放大按钮，核对脱敏配置。下载、复制和设备实际获取的内容包含凭据。Base64 预览展示编码前的脱敏内容。已有同名节点时，可选择「自动处理名称并重新预览」。相同配置会复用已有名称，新配置添加序号。不会隐式启用旧节点或覆盖凭据。
4. 在「订阅链接」中核对设备、有效期，点「生成订阅链接」。链接只显示一次。如需再加设备，在「订阅管理」中为同一份订阅增加授权。编辑节点或订阅后须重新发布，原链接保持不变。重发设备链接时旧链接立即失效。

### VLESS 分享链接

将完整的 `vless://` 链接粘贴到「订阅转换」，选择「OpenClash / Mihomo」或「Clash Verge Rev」，点击「预览配置」。显示「有效 1」后，可以下载完整 YAML。自托管面板还可以签发设备链接。本机演示的链接指向这台电脑，路由器需要使用能访问的自托管地址。

- 支持常见明文地址，以及 Shadowrocket 风格的 Base64 编码地址。编码部分可为 `none:UUID@主机:端口` 或 `UUID@主机:端口`，查询参数放在编码部分之外。IPv6 地址需加方括号。链接也可出现在整段 Base64 订阅中。
- 链接末尾的 `#名称` 优先，其次使用 `remarks` 或 `remark`。识别 `peer` 作为 SNI，`fingerprint` 或 `client-fingerprint` 作为客户端指纹，保留 `udp`。导出逐行链接时统一写为标准 VLESS 分享格式。
- `tls=1` 开启 TLS，有 `pbk` 时使用 REALITY。请核对公钥、SNI 和客户端指纹。Short ID 允许留空，非空时应为偶数位十六进制字符，最多 16 位。`xtls=2` 对应 Vision，需要 TCP 与 TLS。`xtls=0` 不启用流控，旧版 `xtls=1` 暂不支持。
- 若预览显示错误，先按行号检查链接是否完整。重复参数、互相矛盾的选项和无法保留的模式会报错。不要为了通过检查而删除 REALITY、修改流控或关闭证书校验。需要反馈时请用虚构数据复现。

字段含义参考 [Sub-Store 的 VLESS 分享格式处理](https://github.com/sub-store-org/Sub-Store/blob/9a67f79e4363b9c484f47d2702decf998aa006f3/backend/src/core/proxy-utils/parsers/index.js#L1872-L1945) 与 [Mihomo 的分享链接字段映射](https://github.com/MetaCubeX/mihomo/blob/v1.19.36/common/convert/v.go)。浏览器版和自托管版共用 NodeHub 的 Go 解析器，运行时无需调用第三方转换服务。

### 合并上游订阅

可混合粘贴节点分享链接和最多 8 个独立的公网 HTTPS 订阅地址。界面会先列出来源主机，点击「读取并预览」后由 NodeHub 发起请求。每项读取限时 9 秒，总计 23 秒。远程内容与本地节点合计限 2 MiB。服务器拒绝内网和保留地址、跳转、URL 中的账号密码及片段。需要登录、跳转或访问内网时，可从可信来源自行下载后选择文件。

读取的内容仅在内存中临时保留，最多 10 分钟。设备每次刷新只读最近一次发布的快照。上游变更时，请重新读取并检查变更，或编辑原节点并重新发布。再次点击「生成订阅链接」会新建一份订阅，如需沿用已有链接，请在订阅管理中更新原订阅。

## 如何保留本地规则

以下是供现有 Mihomo 配置合并的片段。替换占位 URL。已有 `proxy-providers` 或 `proxy-groups` 时，合并对应条目，避免重复定义顶层键。已有策略组可以直接在自己的 `use` 列表中加入 `nodehub`。如果新建示例中的组，请按需要在原有规则中引用 `NodeHub`。

```yaml
proxy-providers:
  nodehub:
    type: http
    proxy: DIRECT
    url: "https://sub.example.org/s/REPLACE_WITH_DEVICE_TOKEN"
    path: ./providers/nodehub.yaml
    interval: 43200
proxy-groups:
  - name: NodeHub
    type: select
    use: [nodehub]
```

示例要求下载域名可直连，并每 12 小时更新一次。`proxy: DIRECT` 仅决定这份集合的下载路径。若已有规则把下载请求转向尚未就绪的节点，可能出现首次可用、后续刷新失败的情况。导入多个集合请使用不同的名称和缓存文件路径。完整配置含 `proxies`、`proxy-groups`、`mode: rule` 和 `rules`，Provider 只有 `proxies`，无法独立承担完整配置的作用。

## 实测范围

[测试记录与已知边界](VALIDATION.md)

- macOS ARM64 的 Mihomo v1.19.36 与本机 Clash Verge Rev 2.6.0 随附的 v1.19.35 均完成离线格式检查和独立进程加载。完整配置按顺序加载 28 个节点。Provider 通过回环 HTTP 从 6 个更新到 7 个，本地两条规则保留。
- 配置测试覆盖手动选择、自动选择和故障转移。自动选择与故障转移会让客户端按需每 300 秒向 `https://www.gstatic.com/generate_204` 发起检查，手动选择模板不包含该检查。
- 以上测试未操作 Clash Verge Rev 的个人配置或 OpenClash 路由器界面，未验证客户端自身的二次转换、界面覆写、路由器权限或真实线路连通性。测试使用虚构域名和文档示例地址。

## 可转换的常用字段

所有节点支持名称、域名或 IP、端口和 UDP 选项。导入只解析节点条目。远程集合、外部文件路径、管理端口、DNS 及脚本不会被执行或沿用。未知的节点参数逐条报错。YAML 中的 UUID、密码、速率等文本值建议加引号。完整清单以 `internal/catalog/node.go` 和 `import.go` 的校验逻辑为准。

| 类型 | 支持的常用参数 | 限制 |
| --- | --- | --- |
| VLESS | UUID、TCP、WS、gRPC、TLS、SNI、REALITY、ALPN、Vision | Vision 需要 TCP 和 TLS。WS 只接收路径和 Host。REALITY 需要公钥、SNI、客户端指纹。支持 raw 作为 TCP 别名，spx 仅在逐行链接和 Base64 格式保留 |
| VMess | v2 Base64 JSON 与常用 URI、UUID、alterId、cipher、TCP、WS、gRPC、TLS | 输出链接为 v2 JSON。暂不支持 HTTP 伪装 |
| Trojan | 密码、TLS、SNI、WS、gRPC、ALPN | 仅支持 TLS |
| AnyTLS | 密码、SNI、ALPN、客户端指纹 | sing-box 输出不接受显式关闭 UDP 的 AnyTLS |
| Shadowsocks | SIP002、旧式 Base64、常用 AEAD 与选定的 SS 2022 算法 | 无插件，2022 密钥需正确的 Base64 和长度 |
| SOCKS5 | 匿名或用户名密码、TLS | 用户名和密码需成对填写。打开 SOCKS5 TLS 时不能输出为 sing-box |
| Hysteria2 | 密码、SNI、ALPN、Salamander、上下行速率 | 单端口，不含端口跳跃 |
| TUIC | v5 的 UUID 和密码、SNI、ALPN、拥塞控制、UDP 模式 | 不接收 v4 的 token 配置 |

支持逐行链接、含换行的 Base64 链接集合、Mihomo YAML 的 proxies 或节点数组，以及 sing-box 客户端 JSON 的 outbounds。后者只提取支持的独立节点，忽略选择组、直连、阻断和 DNS 出站，不导入入站监听、路由及 DNS。存在链式依赖、未知参数或无法保留的限制时会报错。单次最多 2 MiB、3,000 条，库内最多 3,000 个节点，最多 100 份订阅和 1,000 条设备授权记录。一次最多共同发布 32 份。完整配置最多 300 条简易规则，支持 `DOMAIN`、`DOMAIN-SUFFIX`、`DOMAIN-KEYWORD`、`IP-CIDR`、`IP-CIDR6`，目标可选 `DIRECT`、`REJECT` 或 `节点选择`。

导入前先检查结果。同批节点重名时，默认自动追加序号，可切换到手动处理。只有协议、主机、端口与参数完全相同才会判为重复。停用或删除节点仅修改草稿，重新发布后设备才能获取变更。需要立即停止未来下载时，直接撤销对应的设备授权。
