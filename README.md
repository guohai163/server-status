# Server Status

Server Status 是一个面向 Linux、Windows Server 和 macOS 的轻量监控系统，由节点 Agent、中心 API 和 PostgreSQL 三部分组成。

- `server-status-agent`：运行在 Ubuntu/CentOS，默认每分钟采集一次服务器状态。
- `server-status-server`：以 Docker 容器运行，负责鉴权、校验、事务入库、查询、定时汇总和 Web 数据展示。
- PostgreSQL：保存节点身份、硬件变更历史、分钟原始指标、最新状态和小时汇总。

另提供独立的 Windows Server 2008 R2 及以上兼容 Agent。它使用 Go 1.20.14、Win32 API 和官方 Windows Service 包实现，以 Windows 服务运行，不与 Linux Agent 共享采集或更新代码。安装与兼容边界见 [docs/windows-agent.md](docs/windows-agent.md)。

已有 Windows 节点可在详情页生成无凭据的更新命令；新版 EXE 会复用受 ACL 保护的现有配置，从中心同步 smartmontools，停止服务、替换程序和 SMART 工具并重新启动。

macOS 11 及以上使用独立的零依赖 `zsh` Agent，通过系统自带命令采集并由 `launchd` 守护。它不是 `.app` 或原生二进制，因此不需要 Developer ID 签名和 Apple 公证。安装、采集范围和兼容边界见 [docs/macos-agent.md](docs/macos-agent.md)。

当前默认部署目标：

| 组件 | 地址 | 运行方式 |
| --- | --- | --- |
| Agent | `gydev@10.12.54.169` | 静态 Linux 二进制、用户 crontab 守护 |
| 中心服务 | `gydev@10.12.54.200:8080` | Docker Compose |
| PostgreSQL | 独立 PG 实例 | `monitoring` schema |

## 采集内容

| 类别 | 硬件/清单信息 | 每分钟运行指标 |
| --- | --- | --- |
| 服务器 | 实体机型号（SMBIOS Product Name / SKU） | -- |
| 传感器 | -- | 实体机风扇转速、电压、电流、功率、阈值与告警状态 |
| CPU | 厂商、型号、封装数、物理核心、逻辑线程 | 总使用率、1/5/15 分钟 load、温度 |
| 内存 | 插槽、厂商、型号、序列号、类型、容量、速率 | 总量、已用、可用、缓存、buffer、swap |
| 磁盘 / RAID | 设备名、厂商、型号、序列号、WWN、介质类型、容量、RAID 透传关系 | 挂载点容量和 inode、整机磁盘读写字节与 IOPS 增量、SMART 健康，以及 RAID 控制器、虚拟盘、物理槽位、接口、状态与重建进度 |
| 网络 | 网卡、MAC、MTU、链路速率、IPv4/IPv6 | 链路状态、收发累计量、区间流量、包、错误和丢包 |
| GPU | NVIDIA 型号、UUID、显存容量 | 每张 GPU 的核心使用率、显存使用率、温度和历史趋势 |

磁盘硬件和文件系统使用率分别建模。这样可以正确处理 LVM、RAID、多挂载点和一个文件系统跨多个块设备的情况。

## 工作原理

### Agent

1. 启动后立即采集一次，以后保持约 60 秒的采集起点间隔。
2. 从 `/proc`、`/sys` 和系统 API 读取 CPU、内存、块设备、文件系统、网卡与 hwmon 温度；实体机优先从本地 IPMI 读取风扇转速、电压、电流和功率，并由 hwmon 补充 IPMI 缺失的类型。发现 `smartctl` 时额外采集直连盘和 RAID 透传成员盘的 SMART 状态，发现 StorCLI/PERCCLI 时读取 RAID 拓扑和重建状态。
3. 对硬件清单排序并计算 SHA-256 指纹。
4. 计算网卡和磁盘累计计数与上一次采集值的差值；计数器重置时本次增量记为 0。
5. 使用节点专属 Bearer Token 将完整 JSON 快照发送到中心 `/api/v1/reports`。
6. 网络错误、HTTP 429 或 5xx 会在本采集周期内短退避重试最多 3 次；认证和数据校验类 4xx 不重试。持续失败也不会退出进程，下一个采集周期继续尝试。

普通用户无法读取 DMI 或虚拟机没有公开设备型号时，Agent 会明确使用 `System Memory (DMI unavailable)`、`Virtio Block Device (vda)` 等回退名称，同时继续上报可验证的数量、容量和使用率，不伪造厂商型号。实体机可读取 DMI 时，详情页还会显示服务器型号；例如 `ThinkSystem SR630 -[7X02CTO1WW]-`。

