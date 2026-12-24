# Changelog

## v0.31.2 - 2026-12-25

### Fixed
- Keep the node list available when primary-interface traffic totals are slow or unavailable. The central server refreshes those totals in the background.
- Show when traffic totals were calculated and hide stale values after a day change or an interface switch.
- Prevent traffic refresh and partition maintenance from competing for partition locks in the same server process.

## v0.31.1 - 2026-12-04

### Fixed
- Identify iSCSI block devices by target and LUN so different volumes with the same WWID can be reported together.
- Disambiguate block device keys in older Agent reports so affected nodes can receive the automatic update. Omit SMART samples whose device cannot be identified.

## v0.31.0 - 2026-12-04

### Added
- Add an operations dashboard with fleet health, active alerts, and seven resource Top 5 bar charts for CPU, memory, filesystem usage, network receive/send, and disk read/write.
- Filter the dashboard by environment and node tag, and open the corresponding node details or filtered alert log directly.

## v0.30.4 - 2026-12-02

### Fixed
- Avoid repeated scans of network traffic samples when loading primary-interface usage on the dashboard.

## v0.30.3 - 2026-12-02

### Changed
- Allow anonymous dashboard and read API access when `SERVER_STATUS_WEB_ACCESS_KEY` is empty. A configured key requires HTTP Basic authentication with the `viewer` username.

## v0.30.2 - 2026-12-02

### Fixed
- Speed up the dashboard node list by aggregating current network rates in a single pass across nodes.

## v0.30.1 - 2026-12-01

### Fixed
- Hide the temperature section in node details when the node reports no temperature readings.

## v0.30.0 - 2026-11-25

### Added
- Show Docker container names alongside processes and threads in the CPU, memory, disk I/O, and network rankings for Linux nodes. The Agent matches process cgroups to containers on the local Docker daemon.

## v0.29.0 - 2026-11-20

### Added
- Show yesterday's, today's, and month-to-date traffic for the configured primary network interface in one compact row on each dashboard card. Totals include received and sent bytes and use Beijing time.

## v0.28.1 - 2026-11-19

### Fixed
- Use the configured primary network interface by default for daily and month-to-date traffic, so traffic that crosses a physical interface and a virtual interface does not inflate the displayed totals. Use the interface selector to inspect another interface or the all-interface totals.

## v0.28.0 - 2026-11-19

### Added
- Show a stacked bar chart of the last 30 days of received and sent traffic for each node, along with the total since the first day of the month. Usage is summed across reported interfaces using Beijing time, and dates without samples are marked separately.
- Use existing hourly traffic totals and recent minute samples, including the current hour, for network usage statistics.

## v0.27.0 - 2026-11-19

### Added
- Show the top 10 CPU, memory, disk I/O, and network consumers in Linux node details. CPU, disk I/O, and network rank individual threads, while memory ranks processes by resident memory.
- Store the latest resource rankings per node with database migration V019. Network sampling uses bpftrace on Linux nodes with socket tracepoint support.

## v0.26.1 - 2026-11-18

### Fixed
- Use the Linux distribution ID and version from `os-release` when legacy detection incorrectly identifies Ubuntu or another Debian derivative as Debian.

## v0.26.0 - 2026-11-18

### Added
- Let dashboard users choose automatic grouping, grouping by IPv4 subnet, or a single grid. Automatic grouping gives subnets their own section when at least four nodes match the current filters. The browser remembers the selected mode.

## v0.25.1 - 2026-11-18

### Added
- Publish a standalone Docker Compose file and an annotated environment template for launching the prebuilt application and PostgreSQL from an empty directory.
- Initialize and migrate the bundled PostgreSQL database at startup, then serve requests with a dedicated database writer login.

### Fixed
- Apply the ARM CPU topology migration on fresh databases whose baseline already defines the topology columns and constraint.

## v0.25.0 - 2026-11-18

### Security
- Require a separate `SERVER_STATUS_WEB_ACCESS_KEY` for the dashboard, alerts, static assets, and monitoring read APIs. Before upgrading, set this key in `.env`. Use HTTP Basic with username `viewer` and the dashboard key as the password. Update Homepage widgets to send the same credentials.
- Prevent downstream caching of monitoring data and apply browser security headers to the dashboard.

### Added
- Provide a public Docker Compose deployment with automatic HTTPS via Caddy and a deployment guide. The prebuilt-image Compose configuration binds the central service to loopback by default.

## v0.24.1 - 2026-08-28

