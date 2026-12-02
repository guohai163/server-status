# 当前部署

本页记录已有的内网部署。新部署可使用 [Docker 两文件部署](docker-deployment.md)。

## 中央服务

- SSH：`gydev@10.12.54.200`
- 目录：`/home/gydev/server-status-central`
- 容器：`server-status-central`
- HTTP：`http://10.12.54.200:8080`
- 配置：`/home/gydev/server-status-central/.env`，权限 `0600`
- 镜像：`ghcr.io/guohai163/server-status-central:0.6.0`
- 重启策略：Docker `unless-stopped`
- 容器安全：非 root 用户、只读根文件系统、移除全部 Linux capabilities
- Agent Release 缓存：Compose 持久卷 `agent_release_cache`，容器内路径 `/var/cache/server-status`

检查：

```bash
ssh gydev@10.12.54.200 'docker ps --filter name=server-status-central'
curl http://10.12.54.200:8080/readyz
```

`scripts/deploy-central.sh` 会上传 `compose.yaml` 与 `.env`，在中心机拉取指定镜像后重建容器。在 `.env` 用 `SERVER_STATUS_CENTRAL_IMAGE` 指定镜像版本。自 v0.30.3 起，`SERVER_STATUS_WEB_ACCESS_KEY` 留空时允许匿名查看。

新版 `compose.yaml` 默认绑定 `127.0.0.1:8080`，可由同一宿主机上的 HTTPS 反向代理提供访问。配置看板密钥后，用 `viewer` 和密钥登录。节点上报使用 Node Token，注册节点使用 Admin Token。

数据库使用专用登录角色 `server_status_app`，该角色只继承 `server_status_writer`，没有超级用户、建库或建角色权限。

升级时使用迁移账号按顺序执行尚未安装的迁移，当前最新为 `db/migrations/V019__node_resource_rankings.sql`。`V016` 会立即删除 7 天窗口之外的原始指标分区。中央服务使用运行时 writer 账号启动时会校验 V019。使用 Docker 两文件部署时由中央服务自动执行迁移。

中心服务启动后每分钟评估一次离线、文件系统容量、归一化负载、SMART、RAID 和温度告警，多实例通过 PostgreSQL advisory lock 避免重复写入。每小时维护任务同时删除恢复时间超过 365 天的告警，未恢复事件不会被清理。

## 节点 Agent

新节点的推荐接入方式是在中心看板点击“添加节点”，填写显示名称与环境后，在目标 Linux 节点执行生成的命令。安装器只访问中心节点，由中心按需从 GitHub Release 下载、校验并持久缓存 `amd64` 或 `arm64` 静态二进制；因此目标节点无需访问 GitHub。安装器会再次校验 SHA-256，随后以 root 安装到：

- 二进制：`/opt/server-agent/server-status-agent`
- 配置：`/opt/server-agent/agent.env`，权限 `0600`
- 日志：`/var/log/server-status-agent.log`
- 守护方式：root crontab 的 `@reboot` 启动和每 5 分钟存活检查

目标节点只需要 Linux、`sudo`、`curl`、`crontab` 与 `sha256sum`，不需要 Go、make、Python、仓库副本或 SSH 服务。当前列出的长期验证节点仍保留旧版用户目录部署，重新执行中心生成的新安装命令后才会迁移到 `/opt/server-agent`。

Linux 温度通过 `/sys/class/hwmon` 采集。实体机的风扇转速、电压、电流和功率优先通过本地 `ipmitool -I open sensor list` 从 BMC/iDRAC 采集；IPMI 未返回某种传感器时，Agent 再从 hwmon 补充该类型，虚拟机仍不采集或展示这些通用传感器。缺少 `ipmitool`、本地 IPMI 设备或读取权限不会使上报失败。

安装并验证 IPMI 工具：

