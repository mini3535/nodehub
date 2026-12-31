# 备份、升级与离线恢复

从「系统设置 → 下载备份」获取一致的 SQLite 副本。NodeHub 使用 `VACUUM INTO` 生成它，运行中可以备份。副本含加密的节点库、链路、登录密码哈希、用户权限、订阅草稿、历史快照、设备授权、探针授权摘要、资源采样和最近 150 条操作记录。浏览器会话在内存中，重启会要求重新登录。备份前为临时副本预留磁盘空间。

## 把原始主密钥保存在另一个安全位置

默认路径为数据目录中的 `master.key`。如果设置了 `KEY_FILE` 或 `-key-file`，以指定文件为准。下列命令任选一种，在可信主机上执行。目标目录应位于受保护的备份介质中，和数据库分开保管。

```sh
umask 077
mkdir -p "$HOME/nodehub-keys"
# 二进制，假设使用 ./data
cp ./data/master.key "$HOME/nodehub-keys/master.key"
# 或 Compose，在 compose.yaml 所在目录执行
docker compose cp nodehub:/data/master.key "$HOME/nodehub-keys/master.key"
# 或 systemd
sudo install -m 0600 -o "$(id -u)" /var/lib/nodehub/master.key "$HOME/nodehub-keys/master.key"
```

密钥和数据库同时泄露会暴露节点凭据。密钥遗失则无法解密。不要在实例运行时只复制 `nodehub.db`，最近写入的数据可能仍在 WAL 文件中。

## 单独保管证书与部署文件

网页下载的数据库备份不包含证书、DNS 凭据和部署文件。迁移前另行加密备份原项目目录中的 `.env`、Compose 清单、`.nodehub-tls.*`、`.nodehub-last-entry` 和对应备份目录。自动 HTTPS 的 ACME 账户、证书私钥、续期状态和可选通知网址存放于数据卷的 `/data/https/`。如要保留这些内容，请在服务停止时受限复制，并在新实例首次启动前恢复原权限。不要让新旧两个实例同时为同一域名申请证书。

## 先在隔离环境验证

使用同版本的程序。下例中 `backup.db` 是从管理页下载的副本，`./restored` 必须尚不存在。原目录和备份都不会被覆盖。

```sh
./nodehub -restore ./backup.db -key-file "$HOME/nodehub-keys/master.key" -data ./restored
./nodehub -addr 127.0.0.1:8788 -data ./restored -key-file "$HOME/nodehub-keys/master.key"
```

恢复程序会核对 SQLite 完整性、目录记录和历史快照解密。登录时使用**备份时**的管理员密码。确认草稿、线上版本和授权无误，再停掉测试实例。若备份较旧，请重新设置管理员密码，并检查旧快照里是否仍有已轮换的节点凭据。

**离线恢复默认撤销所有旧链接并停用全部订阅用户。** 用 `admin` 登录，在「用户与访问」检查订阅分配、密码和有效期，按需启用用户并重发链接。只有能够确认备份之后没有撤销、重发、改密或权限变更时，才在恢复命令中加 `-keep-links`。该选项保留备份时的用户状态和设备授权，备份时已撤销或当前已到期的链接仍失效。无法判断时沿用默认值。

离线恢复总会清除探针授权和历史采样，即使使用 `-keep-links` 也一样。请在「探针中心」重新生成配置，再替换目标主机上的旧配置。重启和常规原地升级会保留现有授权与采样。

## 切换到恢复后的数据

先暂停对外下载。直接运行时沿用上面的 `-data` 和 `-key-file`，修改为原端口即可。systemd 可将已验证的库和密钥安装到新状态目录，确保实际服务账号可读写数据库文件和目录。保留原目录，确认可用后再处理旧副本。

Compose 可让镜像在宿主机受限目录中创建新库。下例使用离线镜像名 `nodehub:0.1.16`。使用在线镜像的实例请将其替换为 `ghcr.io/mini3535/nodehub:0.1.16`。以下示例假设使用未修改的镜像用户 `10001:10001`，对 rootless 环境按实际 UID 映射调整。请在独立的恢复目录中使用，先把备份和密钥复制为 `backup.db`、`master.key` 并限制读取权限。

```sh
mkdir -m 700 recovery
sudo install -m 0600 -o 10001 -g 10001 backup.db recovery/backup.db
sudo install -m 0600 -o 10001 -g 10001 master.key recovery/master.key
sudo chown 10001:10001 recovery
docker run --rm --network none -v "$PWD/recovery:/restore" nodehub:0.1.16 \
  -restore /restore/backup.db -key-file /restore/master.key -data /restore/new
sudo install -m 0600 -o 10001 -g 10001 recovery/master.key recovery/new/master.key
```

将 `compose.yaml` 中的 `nodehub-data:/data` 改为新目录的绝对路径挂载到 `/data`。保持旧卷不动，用 `docker compose up -d --no-build` 重建，核对后再恢复下载。示例把密钥放回新数据目录供自动读取，也可以只读单独挂载并设置 `KEY_FILE`。不要把恢复材料放进源码仓库或构建上下文。

## 升级与回退

升级前下载新备份、验证密钥、记录版本并保存旧程序和部署文件。使用同一个 Compose 项目名和数据卷，避免新目录导致空库。检查 `/healthz`、登录状态、节点数量、线上版本和授权。发布版本回退只切换设备下载的快照，不能恢复删除的节点或丢失的数据库。

从 v0.1.0 升到 v0.1.1 可沿用原数据目录和密钥。新程序会保留旧快照、链接和撤销记录。旧程序无法处理新增的协议和输出格式。需要回到 v0.1.0 时，请使用升级前的备份并重新核对授权，避免用旧程序直接写入已升级的数据库。

v0.1.16 可沿用 v0.1.15 的数据卷和主密钥，数据格式保持不变。探针采样表和用户、链路相关字段自 v0.1.8 起加入。需要降级时，请使用升级前的备份和旧版程序，在独立目录恢复后核对授权。参见[原目录升级步骤](DEPLOY.md#升级现有部署)。

## 部署配置和证书

除数据库与主密钥外，另行保存原项目中的 Compose、.env，以及独立 HTTPS 使用的证书和私钥。安装器创建的 .nodehub-backup.* 仅保存配置文件，不包含数据库。证书副本保存在 .nodehub-tls.* 受限目录中，配置回退时可能仍会引用旧目录，勿在验证前删除。

证书续期后通过 `nh --reconfigure --tls-cert 证书链路径 --tls-key 私钥路径` 重新载入。迁移到其他服务器时，继续保护密钥并重新核对域名、证书、端口和目录的读取权限。

Cloudflare 浏览器授权保存在项目的受限证书目录中，包含刷新凭据，网页数据库备份不包含它。迁移时可在新服务器重新授权，或通过可信通道单独迁移并保留所有者与目录权限。旧目录可能仍可刷新授权，确认迁移成功后应在 Cloudflare 撤销不再使用的授权。