### 中心服务

1. 对 Bearer Token 做 SHA-256 后查询数据库，原始 Token 不入库。
2. 校验节点身份、JSON 字段、库存指纹、资源引用、时间窗口、百分比和 `bigint` 范围。
3. 将节点信息、库存变化、KVM 虚拟机、分钟主快照、文件系统、网络、GPU、温度、实体机传感器、SMART 和 RAID 当前状态放在同一个 PostgreSQL 事务中。
4. 使用 `(bucket_at, node_id)` 作为分钟幂等键，同一分钟重试只会覆盖，不会生成重复数据。
5. 只有库存指纹变化时才更新硬件清单，并用 `first_seen_at`、`last_seen_at`、`removed_at` 保留设备变更历史。
6. 数据库触发器维护 current 表，乱序的旧数据不能覆盖较新的当前状态。
7. 后台任务维护分区，并重新汇总过去 25 个小时，以覆盖允许的延迟上报。

### 数据流

```mermaid
flowchart TD
    A["Agent 启动或进入下一分钟"] --> B["采集 CPU、内存、磁盘、KVM 虚拟机、温度、实体机传感器、SMART、网卡、GPU 和 IP"]
    B --> C["排序硬件清单并计算 SHA-256 指纹"]
    C --> D["计算网络与磁盘区间增量并组装 JSON 快照"]
    D --> E["POST /api/v1/reports<br/>Bearer Node Token"]
    E --> F{"Token、时间和数据校验通过?"}
    F -- "否" --> G["返回 4xx/5xx<br/>Agent 下周期重试"]
    F -- "是" --> H["开启 PostgreSQL 事务"]
    H --> I{"库存指纹变化?"}
    I -- "是" --> J["更新硬件清单和变更历史"]
    I -- "否" --> K["跳过清单写入"]
    J --> L["Upsert 节点分钟主快照"]
    K --> L
    L --> M["替换该分钟的资源明细与较新的健康快照"]
    M --> N["触发器更新 current 表"]
    N --> O["提交事务并返回 202 Accepted"]
    O --> P["受密钥保护的状态 API / Web 仪表盘查询"]
    Q["每分钟告警评估"] --> S["产生、更新或恢复告警事件"]
    L --> Q
    Q --> P
    T["每小时后台任务"] --> R["小时汇总、预建分区、清理过期数据"]
    L --> T
```

## 数据保留与状态

- 分钟原始数据：按 UTC 天分区，保留 7 天。
- 小时汇总：按 UTC 月分区，保留 24 个月。
- 当前状态：每个节点、文件系统、网卡或 GPU 只保留一条最新记录，列表查询不扫描历史表。
- 主网卡流量按北京时间统计昨日、今日和本月的收发总量。中心服务每轮统计结束约一分钟后开始下一轮。首次加载、切换主网卡或统计结果过期时，节点卡片会显示“主网卡流量统计更新中”，其他指标仍可查看。鼠标悬停在流量栏可查看统计时间。
- 连续 3 分钟没有成功上报的节点显示为 `offline`。
- 告警事件：离线、文件系统容量、负载、SMART、RAID 和温度异常按事件持续记录；已恢复事件保留 365 天，未恢复事件不清理。
- 中心接受最多 24 小时的延迟数据，拒绝超过当前时间 5 分钟的未来数据。

详细表结构见 [docs/database-design.md](docs/database-design.md)。

## 运维看板

在顶栏选择「运维看板」或访问 `/dashboard`。可按环境和节点标签筛选监控状态、待处理异常和七张资源 TOP 5 卡片。点击排行中的节点可打开单机详情，点击异常可打开对应节点和类别的告警日志。

CPU、内存、主网卡收发和磁盘读写使用近 5 分钟样本的均值。文件系统卡片列出每台在线节点使用率最高的可写挂载点，并显示剩余空间。没有有效样本的节点从对应排行中排除。

## 构建与测试

开发机需要 Go 1.25：

```bash
go test ./...
go test -race ./...
go vet ./...
make build
make build-agent-linux
make build-agent-release VERSION=0.3.2
# 需要 Go 1.20.14
make build-windows-agent-release VERSION=0.3.2
make build-macos-agent-release VERSION=0.3.2
```

产物：