### Fixed
- Show RAID-aware physical disk counts and mounted writable filesystem capacity in node summaries so RAID arrays and `/snap` loop mounts no longer inflate dashboard storage totals.

## v0.24.0 - 2026-08-25

### Added
- Collect SMART cumulative host writes from Linux NVMe SSDs and SATA SSDs that report standard write units, then display the value as TBW in storage health details.

## v0.23.4 - 2026-08-16

### Fixed
- Enable TLS 1.2 explicitly in generated Windows Agent install and upgrade commands, and stop immediately when the download fails instead of attempting to run a missing executable.

## v0.23.3 - 2026-08-14

### Changed
- Retain raw node, filesystem, network, and GPU metric partitions for 7 days instead of 90 days; hourly rollups remain available for 24 months.

## v0.23.2 - 2026-08-07

### Fixed
- Run libvirt `virsh` collection in an isolated session so an interactive PolicyKit helper cannot suspend the Agent and make a KVM node appear offline.
- Start Linux Agents through `setsid` so installer and compatibility deployments do not retain the invoking SSH terminal across automatic updates.

## v0.23.1 - 2026-08-06

### Fixed
- Call the valid libvirt `virsh guestinfo <domain> --os` command so QEMU Guest Agent operating-system details can be collected when available.

## v0.23.0 - 2026-08-06

### Added
- Discover libvirt KVM domains from Linux agents and persist their name, UUID, state, vCPU, configured memory, virtual disk capacity, guest operating system, architecture, and machine type as change-tracked inventory.
- Show active KVM virtual machines in node details, while preserving previously reported inventory when `virsh` is unavailable or a critical domain query fails.

## v0.22.1 - 2026-08-06

### Fixed
- Run cascading node deletion as a tracked background task so large metric histories no longer exceed the HTTP write timeout and surface as Nginx 502 responses.

## v0.22.0 - 2026-08-03

### Added
- Prefer local IPMI fan, voltage, current, and power readings on physical Linux nodes, with per-type fallback to hwmon when IPMI is unavailable.

## v0.21.0 - 2026-08-03

### Added
- Collect Linux hwmon fan speed, voltage, current, and power readings for physical nodes, persist current sensor snapshots, and show them only on physical-node details.

## v0.20.1 - 2026-07-30

### Fixed
- Exclude filesystems reported as `ro` or `read-only` from capacity alerts, dashboard disk usage, and history so read-only runtime volumes do not trigger false critical alerts.

## v0.20.0 - 2026-07-28

### Added
- Add Admin Token-protected node deletion to the detail page and API, including complete cascading cleanup of credentials, inventory, metrics, and alerts.

## v0.19.0 - 2026-07-28

### Added
- Add a public Homepage Custom API summary for normal, offline, and alerting server counts, backed by current node status and persistent alert events, with standalone configuration documentation.

## v0.18.0 - 2026-07-27

### Added
- Persist offline, filesystem-capacity, normalized-load, SMART, RAID, and hardware-temperature alert lifecycles with severity escalation, recovery tracking, multi-instance evaluation locking, and 365-day resolved-event retention.
- Add a public filtered and cursor-paginated alerts API plus a responsive current-alert and history page linked from the node dashboard.

### Fixed
- Request the smartctl background log for SCSI and SAS devices so supported disks can report values such as power-on hours.

## v0.17.0 - 2026-07-27

### Added
- Collect SAS grown defect, ECC-corrected, and non-medium error counters on Linux and Windows, derive ECC/non-medium increments from accepted snapshots, and expose the totals and increments in storage health details.
- Discover StorCLI/PERCCLI on Linux and show each RAID controller, virtual drive, physical slot, disk interface, controller state, and active rebuild progress in node details.

## v0.16.3 - 2026-07-25

### Fixed
- Run the macOS installer download pipeline inside a foreground `sudo` shell so zsh cannot suspend installation while `sudo` accesses the TTY.

## v0.16.2 - 2026-07-24

### Fixed
- Preserve the unquoted NSIS `/D=` argument when extracting smartmontools into the Windows Agent directory under `Program Files`.

## v0.16.1 - 2026-07-24

### Fixed
- Make bundled smartmontools release assets readable by the unprivileged central server process.

## v0.16.0 - 2026-07-24

### Added
- Collect Windows disk inventory and SMART health through an automatically installed smartmontools 7.5 dependency.
- Download and atomically refresh smartmontools during both Windows Agent installation and manual Agent upgrades.
- Publish the verified official smartmontools Windows installer and corresponding source archive with every release.

## v0.15.1 - 2026-07-24