```bash
# Ubuntu / Debian
sudo apt-get update
sudo apt-get install -y ipmitool

# RHEL / CentOS / Rocky Linux / AlmaLinux（按系统选择 dnf 或 yum）
sudo dnf install -y ipmitool
sudo yum install -y ipmitool

# 本地 BMC 接口应返回传感器列表
sudo modprobe ipmi_si
sudo modprobe ipmi_devintf
sudo ipmitool -I open sensor list
```

SMART 是可选能力：安装 smartmontools 7.0 及以上后，root Agent 会通过 `smartctl --scan-open --json` 自动发现直连盘和受支持 RAID 控制器后的物理成员盘。缺少工具、SMART 不可用或控制器不支持透传不会使 Agent 上报失败。旧版用户目录 Agent 通常没有读取 SMART/RAID ioctl 的权限，应迁移为当前 root 安装方式后再启用。

RAID 控制器拓扑也是可选能力。Linux Agent 会自动发现 PATH 中的 `storcli64`、`storcli`、`perccli64` 或 `perccli`，并兼容 `/usr/local/bin/storcli64`、`/opt/MegaRAID/storcli/storcli64` 和 `/opt/MegaRAID/perccli/perccli64`。工具可用时详情页显示控制器、虚拟盘、物理盘接口与状态；处于重建状态的盘还显示百分比和控制器返回的预计剩余时间。

KVM 虚拟机清单依赖 libvirt 的 `virsh`。root Agent 能连接默认 libvirt URI 时会自动采集全部域；如需客户机发行版名称，还应在虚拟机内安装并启用 QEMU Guest Agent。`virsh list --all --uuid` 无权限或关键域查询失败时，本轮 KVM 清单不会覆盖中心已有数据。

Windows Agent 首次安装和执行 `upgrade` 时会从中心 Release 接口自动下载经过校验的 smartmontools 7.5 安装器，只提取 `smartctl`、驱动数据库和许可证文档到 Agent 目录。目标 Windows 节点不访问 GitHub；下载失败时保留已有工具并继续上报非 SMART 指标。

### 当前旧版节点

- SSH：`gydev@10.12.54.169`
- 二进制：`/home/gydev/.local/lib/server-status-agent/server-status-agent`
- 配置：`/home/gydev/.config/server-status-agent/env`，权限 `0600`
- 日志：`/home/gydev/.local/state/server-status-agent/agent.log`
- 采集周期：1 分钟

目标账号没有免密 sudo，且 user linger 未启用，因此当前使用 `nohup` 运行，并安装两个用户 crontab 项：开机启动和每 5 分钟存活检查。Agent 自带文件锁，即使两个启动路径同时触发也只会保留一个进程。

检查：

```bash
ssh gydev@10.12.54.169 'pgrep -af server-status-agent'
ssh gydev@10.12.54.169 'tail -f ~/.local/state/server-status-agent/agent.log'
```

该节点是虚拟机，普通用户不能读取 DMI 内存表，Virtio 设备也没有公开具体磁盘型号。Agent 会分别报告 `System Memory (DMI unavailable)` 和 `Virtio Block Device (vda)`，同时正常上报数量、容量及使用率。

### 长期验证节点

以下节点保留常驻部署，供中心看板和接口联调：

| SSH | 系统 | Agent | 守护方式 |
| --- | --- | --- | --- |
| `root@10.12.54.140:63008` | CentOS 7.8.2003 | `0.3.2` | root crontab 开机启动及每 5 分钟存活检查 |
| `root@10.12.54.1:63008` | RHEL 6.4 | `0.3.2` | root crontab 开机启动及每 5 分钟存活检查 |

两台 root 节点的二进制、配置和日志分别位于 `/root/.local/lib/server-status-agent/server-status-agent`、`/root/.config/server-status-agent/env` 和 `/root/.local/state/server-status-agent/agent.log`。配置权限为 `0600`。RHEL 6.4 节点只提供旧版 `ssh-rsa`，部署时需要设置 `SERVER_STATUS_AGENT_LEGACY_SSH=1`。

检查：