- `bin/server-status-server`：当前开发平台的中心程序。
- `bin/server-status-agent`：当前开发平台的 Agent。
- `dist/server-status-agent-linux-amd64`：Ubuntu/CentOS x86_64 静态 Agent。
- `dist/release/server-status-agent-linux-{amd64,arm64}`：带版本信息的发布二进制。
- `dist/release/checksums.txt`：发布二进制的 SHA-256 校验值。
- `dist/release/server-status-agent-windows-amd64.exe`：Windows Server 2008 R2 及以上 Agent。
- `dist/release/server-status-smartctl-windows-setup.exe`：Windows Agent 自动安装的 smartmontools 7.5 官方安装器。
- `dist/release/server-status-smartctl-source.tar.gz`：与 Windows 安装器对应的 smartmontools 源码。
- `dist/release/server-status-agent-macos`：macOS 11 及以上通用 `zsh` Agent。

Agent 版本由构建时注入，可以直接检查：

```bash
server-status-agent --version
```

## Tag 自动发布

推送符合 `v*.*.*` 的 tag 后，[Release 工作流](.github/workflows/release.yml) 自动完成：

1. 运行 `go test ./...` 和 `go vet ./...`。
2. 构建 Linux、Windows 与 macOS Agent，并附加到同名 GitHub Release。
3. 生成 `checksums.txt`，用于节点安装前校验文件完整性。
4. 构建 `linux/amd64`、`linux/arm64` 中心镜像，发布到 `ghcr.io/guohai163/server-status-central`。
5. 为镜像生成 `版本号`、`主版本.次版本` 和 `latest` 标签，并发布 SBOM 与构建来源证明。
6. 发布后重新读取 Release 资产和 GHCR manifest，缺少任一二进制或目标架构会使工作流失败。

例如发布 `v0.3.2` 后：

```bash
docker pull ghcr.io/guohai163/server-status-central:0.3.2
```

工作流使用 GitHub 自动提供的 `GITHUB_TOKEN`，仓库无需配置 GHCR 用户名或密码。Token 权限被限制为 Release 所需的 `contents: write` 以及镜像任务所需的 `packages/attestations/id-token`。

## 部署中心服务

新部署可以下载 `docker-compose.yml` 和带注释的 `.env`，填写密码后直接启动应用和 PostgreSQL。 [Docker 两文件部署](docs/docker-deployment.md)

以下为使用预构建镜像和独立反向代理时的部署方式。

### 1. 初始化数据库

按顺序执行 `db/migrations` 中的 SQL：

```bash
psql -v ON_ERROR_STOP=1 -f db/migrations/V001__monitoring_schema.sql
psql -v ON_ERROR_STOP=1 -f db/migrations/V002__safe_partition_retention.sql
psql -v ON_ERROR_STOP=1 -f db/migrations/V003__disk_io_metrics.sql
psql -v ON_ERROR_STOP=1 -f db/migrations/V004__primary_network_interface.sql
psql -v ON_ERROR_STOP=1 -f db/migrations/V005__nvidia_gpu_metrics.sql
psql -v ON_ERROR_STOP=1 -f db/migrations/V006__node_tags.sql
psql -v ON_ERROR_STOP=1 -f db/migrations/V007__gpu_history_metrics.sql
psql -v ON_ERROR_STOP=1 -f db/migrations/V008__arm_cpu_core_topology.sql
psql -v ON_ERROR_STOP=1 -f db/migrations/V009__hardware_health_metrics.sql
psql -v ON_ERROR_STOP=1 -f db/migrations/V010__sas_health_counters.sql
psql -v ON_ERROR_STOP=1 -f db/migrations/V011__raid_controller_status.sql
psql -v ON_ERROR_STOP=1 -f db/migrations/V012__alert_events.sql
psql -v ON_ERROR_STOP=1 -f db/migrations/V013__cascade_node_deletion.sql
psql -v ON_ERROR_STOP=1 -f db/migrations/V014__hardware_sensor_metrics.sql
psql -v ON_ERROR_STOP=1 -f db/migrations/V015__kvm_virtual_machines.sql
psql -v ON_ERROR_STOP=1 -f db/migrations/V016__raw_metric_retention.sql
psql -v ON_ERROR_STOP=1 -f db/migrations/V017__storage_host_writes.sql
psql -v ON_ERROR_STOP=1 -f db/migrations/V018__raid_aware_storage_summary.sql
psql -v ON_ERROR_STOP=1 -f db/migrations/V019__node_resource_rankings.sql
```

中央服务应使用继承 `server_status_writer` 的独立登录角色，不要使用 PostgreSQL 超级用户。