### Fixed
- Prefer an explicit SMART pass or fail result over a missing availability flag when displaying RAID passthrough health.

## v0.15.0 - 2026-07-24

### Added
- Collect Linux hwmon CPU, motherboard, GPU, and storage temperatures for node details.
- Collect SMART model, power-on hours, error counters, wear, and risk from direct disks and smartmontools-discovered RAID passthrough members.
- Persist current hardware health snapshots and show SMART availability instead of assuming missing data is healthy.

### Fixed
- Run Windows Agent downloads and install or upgrade actions in one PowerShell invocation so a single paste cannot stop after the silent download step.
- Read the Windows product name from the registry so modern Windows Server releases no longer fall back to a generic label.
- Preaggregate filesystem and network history instead of running correlated resource aggregates for every timeline point.

### Changed
- Replace the dashboard favicon with the server status brand icon.
- Downsample 24-hour node and GPU history to five-minute points while preserving minute points for shorter ranges and hourly rollups for longer ranges.
- Cache successful history responses for 30 seconds with request coalescing, ETag revalidation, gzip compression, and server timing headers.
- Render node details before their history request completes so slow charts no longer block current hardware and status data.

## v0.14.2 - 2026-07-23

### Fixed
- Replace deprecated BITSAdmin downloads in Windows install and update commands with a PowerShell WebClient command compatible with both Command Prompt and PowerShell.

## v0.14.1 - 2026-07-23

### Fixed
- Avoid PowerShell intercepting the Windows Agent update command's temporary-file cleanup redirection.

## v0.14.0 - 2026-07-23

### Added
- Add a Windows Agent update command to existing node details and preserve the installed node configuration during upgrades.

## v0.13.1 - 2026-07-23

### Fixed
- Quote the macOS Agent installation path when reporting the installed version.

## v0.13.0 - 2026-07-23

### Added
- Add a zero-dependency macOS 11+ `zsh` Agent with report v1 inventory fingerprints, CPU, memory, filesystem, and network collection.
- Install the macOS Agent as a root `LaunchDaemon` from the dashboard without an app bundle, code signing, or notarization.
- Publish and bundle the architecture-independent macOS Agent with the existing verified Release assets.
- Distinguish Apple Silicon Performance and Efficiency core counts in inventory, database queries, dashboard details, and Excel exports.
- Apply verified macOS script updates atomically from the central Release cache and restart through `launchd`.

## v0.12.0 - 2026-07-22

### Added
- Export all monitored machines to an Admin Token-protected Excel workbook with overview, CPU, memory, disk, filesystem, network, and GPU worksheets.
- Collect the SMBIOS product name and SKU for physical Linux servers and show the server model in node details.

### Fixed
- Deduplicate multiple mount points for the same filesystem UUID so inventory and metric reports do not contain duplicate filesystem keys.

## v0.11.0 - 2026-07-21

### Added
- Bundle matching-version Linux `amd64/arm64` and Windows `amd64` Agent binaries with unified SHA-256 checksums in every released central image.
- Verify the bundled Agent assets and executable version after publishing the multi-architecture central image.

### Changed
- Serve `latest` and the central image's fixed Agent version from verified read-only bundled assets, while retaining the persistent GitHub-backed cache for historical versions.
- Store the central image's writable Release cache under `/var/cache/server-status` instead of the size-limited `/tmp` filesystem.

### Fixed
- Prevent current-version Agent installation from returning 502 when the central container's temporary filesystem is full or GitHub is temporarily unreachable.

## v0.10.0 - 2026-07-21

### Added
- Add an operating-system filter to the node dashboard that combines with the existing Tag filter.

### Changed
- Build the Windows Agent with Go 1.20.14 for Windows Server 2008 R2 and later, using an isolated module and the official `x/sys/windows/svc` service lifecycle.
- Publish Windows Agent releases for `amd64`, matching the 64-bit-only Windows Server 2008 R2 baseline.

### Fixed
- Remove the Go 1.10 native service callback bridge that could leave the Agent indefinitely in `START_PENDING`.

## v0.8.0 - 2026-07-21

### Added
- Persist per-GPU minute metrics and hourly rollups, and show separate GPU utilization and framebuffer memory history charts in node details.
- Add up to five administrator-managed tags to every node card, with a top-level tag filter and an Admin Token-protected tag editor.

## v0.7.0 - 2026-07-21

### Added
- Collect NVIDIA GPU utilization and framebuffer memory usage through `nvidia-smi`, preserving separate current metrics for every GPU.
- Mark GPU-equipped nodes with the NVIDIA icon and show per-GPU utilization in node details.