```bash
ssh -p 63008 root@10.12.54.140 'pgrep -af server-status-agent'
ssh -p 63008 -o HostKeyAlgorithms=+ssh-rsa -o PubkeyAcceptedAlgorithms=+ssh-rsa root@10.12.54.1 'pgrep -af server-status-agent'
curl --user viewer https://status.example.com/api/v1/nodes
```

## 更新

中心使用：

```bash
SERVER_STATUS_CENTRAL_ENV_FILE=/secure/central.env scripts/deploy-central.sh
```

新节点默认使用中心看板生成的安装命令。留空 Agent 版本时安装最新稳定 Release；填写语义版本时固定下载对应 Release。重复执行同一条命令会原子替换二进制、刷新配置与守护记录并验证首条上报。

正式发布的中心镜像会保存构建它的 Release 版本，并内置同版本的 Linux `amd64/arm64`、Windows `amd64`、macOS Agent、Windows smartmontools 安装器、对应源码及统一校验文件。`latest` 和镜像固定版本直接从只读内置目录提供，不依赖 GitHub 或运行时缓存；历史版本仍使用持久 Release 缓存。Agent 每次成功上报后，中心比较上报的 `agent_version`；仅当 Agent 版本更低时，响应才携带固定目标版本。支持自更新的 Linux 和 macOS Agent 随后执行：

1. 从中心 Release 缓存下载本机架构的固定版本二进制和 `checksums.txt`。
2. 校验 SHA-256 和临时 Agent 的 `--version`；macOS 还会执行 `zsh` 语法检查。
3. 在原安装目录原子替换 Agent。Linux 立即重新执行，macOS 正常退出并由 `launchd` 拉起新脚本。

自更新不会调用注册接口，也不会读写 `agent.env`，因此 Agent ID、Node Token、标签与采集配置保持不变；版本相同或更高时不会更新或降级。开发构建的中心版本为 `dev`，不会下发自动更新。

旧 Agent 不认识上报响应中的更新指令，必须先通过安装命令或兼容部署脚本手动升级一次到包含自更新能力的版本。此后部署新版中心镜像即可触发低版本 Agent 在下一次上报后自动更新。

兼容的旧版远程部署仍可从仓库执行；它需要本机 Go、make、Python、SSH/SCP 及免交互登录权限：

```bash
./scripts/deploy-agent.sh
```

安装流程不会在仓库保存数据库密码、Admin Token 或 Node Token。手动和自动更新都采用同目录临时文件后原子替换，避免覆盖运行中二进制时出现 `Text file busy`。

## 发布产物

推送语义版本 tag 后，GitHub Actions 会在对应 GitHub Release 发布以下文件：

- `server-status-agent-linux-amd64`：Ubuntu/CentOS/RHEL x86_64 静态二进制。
- `server-status-agent-linux-arm64`：Ubuntu/CentOS/RHEL arm64 静态二进制。
- `server-status-agent-windows-amd64.exe`：Windows Server 2008 R2 及以上兼容 Agent。
- `server-status-agent-macos`：macOS 11 及以上通用 `zsh` Agent。
- `server-status-smartctl-windows-setup.exe`：Windows SMART 采集使用的 smartmontools 官方安装器。
- `server-status-smartctl-source.tar.gz`：对应的 smartmontools 源码。
- `checksums.txt`：所有 Agent 产物的 SHA-256 校验值。

中心服务镜像发布到 `ghcr.io/guohai163/server-status-central`，支持 `linux/amd64` 和 `linux/arm64`。正式版本可用完整版本号拉取，`latest` 始终指向最后一次稳定 tag 构建。

兼容性基线在 `root@10.12.54.140:63008` 的 CentOS 7.8 和 `root@10.12.54.1:63008` 的 RHEL 6.4 上验证。后者使用 glibc 2.12 与 Linux 2.6.32，发布 Agent 仍能启动、采集并持续成功上报；产物不依赖目标机 glibc。