### 2. 准备中心配置

参考 `deploy/central.env.example`，在仓库外创建一个权限为 `0600` 的环境文件：

```dotenv
SERVER_STATUS_DATABASE_URL=postgres://server_status_app:password@postgres:5432/server_status_db?sslmode=verify-full
SERVER_STATUS_ADMIN_TOKEN=至少32位随机字符串
SERVER_STATUS_WEB_ACCESS_KEY=另一条至少32位的随机字符串
SERVER_STATUS_LISTEN_ADDR=:8080
SERVER_STATUS_CENTRAL_IMAGE=ghcr.io/guohai163/server-status-central:0.31.2
```

Admin Token 只用于节点注册、令牌轮换、节点删除和管理员查询。

### 3. 一键部署中心

```bash
SERVER_STATUS_CENTRAL_ENV_FILE=/secure/central.env ./scripts/deploy-central.sh
```

脚本默认部署到 `gydev@10.12.54.200:~/server-status-central`，只上传 Compose 与环境文件，然后拉取固定版本的 GHCR 镜像。也可以直接在中心机执行：

```bash
docker compose -f compose.yaml pull
docker compose -f compose.yaml up -d --remove-orphans
curl http://127.0.0.1:8080/readyz
```

中心容器使用非 root 用户、只读根文件系统、移除全部 capabilities，并配置 `unless-stopped` 自动恢复。Compose 会挂载独立的 `agent_release_cache` 持久卷，用于缓存 Agent Release 资产。

该 Compose 默认只绑定宿主机的 `127.0.0.1:8080`。`SERVER_STATUS_WEB_ACCESS_KEY` 留空时允许匿名查看。配置密钥后，在浏览器提示框输入用户名 `viewer` 和密钥。首屏卡片显示节点名、IP、Tag、资源使用率和磁盘速率，可按 Tag 筛选并查看详情。每个节点最多设置 5 个 Tag。节点上报使用 Node Token。注册、删除、编辑节点、设置首页 IP 以及导出 Excel 使用 Admin Token。浏览器最多保存已验证的 Admin Token 30 天，过期或管理接口返回 401 时清除。

## 一个脚本部署 Agent

目标节点不需要 Go、make、Python、Git 仓库或 SSH 服务，只需 Linux、`sudo`、`curl`、`crontab` 和 `sha256sum`。当前发布支持 `amd64/x86_64` 与 `arm64/aarch64`。

Linux 节点详情页显示最近一次上报的资源占用前 10 名。CPU 和磁盘 I/O 按线程统计，需要两次采样。内存用进程常驻内存（RSS）排序，每个进程统计一次。网络以约 3 秒为窗口，按线程统计 IPv4/IPv6 套接字收发字节速率。磁盘 I/O 排行取决于 Agent 可读取的线程范围。网络采集需要在 Agent 的 PATH 中安装 `bpftrace`，内核需提供 `sock:sock_send_length` 和 `sock:sock_recv_length`，Agent 需有运行追踪的权限。可在节点上执行 `sudo bpftrace -l 'tracepoint:sock:sock_*_length'` 检查追踪点。资源排行上线时依次升级数据库至 V019、中心服务和 Linux Agent。

排行中的「Docker 容器」列通过进程 cgroup 和本机 Docker 容器清单识别归属。该列需要 Agent 能运行 `docker` 并访问本机 `/var/run/docker.sock`。无法识别归属时该列显示 `—`。

温度从 Linux hwmon 读取。实体机的风扇转速、电压、电流和功率优先通过本地 `ipmitool -I open sensor list` 从 BMC/iDRAC 读取；IPMI 未提供的传感器类型继续从 hwmon 补充。传感器模块只在实体机详情展示，虚拟机不采集也不展示。Ubuntu/Debian 可执行 `sudo apt-get update && sudo apt-get install -y ipmitool`，RHEL/CentOS/Rocky/AlmaLinux 可执行 `sudo dnf install -y ipmitool` 或 `sudo yum install -y ipmitool`；安装后使用 `sudo ipmitool -I open sensor list` 验证本地 BMC 接口。缺少 `ipmitool`、`/dev/ipmi0` 或 IPMI 读取失败时，Agent 自动回退到 hwmon，不影响其他指标。