## v0.6.0 - 2026-07-21

### Added
- Let administrators select the network interface whose IP identifies each node on dashboard cards and controls IP-based node ordering.
- Persist the selected interface with a PostgreSQL migration and expose an Admin Token-protected update endpoint.
- Remember a successfully authenticated Admin Token in the browser for 30 days, clearing it when it expires or is rejected.

### Changed
- Extend database verification to cover network preferences, cross-node constraints, and runtime role permissions.

## v0.5.1 - 2026-07-21

### Changed
- Show each node's current Agent version beside its colored availability indicator instead of repeating the textual online status.
- Reduce the physical-server icon size in dashboard card titles.

### Fixed
- Prefer an IPv4 address bound to a detected Linux bridge for node display and `/24` grouping, while preserving the existing address fallback for nodes without a bridge.

## v0.5.0 - 2026-07-20

### Added
- Let released central servers direct older Agents to download, verify, atomically install, and restart into the matching Release version without changing their Agent ID, Node Token, labels, or collection settings.
- Detect physical and virtual machines, expose CPU package thread topology, and mark physical servers in the dashboard with per-package thread counts.
- Group dashboard cards by IPv4 `/24` subnet and sort groups and nodes numerically by address.
- Follow the operating system light or dark color scheme across dashboard cards, controls, dialogs, tables, and history charts.

### Changed
- Embed the Release tag in central container images so update decisions use the exact published Agent version.

## v0.4.4 - 2026-07-20

### Added
- Proxy, verify, and persistently cache Agent Release assets on the central server so target nodes no longer need direct GitHub access.

## v0.4.2 - 2026-07-20

### Added
- Show operating system details, memory and disk capacities, and 1/5/15-minute load averages on node cards.
- Expose current load averages in the public node summary API.

## v0.4.1 - 2026-07-20

### Fixed
- Exclude read-only filesystem mounts from current and historical disk-usage aggregation so Snap squashfs images cannot force a node to 100% disk usage.

## v0.4.0 - 2026-07-20

### Added
- Add dashboard-based node creation with one-time install commands and a centrally hosted Agent installer.
- Install release binaries for Linux amd64/arm64 under `/opt/server-agent`, verify SHA-256 checksums, and configure an idempotent root crontab watchdog.

### Changed
- Mark registered nodes without reports as pending and prefer their configured display names in the dashboard.
- Make GitHub Release installation the default Agent deployment path without requiring Go, Python, a repository checkout, or SSH on the target node.
- Deploy the central service from the pinned GHCR image instead of building it from source on the target host.

## v0.3.2 - 2026-07-18

### Fixed
- Pass the repository explicitly to GitHub CLI release commands so post-publish verification works without a checked-out working tree.

## v0.3.1 - 2026-07-18

### Added
- Add a post-publish job that verifies all Agent release assets and both required GHCR image platforms before the release workflow succeeds.

## v0.3.0 - 2026-07-18

### Added
- Add a tag-triggered GitHub Actions release workflow that publishes versioned static Agent binaries and checksums to GitHub Releases.
- Add multi-architecture central server image publishing to GHCR with semantic tags, SBOM, and provenance attestations.
- Add a reusable Agent release builder and a `--version` command with build-time tag injection.

### Changed
- Make the Dockerfile cross-compile for the requested Buildx target while preserving dependency-layer caching.
- Make local and one-command Agent builds use the same injected version and baseline amd64 instruction set as release builds.

## v0.2.0 - 2026-07-18

### Added
- Add a public responsive Web dashboard with node cards, full hardware details, and minute/hour history charts.
- Add public latest-state, node-detail, and ranged-history APIs without changing Agent or admin authentication.
- Add aggregate disk read/write collection, current rates, raw storage, and hourly rollups.

## v0.1.0 - 2026-07-18

### Added
- Add a Linux agent that collects CPU, memory, block-device, filesystem, network traffic, and IP address data every minute.
- Add an authenticated central HTTP service with transactional PostgreSQL ingestion, current-state queries, hourly rollups, and partition maintenance.
- Add the initial PostgreSQL monitoring schema, retention functions, validation SQL, Docker deployment, and least-privilege runtime roles.
- Add one-command Agent deployment that registers or rotates credentials, atomically installs the binary, configures watchdog startup, and verifies the first report.
- Add unit and race-tested report validation, collector parsing, HTTP authentication, retry behavior, and deployment documentation with a complete data-flow diagram.