SMART 与 RAID 控制器透传是可选增强能力，需要目标节点安装 smartmontools 7.0 及以上，并让 Agent 以 root 运行；缺少 `smartctl`、设备不支持 SMART 或控制器/驱动不支持透传时，其他指标仍会正常上报，详情页显示 SMART 未采集。Agent 使用 `smartctl --scan-open --json` 获取每块盘所需的设备类型，因此支持 smartmontools 能识别的 MegaRAID、AACRAID、Areca、3ware、HighPoint、CCISS 和 SSSRAID 透传路径，不需要在 Agent 配置中手工枚举槽位。smartmontools 7.2 及以上还会为 SAS 盘上报 grown defect、ECC 纠错和 non-medium 错误累计值；中心依据前后两份已接收快照计算后两项的增量，避免把多年累计值直接判为当前风险。

Linux Agent 还会自动查找 `storcli64`、`storcli`、`perccli64` 或 `perccli`。发现工具后通过 JSON 输出采集控制器、磁盘组、虚拟盘和物理槽位状态；只有物理盘处于 `Rbld` 时才额外查询重建百分比。没有管理工具或命令执行失败时不会影响其他指标，详情页不显示 RAID 控制器区块。

KVM 清单也是可选能力。Linux Agent 发现 PATH 中的 `virsh` 后，会通过 libvirt 读取全部域的名称、UUID、状态、vCPU、配置内存、虚拟磁盘容量和虚拟硬件类型；QEMU Guest Agent 可用时还会显示客户机发行版名称。Agent 运行账号必须能连接默认 libvirt URI，例如 root Agent 通常可直接访问。未安装 `virsh`、无访问权限或某次关键查询失败时不会影响其他指标，也不会用失败结果清空中心已有的 KVM 清单。

1. 打开中心看板，点击右上角“添加节点”。
2. 输入 Admin Token、节点显示名称和环境名。Agent 版本留空时使用最新 Release，也可以固定为 `0.3.2` 或 `v0.3.2`。
3. 复制生成的命令，在目标节点执行。

命令形态如下，实际内容包含中心生成的节点专属 Agent ID 和 Node Token：

```bash
curl -fsSL 'https://中心节点/install-agent.sh' | sudo env \
  SERVER_STATUS_URL='https://中心节点' \
  SERVER_STATUS_AGENT_ID='节点 Agent ID' \
  SERVER_STATUS_TOKEN='节点 Token' \
  SERVER_STATUS_AGENT_ENVIRONMENT='production' \
  sh
```

安装器从中心节点的 Release 接口下载匹配架构的静态二进制和 `checksums.txt`，目标节点不需要访问 GitHub。Windows Agent 还会从同一接口自动同步经过校验的 smartmontools 安装器；首次安装和手工升级都会只提取 `smartctl`、驱动数据库及许可证文档。正式发布的中心镜像直接内置同版本的 Linux `amd64/arm64`、Windows `amd64`、macOS Agent 和 Windows SMART 依赖；`latest` 与镜像固定版本优先读取并校验这些只读资产，不依赖 GitHub 或可写缓存。只有请求历史版本时，中心才从 `guohai163/server-status` 的 GitHub Release 下载、校验并写入持久缓存。Agent 仍会在安装前再次校验 SHA-256，然后原子安装。响应头 `X-Server-Status-Cache` 会分别标记 `BUNDLED`、`HIT` 或 `MISS`。默认路径：

| 内容 | 路径 |
| --- | --- |
| 二进制 | `/opt/server-agent/server-status-agent` |
| 启动脚本 | `/opt/server-agent/run-agent.sh` |
| Agent 配置 | `/opt/server-agent/agent.env`，权限 `0600` |
| 日志 | `/var/log/server-status-agent.log` |

安装器会保留现有无关 crontab，幂等写入 `@reboot` 启动项和每 5 分钟存活检查，立即启动 Agent，并等待中心接受第一条报告。Node Token 会出现在生成命令和目标机 shell 历史中，但仅具备该节点的上报权限；生产环境应使用 HTTPS。

正式发布的中心镜像内嵌同版本 Agent 的最新版本号。支持自更新的 Agent 上报时，如果自身语义版本低于中心版本，会从中心下载该固定版本，校验 SHA-256 和二进制版本后原子替换自身并重启。自动更新只替换二进制，不修改 `agent.env`，因此原 Agent ID、Node Token 和标签保持不变，也不会自动降级。旧 Agent 需要先手动升级一次到支持自更新的版本。

原有 `scripts/deploy-agent.sh` 继续作为兼容的远程部署方式。只有该旧流程需要开发机安装 Go 1.25、`make`、`python3`、`ssh` 和 `scp`，并配置到中心机和 Agent 节点的免交互 SSH。

macOS 节点在“添加节点”中选择 `macOS 11 及以上`。生成的命令会调用 `/install-agent-macos.sh`，校验通用脚本资产后安装为系统 `LaunchDaemon`。Apple Silicon 节点会分别记录 Performance/Efficiency 核心数；低版本脚本收到中心升级指令后会下载、校验并原子替换自身。详细路径和运维命令见 [macOS Agent 文档](docs/macos-agent.md)。

## API

| 方法 | 路径 | 鉴权 | 用途 |
| --- | --- | --- | --- |
| `GET` | `/healthz` | 无 | 检查中心进程存活 |
| `GET` | `/readyz` | 无 | 检查数据库和迁移就绪 |
| `GET` | `/` | 看板密钥 | Web 节点状态列表 |
| `GET` | `/dashboard` | 看板密钥 | 运维总览、待处理异常和资源 TOP 5 |
| `GET` | `/alerts` | 看板密钥 | 当前告警与历史记录页面 |
| `GET` | `/assets/*` | 看板密钥 | 页面静态资源 |
| `GET` | `/install-agent.sh` | 无 | 获取无凭据的 Agent 安装器 |
| `GET` | `/install-agent-macos.sh` | 无 | 获取无凭据的 macOS Agent 安装器 |
| `GET` | `/agent/releases/{version}/{asset}` | 无 | 获取中心校验并缓存的 Agent Release 资产 |
| `GET` | `/api/v1/homepage` | 看板密钥 | 返回正常、离线和异常告警服务器数量，配置见 [Homepage 文档](docs/homepage.md) |
| `GET` | `/api/v1/dashboard` | 看板密钥 | 运维看板数据，支持 `environment` 和 `tag` 筛选 |
| `GET` | `/api/v1/nodes` | 看板密钥 | 查询所有节点最新卡片数据 |
| `GET` | `/api/v1/alerts?state=open` | 看板密钥 | 查询告警。支持 `state/category/severity/node_id/range/limit/cursor`，历史范围为 `24h/7d/30d/90d/365d` |
| `GET` | `/api/v1/nodes/{node_id}` | 看板密钥 | 查询节点完整硬件与运行状态 |
| `GET` | `/api/v1/nodes/{node_id}/history?range=24h` | 看板密钥 | 查询 `1h/6h/24h/7d/30d/90d` 历史趋势。24h 为 5 分钟分辨率，7d 以上为小时分辨率 |
| `POST` | `/api/v1/reports` | Node Token | 接收一分钟快照，并在需要时返回固定版本 Agent 更新指令 |
| `POST` | `/api/v1/admin/nodes` | Admin Token | 注册节点或轮换节点 Token |
| `GET` | `/api/v1/admin/nodes` | Admin Token | 查询节点状态列表 |
| `GET` | `/api/v1/admin/nodes/{node_id}` | Admin Token | 查询节点、文件系统和网卡详情 |
| `DELETE` | `/api/v1/admin/nodes/{node_id}` | Admin Token | 受理后台删除任务，返回 `202 Accepted` 和任务状态地址 |
| `GET` | `/api/v1/admin/node-deletions/{node_id}` | Admin Token | 查询后台删除任务的 `queued/running/completed/failed` 状态 |
| `PUT` | `/api/v1/admin/nodes/{node_id}/primary-network-interface` | Admin Token | 设置首页卡片 IP 使用的网络接口 |

表中的「看板密钥」仅在配置 `SERVER_STATUS_WEB_ACCESS_KEY` 时启用。启用时使用 HTTP Basic，用户名为 `viewer`，密码为该密钥。留空时允许匿名访问这些路由。节点上报和管理接口通过请求头发送对应的 Bearer Token。

```http
Authorization: Bearer <token>
```

节点删除会在中心进程内异步执行，最长运行 10 分钟。重复提交同一节点不会并行启动多个删除任务；失败任务可以重新提交。中心服务关闭时会取消仍在运行的删除任务，重启后可再次提交。

## 运行检查

中心服务：

```bash
ssh gydev@10.12.54.200 'docker ps --filter name=server-status-central'
curl http://10.12.54.200:8080/readyz
```

Agent：

```bash
ssh gydev@10.12.54.169 'pgrep -af server-status-agent'
ssh gydev@10.12.54.169 'tail -f ~/.local/state/server-status-agent/agent.log'
```

实际部署路径、权限和当前机器限制见 [docs/deployment.md](docs/deployment.md)。仓库不会保存数据库密码、Admin Token 或 Node Token。
