(function () {
  "use strict";

  const app = document.getElementById("app");
  const refreshButton = document.getElementById("refresh-button");
  const updatedAt = document.getElementById("updated-at");
  const exportButton = document.getElementById("export-button");
  const addNodeButton = document.getElementById("add-node-button");
  const addNodeDialog = document.getElementById("add-node-dialog");
  const addNodeForm = document.getElementById("add-node-form");
  const addNodeError = document.getElementById("add-node-error");
  const createNodeButton = document.getElementById("create-node-button");
  const installCommandResult = document.getElementById("install-command-result");
  const installCommand = document.getElementById("install-command");
  const copyInstallCommand = document.getElementById("copy-install-command");
  const agentUpdateDialog = document.getElementById("agent-update-dialog");
  const agentUpdateContext = document.getElementById("agent-update-context");
  const agentUpdateCommand = document.getElementById("agent-update-command");
  const copyAgentUpdateCommand = document.getElementById("copy-agent-update-command");
  const exportDialog = document.getElementById("export-dialog");
  const exportForm = document.getElementById("export-form");
  const exportAdminToken = document.getElementById("export-admin-token");
  const exportError = document.getElementById("export-error");
  const confirmExport = document.getElementById("confirm-export");
  const networkPreferenceDialog = document.getElementById("network-preference-dialog");
  const networkPreferenceForm = document.getElementById("network-preference-form");
  const networkPreferenceContext = document.getElementById("network-preference-context");
  const networkPreferenceToken = document.getElementById("network-preference-token");
  const networkPreferenceError = document.getElementById("network-preference-error");
  const saveNetworkPreference = document.getElementById("save-network-preference");
  const tagDialog = document.getElementById("tag-dialog");
  const tagForm = document.getElementById("tag-form");
  const tagInputs = Array.from(tagDialog.querySelectorAll("[data-tag-input]"));
  const tagAdminToken = document.getElementById("tag-admin-token");
  const tagError = document.getElementById("tag-error");
  const saveTags = document.getElementById("save-tags");
  const deleteNodeDialog = document.getElementById("delete-node-dialog");
  const deleteNodeForm = document.getElementById("delete-node-form");
  const deleteNodeContext = document.getElementById("delete-node-context");
  const deleteNodeAdminToken = document.getElementById("delete-node-admin-token");
  const deleteNodeError = document.getElementById("delete-node-error");
  const confirmDeleteNode = document.getElementById("confirm-delete-node");
  const ranges = ["1h", "6h", "24h", "7d", "30d", "90d"];
  const adminTokenStorageKey = "server-status.admin-token";
  const adminTokenLifetimeMs = 30 * 24 * 60 * 60 * 1000;
  const storedAdminToken = loadStoredAdminToken();
  const groupingModeStorageKey = "server-status.node-grouping";
  const minimumGroupSize = 4;
  const groupingModes = [
    { value: "auto", label: `自动（满 ${minimumGroupSize} 台）` },
    { value: "subnet", label: "按网段" },
    { value: "none", label: "不分组" }
  ];
  let nodes = [];
  let selectedRange = "24h";
  let selectedResourceRanking = "cpu";
  const trafficInterfaceByNode = new Map();
  let currentDetail = null;
  let currentHistory = { points: [], gpus: [] };
  let currentGPUDevices = [];
  let refreshTimer = null;
  let resizeFrame = null;
  let cachedAdminToken = storedAdminToken.token;
  let cachedAdminTokenExpiresAt = storedAdminToken.expiresAt;
  let pendingNetworkPreference = null;
  let pendingTagNodeID = null;
  let pendingDeleteNodeID = null;
  let selectedOS = "";
  let selectedTag = "";
  let selectedGroupingMode = loadGroupingMode();
  let historyRequestSequence = 0;

  const chartColorVariables = {
    cpu: "--chart-cpu", memory: "--chart-memory", disk: "--chart-disk",
    read: "--chart-read", write: "--chart-write", rx: "--chart-rx", tx: "--chart-tx",
    gpu: "--chart-cpu", gpuMemory: "--chart-memory"
  };

  function themeColor(variable) {
    return getComputedStyle(document.documentElement).getPropertyValue(variable).trim();
  }

  function escapeHTML(value) {
    return String(value ?? "").replace(/[&<>'"]/g, (character) => ({
      "&": "&amp;", "<": "&lt;", ">": "&gt;", "'": "&#39;", '"': "&quot;"
    })[character]);
  }

  function loadStoredAdminToken() {
    try {
      const stored = JSON.parse(localStorage.getItem(adminTokenStorageKey) || "null");
      if (stored && typeof stored.token === "string" && stored.token && Number(stored.expires_at) > Date.now()) {
        return { token: stored.token, expiresAt: Number(stored.expires_at) };
      }
      localStorage.removeItem(adminTokenStorageKey);
    } catch (_) {
      try { localStorage.removeItem(adminTokenStorageKey); } catch (_) { /* storage is unavailable */ }
    }
    return { token: "", expiresAt: 0 };
  }

  function rememberAdminToken(token) {
    cachedAdminToken = token;
    cachedAdminTokenExpiresAt = Date.now() + adminTokenLifetimeMs;
    try {
      localStorage.setItem(adminTokenStorageKey, JSON.stringify({
        token,
        expires_at: cachedAdminTokenExpiresAt
      }));
    } catch (_) { /* private browsing or storage policy may block persistence */ }
  }

  function clearStoredAdminToken() {
    cachedAdminToken = "";
    cachedAdminTokenExpiresAt = 0;
    try { localStorage.removeItem(adminTokenStorageKey); } catch (_) { /* storage is unavailable */ }
  }

  function currentAdminToken() {
    if (cachedAdminTokenExpiresAt <= Date.now()) clearStoredAdminToken();
    return cachedAdminToken;
  }

  function loadGroupingMode() {
    try {
      const stored = localStorage.getItem(groupingModeStorageKey);
      if (groupingModes.some((mode) => mode.value === stored)) return stored;
    } catch (_) { /* storage is unavailable */ }
    return "auto";
  }

  function clamp(value, min, max) { return Math.min(max, Math.max(min, Number(value) || 0)); }
  function formatPercent(value) { return `${clamp(value, 0, 100).toFixed(1)}%`; }
  function formatBytes(value) {
    let amount = Number(value) || 0;
    const units = ["B", "KiB", "MiB", "GiB", "TiB", "PiB"];
    let unit = 0;
    while (Math.abs(amount) >= 1024 && unit < units.length - 1) { amount /= 1024; unit += 1; }
    const digits = unit === 0 ? 0 : amount >= 100 ? 0 : amount >= 10 ? 1 : 2;
    return `${amount.toFixed(digits)} ${units[unit]}`;
  }
  function formatRate(value) { return `${formatBytes(value)}/s`; }
  function formatDuration(seconds) {
    const value = Number(seconds) || 0;
    const days = Math.floor(value / 86400);
    const hours = Math.floor((value % 86400) / 3600);
    return days > 0 ? `${days} 天 ${hours} 小时` : `${hours} 小时`;
  }
  function hasValue(value) { return value !== null && value !== undefined; }
  function formatTemperature(value) { return hasValue(value) ? `${Number(value).toFixed(1)} °C` : "--"; }
  function formatPowerOnHours(value) {
    if (!hasValue(value)) return "--";
    const hours = Math.max(0, Number(value) || 0);
    const days = Math.floor(hours / 24);
    const remainder = Math.floor(hours % 24);
    return days > 0 ? `${days} 天 ${remainder} 小时` : `${Math.floor(hours)} 小时`;
  }
  function formatLoad(value) { return (Number(value) || 0).toFixed(2); }
  function formatOS(node) {
    const name = String(node.os_name || "").trim();
    const version = String(node.os_version || "").trim();
    if (!name || name.toLowerCase() === "unknown") return "系统待采集";
    return version ? `${name}: ${version}` : name;
  }
  function osFilterValue(node) {
    const name = String(node.os_name || "").trim();
    return !name || name.toLowerCase() === "unknown" ? "__unknown__" : name.toLowerCase();
  }
  function osFilterLabel(node) {
    return osFilterValue(node) === "__unknown__" ? "待采集" : String(node.os_name).trim();
  }
  function formatTime(value, includeSeconds, timeZone) {
    if (!value) return "--";
    return new Intl.DateTimeFormat("zh-CN", {
      month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit",
      second: includeSeconds ? "2-digit" : undefined, hour12: false, timeZone
    }).format(new Date(value));
  }
  function displayName(node) { return node.display_name || node.hostname; }
  function usageClass(value) { return value >= 90 ? "danger" : value >= 75 ? "warning" : ""; }
  function statusText(status) { return ({ online: "在线", offline: "离线", pending: "待安装", disabled: "已禁用" })[status] || status; }
  function isPhysicalNode(node) {
    const machineType = String(node.machine_type || "").toLowerCase();
    if (machineType) return machineType === "physical";
    const packages = Number(node.cpu_package_count) || 0;
    return packages > 1 && (Number(node.cpu_logical_thread_count) || 0) > packages;
  }
  function isWindowsNode(node) {
    return String(node.os_name || "").trim().toLowerCase().startsWith("windows");
  }
  function cpuLabel(node) {
    const packageThreads = (node.cpu_threads_per_package || []).map(Number).filter((threads) => threads > 0);
    const totalThreads = Number(node.cpu_logical_thread_count) || packageThreads.reduce((sum, threads) => sum + threads, 0);
    if (!totalThreads) return "CPU";
    const threads = isPhysicalNode(node) && packageThreads.length > 1 ? packageThreads.join("+") : totalThreads;
    return `CPU · ${threads} 线程`;
  }
  function parseIPv4(value) {
    const address = String(value || "").trim().split("/", 1)[0];
    const parts = address.split(".");
    if (parts.length !== 4 || parts.some((part) => !/^\d{1,3}$/.test(part))) return null;
    const octets = parts.map(Number);
    return octets.every((octet) => octet >= 0 && octet <= 255) ? octets : null;
  }
  function compareOctets(left, right) {
    for (let index = 0; index < left.length; index += 1) {
      if (left[index] !== right[index]) return left[index] - right[index];
    }
    return 0;
  }
  function compareNodeNames(left, right) {
    return String(displayName(left) || "").localeCompare(String(displayName(right) || ""), "zh-CN", { numeric: true });
  }
  function groupNodesBySubnet(items) {
    const subnets = new Map();
    const unassigned = [];
    items.forEach((node) => {
      const octets = parseIPv4(node.primary_ip);
      if (!octets) {
        unassigned.push(node);
        return;
      }
      const subnetOctets = octets.slice(0, 3);
      const key = subnetOctets.join(".");
      if (!subnets.has(key)) subnets.set(key, { label: `${key}.0/24`, octets: subnetOctets, nodes: [] });
      subnets.get(key).nodes.push(node);
    });

    const groups = Array.from(subnets.values()).sort((left, right) => compareOctets(left.octets, right.octets));
    groups.forEach((group) => group.nodes.sort((left, right) => {
      const addressOrder = compareOctets(parseIPv4(left.primary_ip), parseIPv4(right.primary_ip));
      return addressOrder || compareNodeNames(left, right);
    }));
    if (unassigned.length) {
      unassigned.sort(compareNodeNames);
      groups.push({ label: "未分配 IPv4", nodes: unassigned });
    }
    return groups;
  }
  function progress(label, value) {
    const percent = clamp(value, 0, 100);
    return `<div class="metric-row"><div class="metric-row-head"><span>${label}</span><strong>${formatPercent(percent)}</strong></div><div class="progress"><i class="${usageClass(percent)}" style="width:${percent}%"></i></div></div>`;
  }

  function tagBadges(tags, className) {
    const values = (tags || []).slice(0, 5);
    return `<span class="${className}">${values.map((tag) => `<span class="tag-badge">${escapeHTML(tag)}</span>`).join("")}</span>`;
  }

  function cardNetworkUsage(usage) {
    if (!usage) return '<div class="card-traffic">未设置主网卡</div>';
    const periods = [["昨日", usage.yesterday_bytes], ["今日", usage.today_bytes], ["本月", usage.month_to_date_bytes]];
    if (!usage.as_of && periods.every(([, bytes]) => !hasValue(bytes))) {
      return '<div class="card-traffic">主网卡流量统计更新中</div>';
    }
    const asOf = usage.as_of ? ` · 统计截至 ${escapeHTML(formatTime(usage.as_of, true, "Asia/Shanghai"))}` : "";
    const totals = periods.map(([label, bytes]) => {
      return `<span>${label} <strong>${hasValue(bytes) ? formatBytes(bytes) : "—"}</strong></span>`;
    }).join("");
    return `<div class="card-traffic" aria-label="主网卡收发总量，按北京时间统计" title="主网卡收发总量 · 北京时间${asOf}">
      <span>主网卡</span><div class="card-traffic-totals">${totals}</div>
    </div>`;
  }

  function nodeCard(node) {
    const memoryPercent = node.memory_usage_percent || 0;
    const addressAndOS = `${node.primary_ip || "未获取 IP"} - ${formatOS(node)}`;
    const agentVersion = String(node.agent_version || "--").trim() || "--";
    const status = statusText(node.status);
    const physicalIcon = isPhysicalNode(node) ? '<img class="physical-server-icon" src="/assets/cloud-server.svg" alt="" title="物理服务器">' : "";
    const nvidiaIcon = node.has_nvidia_gpu ? '<img class="nvidia-icon" src="/assets/nvidia.svg" alt="" title="NVIDIA GPU">' : "";
    return `<button class="node-card" type="button" data-node-id="${escapeHTML(node.node_id)}">
      <div class="card-head">
        <div class="card-title"><strong class="card-name">${physicalIcon}${nvidiaIcon}<span>${escapeHTML(displayName(node))}</span></strong><span class="card-meta">${escapeHTML(addressAndOS)}</span>${tagBadges(node.tags, "card-tags")}</div>
        <span class="status-label" aria-label="${escapeHTML(`${status}，Agent ${agentVersion}`)}" title="${escapeHTML(`${status} · Agent ${agentVersion}`)}"><i class="status-dot ${escapeHTML(node.status)}" aria-hidden="true"></i><span class="agent-version">${escapeHTML(agentVersion)}</span></span>
      </div>
      <div class="metric-list">
        ${progress(cpuLabel(node), node.cpu_usage_percent)}
        ${progress(`内存 · ${formatBytes(node.memory_total_bytes)}`, memoryPercent)}
        ${progress(`磁盘 · ${formatBytes(node.disk_total_bytes)} 挂载容量`, node.disk_usage_percent)}
      </div>
      <div class="io-strip">
        <div class="io-item"><span>磁盘读取</span><strong>↓ ${formatRate(node.disk_read_bytes_per_second)}</strong></div>
        <div class="io-item"><span>磁盘写入</span><strong>↑ ${formatRate(node.disk_write_bytes_per_second)}</strong></div>
        <div class="io-item load-item"><span>Load Average (1/5/15)</span><strong>${formatLoad(node.load_1)} / ${formatLoad(node.load_5)} / ${formatLoad(node.load_15)}</strong></div>
      </div>
      ${cardNetworkUsage(node.primary_network_usage)}
    </button>`;
  }

  function nodeGrid(items) {
    return `<div class="node-grid">${items.map(nodeCard).join("")}</div>`;
  }

  function renderNodeGroups(items) {
    let groups = groupNodesBySubnet(items);
    if (selectedGroupingMode === "none") return nodeGrid(groups.flatMap((group) => group.nodes));

    if (selectedGroupingMode === "auto") {
      const ungrouped = groups.filter((group) => group.nodes.length < minimumGroupSize).flatMap((group) => group.nodes);
      groups = groups.filter((group) => group.nodes.length >= minimumGroupSize);
      if (!groups.length) return nodeGrid(ungrouped);
      if (ungrouped.length) groups.push({ label: "其他节点", nodes: ungrouped });
    }

    const sections = groups.map((group, index) => `<section class="node-group" aria-labelledby="node-group-${index}">
      <div class="node-group-head">
        <h2 id="node-group-${index}"><code>${escapeHTML(group.label)}</code></h2>
        <span>${group.nodes.length} 台</span>
      </div>
      ${nodeGrid(group.nodes)}
    </section>`).join("");
    return `<div class="node-groups">${sections}</div>`;
  }

  async function apiFetch(path) {
    const response = await fetch(path, { headers: { Accept: "application/json" } });
    if (!response.ok) {
      let message = `请求失败 (${response.status})`;
      try { message = (await response.json()).error || message; } catch (_) { /* response is not JSON */ }
      throw new Error(message);
    }
    return response.json();
  }

  function setLoading(active) {
    refreshButton.classList.toggle("is-loading", active);
    refreshButton.disabled = active;
  }

  async function loadNodes(silent) {
    setLoading(true);
    if (!silent) app.innerHTML = '<div class="loading-state"><span class="spinner"></span><span>正在读取节点状态</span></div>';
    try {
      const data = await apiFetch("/api/v1/nodes");
      nodes = data.nodes || [];
      renderList();
      updatedAt.textContent = `更新于 ${formatTime(new Date(), true)}`;
    } catch (error) {
      if (!silent) renderError(error);
    } finally {
      setLoading(false);
    }
  }

  function renderList() {
    currentDetail = null;
    const restoreGroupingFocus = document.activeElement?.id === "grouping-mode";
    const osLabels = new Map();
    const tagLabels = new Map();
    nodes.forEach((node) => {
      const key = osFilterValue(node);
      if (!osLabels.has(key)) osLabels.set(key, osFilterLabel(node));
    });
    nodes.flatMap((node) => node.tags || []).forEach((tag) => {
      const key = tag.toLowerCase();
      if (!tagLabels.has(key)) tagLabels.set(key, tag);
    });
    const availableOS = Array.from(osLabels, ([key, label]) => ({ key, label })).sort((left, right) => left.label.localeCompare(right.label, "zh-CN", { sensitivity: "base" }));
    const availableTags = Array.from(tagLabels, ([key, label]) => ({ key, label })).sort((left, right) => left.label.localeCompare(right.label, "zh-CN", { sensitivity: "base" }));
    if (selectedOS && !osLabels.has(selectedOS)) selectedOS = "";
    if (selectedTag && !tagLabels.has(selectedTag)) selectedTag = "";
    const visibleNodes = nodes.filter((node) => {
      const matchesOS = !selectedOS || osFilterValue(node) === selectedOS;
      const matchesTag = !selectedTag || (node.tags || []).some((tag) => tag.toLowerCase() === selectedTag);
      return matchesOS && matchesTag;
    });
    const counts = visibleNodes.reduce((result, node) => {
      result[node.status] = (result[node.status] || 0) + 1;
      return result;
    }, {});
    const osOptions = availableOS.map((os) => `<option value="${escapeHTML(os.key)}"${os.key === selectedOS ? " selected" : ""}>${escapeHTML(os.label)}</option>`).join("");
    const tagOptions = availableTags.map((tag) => `<option value="${escapeHTML(tag.key)}"${tag.key === selectedTag ? " selected" : ""}>${escapeHTML(tag.label)}</option>`).join("");
    const groupingOptions = groupingModes.map((mode) => `<option value="${mode.value}"${mode.value === selectedGroupingMode ? " selected" : ""}>${mode.label}</option>`).join("");
    const hasActiveFilter = selectedOS || selectedTag;
    app.innerHTML = `<div class="page-heading">
      <div><h1>节点状态</h1><p>${hasActiveFilter ? `${visibleNodes.length} / ${nodes.length}` : nodes.length} 台服务器的最新一分钟快照</p></div>
      <div class="list-tools">
        <label class="list-filter"><span>操作系统</span><select id="os-filter"${availableOS.length ? "" : " disabled"}><option value="">全部</option>${osOptions}</select></label>
        <label class="list-filter"><span>Tag</span><select id="tag-filter"${availableTags.length ? "" : " disabled"}><option value="">全部</option>${tagOptions}</select></label>
        <label class="list-filter"><span>分组</span><select id="grouping-mode">${groupingOptions}</select></label>
        <div class="status-counts">
        <span class="status-count"><i class="status-dot online"></i>在线 <strong>${counts.online || 0}</strong></span>
        <span class="status-count"><i class="status-dot offline"></i>离线 <strong>${counts.offline || 0}</strong></span>
        ${counts.pending ? `<span class="status-count"><i class="status-dot pending"></i>待安装 <strong>${counts.pending}</strong></span>` : ""}
        ${counts.disabled ? `<span class="status-count"><i class="status-dot disabled"></i>禁用 <strong>${counts.disabled}</strong></span>` : ""}
        </div>
      </div>
    </div>${visibleNodes.length ? renderNodeGroups(visibleNodes) : `<div class="empty-state"><strong>${nodes.length ? "没有匹配的节点" : "暂无节点"}</strong></div>`}`;
    document.getElementById("os-filter").addEventListener("change", (event) => {
      selectedOS = event.target.value;
      renderList();
    });
    document.getElementById("tag-filter").addEventListener("change", (event) => {
      selectedTag = event.target.value;
      renderList();
    });
    const groupingSelect = document.getElementById("grouping-mode");
    groupingSelect.addEventListener("change", (event) => {
      selectedGroupingMode = event.target.value;
      try { localStorage.setItem(groupingModeStorageKey, selectedGroupingMode); } catch (_) { /* storage is unavailable */ }
      renderList();
    });
    if (restoreGroupingFocus) groupingSelect.focus({ preventScroll: true });
    app.querySelectorAll("[data-node-id]").forEach((card) => card.addEventListener("click", () => {
      location.hash = `node/${card.dataset.nodeId}`;
    }));
  }

  async function loadDetail(nodeID) {
    const requestSequence = ++historyRequestSequence;
    setLoading(true);
    if (!currentDetail || currentDetail.node.node_id !== nodeID || !app.querySelector(".detail-head")) {
      app.innerHTML = '<div class="loading-state"><span class="spinner"></span><span>正在读取节点详情</span></div>';
    }
    const historyResult = apiFetch(`/api/v1/nodes/${encodeURIComponent(nodeID)}/history?range=${selectedRange}`)
      .then((history) => ({ history }), (error) => ({ error }));
    try {
      const detail = await apiFetch(`/api/v1/nodes/${encodeURIComponent(nodeID)}`);
      if (requestSequence !== historyRequestSequence) return;
      currentDetail = detail;
      const previousHistory = currentHistory.node_id === nodeID && currentHistory.range === selectedRange
        ? currentHistory : { resolution: "loading", points: [], gpus: [] };
      renderDetail(detail, previousHistory);
      const historySubtitle = app.querySelector("[data-history-subtitle]");
      if (historySubtitle) historySubtitle.textContent = historyResolutionLabel("loading");
      updatedAt.textContent = `更新于 ${formatTime(new Date(), true)}`;
      setLoading(false);

      const result = await historyResult;
      if (requestSequence !== historyRequestSequence) return;
      if (result.error) {
        const subtitle = app.querySelector("[data-history-subtitle]");
        if (subtitle) subtitle.textContent = "历史数据读取失败";
        return;
      }
      updateHistoryCharts(result.history);
    } catch (error) {
      if (requestSequence === historyRequestSequence) renderError(error, true);
    } finally {
      if (requestSequence === historyRequestSequence) setLoading(false);
    }
  }

  function historyResolutionLabel(resolution) {
    if (resolution === "loading") return "正在加载历史数据";
    if (resolution === "5minute") return "5 分钟汇总";
    if (resolution === "hour") return "小时汇总";
    return "分钟原始指标";
  }

  function metricTile(label, value, subtext) {
    return `<div class="metric-tile"><span>${label}</span><strong>${value}</strong><small>${subtext || "&nbsp;"}</small></div>`;
  }

  function renderDetail(detail, history) {
    const node = detail.node;
    const focusedResource = document.activeElement?.dataset.rankResource;
    const trafficSelectFocused = document.activeElement?.id === "traffic-interface";
    currentGPUDevices = detail.gpus || [];
    const alias = node.display_name && node.hostname !== "pending-registration" && node.hostname !== node.display_name && node.hostname !== node.primary_ip
      ? `<span>${escapeHTML(node.hostname)}</span>` : "";
    const lastReport = node.status === "pending" ? "等待首次上报" : `最近上报 ${formatTime(node.last_seen_at, true)}`;
    const rangeButtons = ranges.map((range) => `<button class="range-button ${range === selectedRange ? "active" : ""}" type="button" data-range="${range}">${range}</button>`).join("");
    const agentUpgradeAction = isWindowsNode(node)
      ? '<button class="secondary-button" type="button" data-agent-upgrade>更新 Agent</button>'
      : "";
    const agentActions = `<div class="detail-actions">${agentUpgradeAction}<button class="danger-button" type="button" data-delete-node>删除节点</button></div>`;
    app.innerHTML = `<div class="detail-head">
      <button class="back-button" type="button" title="返回节点列表" aria-label="返回节点列表">←</button>
      <div class="detail-title"><h1>${escapeHTML(displayName(node))}</h1><div class="detail-meta">
        <span class="status-label"><i class="status-dot ${escapeHTML(node.status)}"></i>${escapeHTML(statusText(node.status))}</span>
        <code>${escapeHTML(node.primary_ip || "未获取 IP")}</code>${alias}
        <span>${lastReport}</span>
      </div><div class="detail-tags">${tagBadges(node.tags, "detail-tag-list")}<button class="tag-edit-button" type="button" data-edit-tags title="编辑 Tag" aria-label="编辑 Tag">+</button></div></div>${agentActions}
    </div>
    <div class="metric-strip">
      ${metricTile("CPU", formatPercent(node.cpu_usage_percent), `${node.cpu_physical_core_count} 核 / ${node.cpu_logical_thread_count} 线程`)}
      ${metricTile("内存", formatPercent(node.memory_usage_percent), `${formatBytes(node.memory_used_bytes)} / ${formatBytes(node.memory_total_bytes)}`)}
      ${metricTile("磁盘", formatPercent(node.disk_usage_percent), `${node.disk_count} 块硬盘 / ${formatBytes(node.disk_total_bytes)} 挂载容量`)}
      ${metricTile("磁盘 I/O", `↓ ${formatRate(node.disk_read_bytes_per_second)}`, `↑ ${formatRate(node.disk_write_bytes_per_second)}`)}
      ${metricTile("运行时间", formatDuration(node.uptime_seconds), `${escapeHTML(node.os_name)} ${escapeHTML(node.os_version)}`)}
    </div>
    ${resourceRankingsSection(detail)}
    ${gpuSection(detail.gpus)}
    ${kvmSection(detail.kvm_virtual_machines)}
    ${temperatureSection(detail.temperatures)}
    ${isPhysicalNode(node) ? hardwareSensorSection(detail.hardware_sensors) : ""}
    ${raidSection(detail.raid_controllers)}
    ${storageHealthSection(detail.block_devices)}
    <section class="section"><div class="section-head"><div><h2>历史数据</h2><p data-history-subtitle>${historyResolutionLabel(history.resolution)}</p></div><div class="segmented" aria-label="历史时间范围">${rangeButtons}</div></div>
      <div class="chart-grid">
        ${chartPanel("resource-chart", "资源使用率", [["CPU", chartColorVariables.cpu], ["内存", chartColorVariables.memory], ["磁盘", chartColorVariables.disk]])}
        ${chartPanel("io-chart", "吞吐速率", [["磁盘读", chartColorVariables.read], ["磁盘写", chartColorVariables.write], ["网络收", chartColorVariables.rx], ["网络发", chartColorVariables.tx]])}
      </div>
      <div class="chart-grid gpu-history-grid" id="gpu-history-grid"></div>
    </section>
    ${networkUsageSection(detail.network || [])}
    <section class="section"><div class="section-head"><div><h2>硬件信息</h2><p>${node.system_model ? `服务器型号：${escapeHTML(node.system_model)} · ` : ""}${escapeHTML(node.architecture)} · Agent ${escapeHTML(node.agent_version)}</p></div></div>
      <div class="info-grid">
        <div class="info-block"><h3>CPU</h3>${cpuTable(detail.cpu_packages)}</div>
        <div class="info-block"><h3>内存</h3>${memoryTable(detail.memory_modules)}</div>
        <div class="info-block"><h3>块设备</h3>${blockTable(detail.block_devices)}</div>
        <div class="info-block"><h3>文件系统</h3>${filesystemTable(detail.filesystems)}</div>
      </div>
    </section>
    <section class="section"><div class="section-head"><div><h2>网络接口</h2><p>地址、链路状态与当前吞吐</p></div></div>${networkTable(detail.network)}</section>`;
    app.querySelector(".back-button").addEventListener("click", () => { location.hash = ""; });
    app.querySelector("[data-edit-tags]").addEventListener("click", () => openTagDialog(node));
    const agentUpgradeButton = app.querySelector("[data-agent-upgrade]");
    if (agentUpgradeButton) agentUpgradeButton.addEventListener("click", () => openAgentUpdateDialog(node));
    app.querySelector("[data-delete-node]").addEventListener("click", () => openDeleteNodeDialog(node));
    const rankingButtons = app.querySelectorAll("[data-rank-resource]");
    rankingButtons.forEach((button) => {
      if (button.dataset.rankResource === focusedResource) button.focus({ preventScroll: true });
      button.addEventListener("click", () => {
        selectedResourceRanking = button.dataset.rankResource;
        rankingButtons.forEach((item) => {
          const selected = item === button;
          item.classList.toggle("active", selected);
          item.setAttribute("aria-pressed", String(selected));
        });
        app.querySelector("#resource-ranking-results").innerHTML = resourceRankingResults(detail);
      });
    });
    app.querySelectorAll("[data-range]").forEach((button) => button.addEventListener("click", () => changeRange(node.node_id, button.dataset.range)));
    app.querySelectorAll("[data-primary-interface-id]").forEach((button) => button.addEventListener("click", () => {
      selectPrimaryNetworkInterface(node.node_id, button.dataset.primaryInterfaceId, button.dataset.interfaceName, button);
    }));
    const trafficSelect = app.querySelector("#traffic-interface");
    if (trafficSelectFocused) trafficSelect.focus({ preventScroll: true });
    loadNetworkUsage(node.node_id, detail.network || [], trafficSelect, app.querySelector("[data-network-usage]"));
    renderCharts(history);
  }

  function chartPanel(id, title, items) {
    const legend = items.map(([name, color]) => `<span class="legend-item" style="--color:var(${color})"><i></i>${name}</span>`).join("");
    return `<div class="chart-panel"><h3>${title}</h3><div class="legend">${legend}</div><div class="chart-wrap"><canvas id="${id}"></canvas></div></div>`;
  }

  function networkUsageSection(interfaces) {
    const options = interfaces.map(({ interface_id, name, is_primary }) => {
      return `<option value="${escapeHTML(interface_id)}">${escapeHTML(name)}${is_primary ? "（主网卡）" : ""}</option>`;
    }).join("");
    return `<section class="section">
      <div class="section-head">
        <div><h2>网络流量</h2><p>接收与发送用量 · 北京时间</p></div>
        <label class="list-filter traffic-filter">统计网卡
          <select id="traffic-interface"${interfaces.length ? "" : " disabled"}>
            ${options}<option value="">全部网卡（可能重复计入）</option>
          </select>
        </label>
      </div>
      <div class="chart-panel" data-network-usage></div>
    </section>`;
  }

  function loadNetworkUsage(nodeID, interfaces, select, panel) {
    const previous = trafficInterfaceByNode.get(nodeID);
    const primary = interfaces.find((item) => item.is_primary);
    const previousAvailable = previous === "" || interfaces.some((item) => item.interface_id === previous);
    select.value = previousAvailable ? previous : primary?.interface_id || "";
    let requestSequence = 0;

    async function refresh() {
      const sequence = ++requestSequence;
      const query = select.value ? `?interface_id=${encodeURIComponent(select.value)}` : "";
      panel.innerHTML = '<div class="empty-inline">正在读取网络流量</div>';
      try {
        const usage = await apiFetch(`/api/v1/nodes/${encodeURIComponent(nodeID)}/network-usage${query}`);
        if (panel.isConnected && sequence === requestSequence) renderNetworkUsage(panel, usage);
      } catch (_) {
        if (panel.isConnected && sequence === requestSequence) {
          panel.innerHTML = '<div class="empty-inline">网络流量读取失败</div>';
        }
      }
    }

    select.addEventListener("change", () => {
      trafficInterfaceByNode.set(nodeID, select.value);
      refresh();
    });
    refresh();
  }

  function trafficBytes(usage) {
    return usage.rx_bytes + usage.tx_bytes;
  }

  function trafficBreakdown(usage) {
    return `接收 ${formatBytes(usage.rx_bytes)} · 发送 ${formatBytes(usage.tx_bytes)}`;
  }

  function renderNetworkUsage(panel, { daily, month_start, month_to_date, month_days_seen }) {
    const lastIndex = daily.length - 1;
    const today = daily[lastIndex].date;
    const monthDays = Number(today.slice(-2));
    const maxBytes = Math.max(1, ...daily.map(({ usage }) => usage ? trafficBytes(usage) : 0));
    const tickSize = Math.ceil(maxBytes / 4);
    const axisMax = tickSize * 4;
    const ticks = Array.from({ length: 5 }, (_, index) => formatBytes((4 - index) * tickSize));
    const bars = daily.map(({ date, usage }) => {
      const label = usage ? `合计 ${formatBytes(trafficBytes(usage))} · ${trafficBreakdown(usage)}` : "暂无记录";
      const column = usage && trafficBytes(usage) > 0
        ? `<span class="traffic-column" style="height:${trafficBytes(usage) / axisMax * 100}%">
            <span class="traffic-rx" style="flex-grow:${usage.rx_bytes}"></span>
            <span class="traffic-tx" style="flex-grow:${usage.tx_bytes}"></span>
          </span>`
        : `<span class="traffic-column ${usage ? "traffic-zero" : "traffic-missing"}"></span>`;
      return `<button type="button" aria-label="${escapeHTML(`${date} ${label}`)}" aria-pressed="false" tabindex="-1">${column}</button>`;
    }).join("");
    const dates = [0, 7, 14, 21, lastIndex].map((index) => {
      return `<span style="grid-column:${index + 1}">${escapeHTML(daily[index].date.slice(5))}</span>`;
    }).join("");
    const monthDetails = [
      month_to_date ? trafficBreakdown(month_to_date) : "",
      month_days_seen < monthDays ? `${month_days_seen} / ${monthDays} 天有记录` : ""
    ].filter(Boolean).join(" · ");
    panel.innerHTML = `<div class="traffic-month">
      <div><h3>本月累计</h3><strong>${month_to_date ? formatBytes(trafficBytes(month_to_date)) : "暂无记录"}</strong></div>
      <div>${escapeHTML(month_start)} 至 ${escapeHTML(today)}
        <div>${monthDetails}</div>
      </div>
    </div>
    <h3>近 30 天每日用量</h3>
    <div class="legend traffic-legend">
      <span class="legend-item" style="--color:var(--chart-rx)"><i></i>接收</span>
      <span class="legend-item" style="--color:var(--chart-tx)"><i></i>发送</span>
      <span class="legend-item"><i class="traffic-missing"></i>无记录</span>
    </div>
    <div class="traffic-plot">
      <div class="traffic-axis" aria-hidden="true">${ticks.map((tick) => `<span>${tick}</span>`).join("")}</div>
      <div class="traffic-gridlines" aria-hidden="true">${ticks.map(() => "<i></i>").join("")}</div>
      <div class="traffic-bars" role="group" aria-label="近 30 天每日用量">${bars}</div>
      <div class="traffic-dates" aria-hidden="true">${dates}</div>
    </div>
    <div class="traffic-day"></div>`;

    const detail = panel.querySelector(".traffic-day");
    const buttons = [...panel.querySelectorAll(".traffic-bars button")];
    let selectedIndex = lastIndex;
    function showDay(index) {
      const { date, usage } = daily[index];
      detail.textContent = usage
        ? `${date} · 合计 ${formatBytes(trafficBytes(usage))} · ${trafficBreakdown(usage)}`
        : `${date} · 暂无记录`;
    }
    function selectDay(index) {
      buttons[selectedIndex].setAttribute("aria-pressed", "false");
      buttons[selectedIndex].tabIndex = -1;
      selectedIndex = index;
      buttons[index].setAttribute("aria-pressed", "true");
      buttons[index].tabIndex = 0;
      showDay(index);
    }
    selectDay(lastIndex);
    buttons.forEach((button, index) => {
      button.addEventListener("pointerenter", () => showDay(index));
      button.addEventListener("pointerleave", () => showDay(selectedIndex));
      button.addEventListener("click", () => selectDay(index));
      button.addEventListener("keydown", (event) => {
        if (event.key !== "ArrowLeft" && event.key !== "ArrowRight") return;
        event.preventDefault();
        const next = clamp(index + (event.key === "ArrowLeft" ? -1 : 1), 0, lastIndex);
        selectDay(next);
        buttons[next].focus();
      });
    });
  }

  async function changeRange(nodeID, range) {
    if (range === selectedRange) return;
    const previousRange = selectedRange;
    selectedRange = range;
    const requestSequence = ++historyRequestSequence;
    app.querySelectorAll("[data-range]").forEach((button) => button.classList.toggle("active", button.dataset.range === range));
    const subtitle = app.querySelector("[data-history-subtitle]");
    if (subtitle) subtitle.textContent = historyResolutionLabel("loading");
    try {
      const history = await apiFetch(`/api/v1/nodes/${encodeURIComponent(nodeID)}/history?range=${range}`);
      if (requestSequence !== historyRequestSequence) return;
      updateHistoryCharts(history);
    } catch (error) {
      if (requestSequence !== historyRequestSequence) return;
      selectedRange = previousRange;
      app.querySelectorAll("[data-range]").forEach((button) => button.classList.toggle("active", button.dataset.range === previousRange));
      if (subtitle) subtitle.textContent = "历史数据读取失败";
    }
  }

  function updateHistoryCharts(history) {
    const subtitle = app.querySelector("[data-history-subtitle]");
    if (subtitle) subtitle.textContent = historyResolutionLabel(history.resolution);
    renderCharts(history);
  }

  function renderCharts(history) {
    currentHistory = history || { points: [], gpus: [] };
    const points = currentHistory.points || [];
    drawLineChart(document.getElementById("resource-chart"), points, [
      { label: "CPU", key: "cpu_usage_percent", color: themeColor(chartColorVariables.cpu) },
      { label: "内存", key: "memory_usage_percent", color: themeColor(chartColorVariables.memory) },
      { label: "磁盘", key: "disk_usage_percent", color: themeColor(chartColorVariables.disk) }
    ], true);
    drawLineChart(document.getElementById("io-chart"), points, [
      { label: "磁盘读", key: "disk_read_bytes_per_second", color: themeColor(chartColorVariables.read) },
      { label: "磁盘写", key: "disk_write_bytes_per_second", color: themeColor(chartColorVariables.write) },
      { label: "网络收", key: "network_rx_bytes_per_second", color: themeColor(chartColorVariables.rx) },
      { label: "网络发", key: "network_tx_bytes_per_second", color: themeColor(chartColorVariables.tx) }
    ], false);
    renderGPUHistoryCharts(currentHistory.gpus || []);
  }

  function renderGPUHistoryCharts(historySeries) {
    const grid = document.getElementById("gpu-history-grid");
    if (!grid) return;
    const devices = [];
    const positions = new Map();
    currentGPUDevices.forEach((gpu) => {
      positions.set(gpu.gpu_device_id, devices.length);
      devices.push({ ...gpu, points: [] });
    });
    historySeries.forEach((gpu) => {
      const position = positions.get(gpu.gpu_device_id);
      if (position == null) {
        positions.set(gpu.gpu_device_id, devices.length);
        devices.push(gpu);
      } else {
        devices[position] = { ...devices[position], ...gpu };
      }
    });
    grid.innerHTML = devices.map((gpu, index) => chartPanel(
      `gpu-history-chart-${index}`,
      `GPU ${escapeHTML(gpu.index)} · ${escapeHTML(gpu.model_name)}`,
      [["GPU 使用率", chartColorVariables.gpu], ["显存使用率", chartColorVariables.gpuMemory]]
    )).join("");
    devices.forEach((gpu, index) => drawLineChart(
      document.getElementById(`gpu-history-chart-${index}`),
      gpu.points || [],
      [
        { label: "GPU 使用率", key: "utilization_percent", color: themeColor(chartColorVariables.gpu) },
        { label: "显存使用率", key: "memory_usage_percent", color: themeColor(chartColorVariables.gpuMemory) }
      ],
      true
    ));
  }

  function drawLineChart(canvas, points, series, percent) {
    if (!canvas) return;
    const wrap = canvas.parentElement;
    const ratio = window.devicePixelRatio || 1;
    const width = Math.max(280, Math.floor(wrap.clientWidth));
    const height = Math.max(200, Math.floor(wrap.clientHeight));
    canvas.width = width * ratio;
    canvas.height = height * ratio;
    const context = canvas.getContext("2d");
    context.scale(ratio, ratio);
    const padding = { top: 12, right: 10, bottom: 28, left: 48 };
    const plotWidth = width - padding.left - padding.right;
    const plotHeight = height - padding.top - padding.bottom;
    const maxValue = percent ? 100 : Math.max(1, ...points.flatMap((point) => series.map((item) => Number(point[item.key]) || 0))) * 1.12;
    const gridColor = themeColor("--chart-grid");
    const labelColor = themeColor("--chart-label");
    const hoverColor = themeColor("--chart-hover");

    function paint(hoverIndex) {
      context.clearRect(0, 0, width, height);
      context.font = "10px system-ui, sans-serif";
      context.textBaseline = "middle";
      context.strokeStyle = gridColor;
      context.fillStyle = labelColor;
      context.lineWidth = 1;
      for (let step = 0; step <= 4; step += 1) {
        const y = padding.top + plotHeight * step / 4;
        const value = maxValue * (1 - step / 4);
        context.beginPath(); context.moveTo(padding.left, y); context.lineTo(width - padding.right, y); context.stroke();
        const label = percent ? `${value.toFixed(0)}%` : compactRate(value);
        context.textAlign = "right"; context.fillText(label, padding.left - 7, y);
      }
      if (!points.length) {
        context.textAlign = "center"; context.fillStyle = labelColor;
        context.fillText("所选范围暂无历史数据", padding.left + plotWidth / 2, padding.top + plotHeight / 2);
        return;
      }
      series.forEach((item) => {
        context.beginPath(); context.strokeStyle = item.color; context.lineWidth = 1.7; context.lineJoin = "round";
        points.forEach((point, index) => {
          const x = padding.left + (points.length === 1 ? plotWidth / 2 : plotWidth * index / (points.length - 1));
          const y = padding.top + plotHeight * (1 - clamp(point[item.key], 0, maxValue) / maxValue);
          if (index === 0) context.moveTo(x, y); else context.lineTo(x, y);
        });
        context.stroke();
      });
      context.fillStyle = labelColor; context.textAlign = "left"; context.fillText(formatTime(points[0].bucket_at), padding.left, height - 10);
      context.textAlign = "right"; context.fillText(formatTime(points[points.length - 1].bucket_at), width - padding.right, height - 10);
      if (hoverIndex != null) {
        const x = padding.left + (points.length === 1 ? plotWidth / 2 : plotWidth * hoverIndex / (points.length - 1));
        context.strokeStyle = hoverColor; context.lineWidth = 1; context.beginPath(); context.moveTo(x, padding.top); context.lineTo(x, padding.top + plotHeight); context.stroke();
      }
    }
    paint(null);

    let tooltip = wrap.querySelector(".chart-tooltip");
    if (tooltip) tooltip.remove();
    tooltip = document.createElement("div");
    tooltip.className = "chart-tooltip";
    tooltip.hidden = true;
    wrap.appendChild(tooltip);
    canvas.onpointermove = (event) => {
      if (!points.length) return;
      const rect = canvas.getBoundingClientRect();
      const localX = clamp(event.clientX - rect.left - padding.left, 0, plotWidth);
      const index = points.length === 1 ? 0 : Math.round(localX / plotWidth * (points.length - 1));
      const point = points[index];
      paint(index);
      tooltip.innerHTML = `<strong>${formatTime(point.bucket_at, true)}</strong><br>${series.map((item) => `${item.label}: ${percent ? formatPercent(point[item.key]) : formatRate(point[item.key])}`).join("<br>")}`;
      tooltip.hidden = false;
      const x = padding.left + (points.length === 1 ? plotWidth / 2 : plotWidth * index / (points.length - 1));
      tooltip.style.left = `${x > width * .58 ? Math.max(4, x - 154) : Math.min(width - 150, x + 8)}px`;
    };
    canvas.onpointerleave = () => { tooltip.hidden = true; paint(null); };
  }

  function compactRate(value) {
    const amount = Number(value) || 0;
    if (amount >= 1024 ** 3) return `${(amount / 1024 ** 3).toFixed(1)}G/s`;
    if (amount >= 1024 ** 2) return `${(amount / 1024 ** 2).toFixed(1)}M/s`;
    if (amount >= 1024) return `${(amount / 1024).toFixed(0)}K/s`;
    return `${amount.toFixed(0)}B/s`;
  }

  function table(headers, rows) {
    if (!rows.length) return '<div class="table-wrap"><div class="empty-inline">暂无数据</div></div>';
    return `<div class="table-wrap"><table class="data-table"><thead><tr>${headers.map((header) => `<th>${header}</th>`).join("")}</tr></thead><tbody>${rows.join("")}</tbody></table></div>`;
  }

  function resourceRankingsSection(detail) {
    const sample = detail.resource_rankings;
    const buttons = [["cpu", "CPU"], ["memory", "内存"], ["disk_io", "磁盘 I/O"], ["network", "网络"]]
      .map(([key, label]) => {
        const selected = key === selectedResourceRanking;
        return `<button class="range-button ${selected ? "active" : ""}" type="button" data-rank-resource="${key}" aria-pressed="${selected}" aria-controls="resource-ranking-results">${label}</button>`;
      }).join("");
    return `<section class="section" aria-labelledby="resource-ranking-heading">
      <div class="section-head"><div><h2 id="resource-ranking-heading">资源占用排行 · 前 10</h2>
        ${sample ? `<p>最近采样 ${formatTime(sample.collected_at, true)}</p>` : ""}
      </div><div class="segmented" role="group" aria-label="排行指标">${buttons}</div></div>
      <div id="resource-ranking-results">${resourceRankingResults(detail)}</div>
    </section>`;
  }

  function resourceRankingResults(detail) {
    const node = detail.node;
    const sample = detail.resource_rankings;
    const metric = selectedResourceRanking;
    const byMemory = metric === "memory";
    const byCPU = metric === "cpu";
    const byNetwork = metric === "network";
    const descriptions = {
      cpu: "按两次采样之间的线程 CPU 使用率排序，100% 表示占满一个逻辑核心。",
      memory: "按进程常驻内存（RSS）排序。同一进程的线程共享内存，进程只列一次。",
      disk_io: "按两次采样之间的线程磁盘读写总速率排序。",
      network: "按约 3 秒内的线程 IPv4/IPv6 套接字收发总速率排序。"
    };
    const unavailable = {
      cpu: "等待有效的连续 CPU 采样",
      memory: "暂未读取到进程内存",
      disk_io: "等待连续采样，Agent 需要读取线程 I/O 的权限",
      network: "需要 bpftrace、内核套接字追踪点和相应权限"
    };
    const rows = sample?.[metric];
    if (!rows?.length) {
      let message = rows ? "本次采样无活动记录" : unavailable[metric];
      if (!sample) {
        if (node.status === "pending") message = "等待 Agent 首次上报";
        else if (isWindowsNode(node) || /^(macOS|darwin)/i.test(node.os_name || "")) message = "资源占用排行目前支持 Linux 节点";
        else message = "等待支持资源排行的 Linux Agent 上报";
      }
      return `<p class="ranking-description">${descriptions[metric]}</p><div class="table-wrap"><div class="empty-inline">${message}</div></div>`;
    }

    const headers = ["排名", byMemory ? "进程" : "线程", "Docker 容器", "PID"];
    if (!byMemory) headers.push("TID");
    if (byMemory) headers.push("常驻内存");
    else if (byCPU) headers.push("CPU 使用率");
    else headers.push(byNetwork ? "接收" : "读取", byNetwork ? "发送" : "写入", "合计");

    return `<p class="ranking-description">${descriptions[metric]}</p>${table(headers, rows.map((item, index) => {
      const cells = [index + 1, escapeHTML(item.name || "—"), escapeHTML(item.docker_container || "—"), `<code>${escapeHTML(item.pid)}</code>`];
      if (!byMemory) cells.push(`<code>${escapeHTML(item.tid)}</code>`);
      if (byMemory) cells.push(formatBytes(item.rss_bytes));
      else if (byCPU) cells.push(formatPercent(item.percent));
      else {
        const input = item.input_bytes_per_second;
        const output = item.output_bytes_per_second;
        cells.push(formatRate(input), formatRate(output), formatRate(input + output));
      }
      return `<tr>${cells.map((cell) => `<td>${cell}</td>`).join("")}</tr>`;
    }))}`;
  }

  function cpuTable(items) {
    return table(["型号", "核心拓扑", "最高频率"], (items || []).map((item) => {
      const classes = item.performance_cores || item.efficiency_cores
        ? ` · ${item.performance_cores || 0}P + ${item.efficiency_cores || 0}E`
        : "";
      return `<tr><td>${escapeHTML([item.vendor, item.model_name].filter(Boolean).join(" "))}</td><td>${item.physical_cores} 核 / ${item.logical_threads} 线程${classes}</td><td>${item.max_frequency_mhz ? `${item.max_frequency_mhz.toFixed(0)} MHz` : "--"}</td></tr>`;
    }));
  }
  function memoryTable(items) {
    return table(["插槽", "型号", "容量", "类型 / 速率"], (items || []).map((item) => `<tr><td>${escapeHTML(item.slot_name || "--")}</td><td>${escapeHTML(item.model_name || item.part_number || item.manufacturer || "--")}</td><td>${formatBytes(item.size_bytes)}</td><td>${escapeHTML(item.memory_type || "--")}${item.speed_mts ? ` / ${item.speed_mts} MT/s` : ""}</td></tr>`));
  }
  function blockTable(items) {
    return table(["设备", "型号 / 序列号", "类型", "容量"], (items || []).map((item) => `<tr><td><code>${escapeHTML(item.device_name)}</code></td><td>${escapeHTML(item.model_name || item.vendor || "--")}<small class="table-subline">${escapeHTML(item.serial_number || item.wwn || "")}</small></td><td>${escapeHTML(item.device_kind)}</td><td>${formatBytes(item.size_bytes)}</td></tr>`));
  }
  function filesystemTable(items) {
    return table(["挂载点", "设备 / 类型", "使用", "容量"], (items || []).map((item) => `<tr><td><code>${escapeHTML(item.mount_point)}</code></td><td>${escapeHTML(item.device_name)} / ${escapeHTML(item.filesystem_type)}</td><td>${formatPercent(item.used_percent)}</td><td>${formatBytes(item.used_bytes)} / ${formatBytes(item.total_bytes)}</td></tr>`));
  }
  function gpuMeter(value) {
    const percent = clamp(value, 0, 100);
    return `<div class="gpu-meter"><strong>${formatPercent(percent)}</strong><div class="progress"><i class="${usageClass(percent)}" style="width:${percent}%"></i></div></div>`;
  }
  function gpuSection(items) {
    if (!items || !items.length) return "";
    const rows = items.map((item) => `<tr><td><span class="gpu-model"><img class="nvidia-icon" src="/assets/nvidia.svg" alt=""><span><strong>GPU ${item.index}</strong><small>${escapeHTML(item.model_name)}</small></span></span></td><td><span class="gpu-cell-label">GPU 使用率</span>${gpuMeter(item.utilization_percent)}</td><td><span class="gpu-cell-label">显存使用率</span>${gpuMeter(item.memory_usage_percent)}</td><td><span class="gpu-cell-label">显存</span>${formatBytes(item.memory_used_bytes)} / ${formatBytes(item.memory_total_bytes)}</td></tr>`);
    return `<section class="section gpu-section"><div class="section-head"><div><h2>GPU</h2><p>${items.length} 张 NVIDIA GPU 的当前负载</p></div></div>${table(["设备", "GPU 使用率", "显存使用率", "显存"], rows)}</section>`;
  }
  function kvmStateBadge(state) {
    const normalized = String(state || "").trim().toLowerCase();
    const states = {
      running: { label: "运行中", level: "healthy" },
      idle: { label: "空闲", level: "healthy" },
      paused: { label: "已暂停", level: "warning" },
      "in shutdown": { label: "关机中", level: "warning" },
      shutdown: { label: "已关机", level: "unknown" },
      "shut off": { label: "已关闭", level: "unknown" },
      pmsuspended: { label: "已休眠", level: "unknown" },
      crashed: { label: "已崩溃", level: "critical" },
      blocked: { label: "阻塞", level: "critical" }
    };
    const meta = states[normalized] || { label: state || "未知", level: "unknown" };
    return `<span class="health-badge ${meta.level}">${escapeHTML(meta.label)}</span>`;
  }
  function kvmSection(items) {
    if (!items || !items.length) return "";
    const rows = items.map((item) => {
      const system = item.os_name || item.os_type || "--";
      const platform = [item.architecture, item.machine_type].filter(Boolean).join(" · ");
      return `<tr><td><strong>${escapeHTML(item.name)}</strong><small class="table-subline"><code>${escapeHTML(item.uuid)}</code></small></td><td>${kvmStateBadge(item.state)}</td><td>${item.vcpus} vCPU</td><td>${formatBytes(item.memory_bytes)}</td><td>${item.disk_bytes ? formatBytes(item.disk_bytes) : "--"}</td><td>${escapeHTML(system)}${platform ? `<small class="table-subline">${escapeHTML(platform)}</small>` : ""}</td></tr>`;
    });
    return `<section class="section kvm-section"><div class="section-head"><div><h2>KVM 虚拟机</h2><p>${items.length} 台 libvirt 虚拟机</p></div></div>${table(["名称 / UUID", "状态", "CPU", "内存", "磁盘", "系统"], rows)}</section>`;
  }
  function temperatureSection(items) {
    if (!items?.length) return "";
    const componentLabels = { cpu: "CPU", motherboard: "主板", gpu: "GPU", storage: "硬盘", other: "其他" };
    const rows = items.map((item) => {
      const overCritical = hasValue(item.critical_celsius) && item.temperature_celsius >= item.critical_celsius;
      const overHigh = hasValue(item.high_celsius) && item.temperature_celsius >= item.high_celsius;
      const state = overCritical ? "critical" : overHigh ? "warning" : "healthy";
      const threshold = [
        hasValue(item.high_celsius) ? `高温 ${formatTemperature(item.high_celsius)}` : "",
        hasValue(item.critical_celsius) ? `临界 ${formatTemperature(item.critical_celsius)}` : ""
      ].filter(Boolean).join(" / ") || "--";
      return `<tr><td>${escapeHTML(componentLabels[item.component] || componentLabels.other)}</td><td>${escapeHTML(item.label)}</td><td><strong class="temperature-value ${state}">${formatTemperature(item.temperature_celsius)}</strong></td><td>${threshold}</td></tr>`;
    });
    return `<section class="section temperature-section"><div class="section-head"><div><h2>温度</h2><p>当前硬件传感器读数</p></div></div>${table(["组件", "传感器", "当前温度", "阈值"], rows)}</section>`;
  }
  function hardwareSensorMeta(sensorType) {
    return ({
      fan: { label: "风扇转速", unit: "RPM", digits: 0 },
      voltage: { label: "电压", unit: "V", digits: 2 },
      current: { label: "电流", unit: "A", digits: 2 },
      power: { label: "功率", unit: "W", digits: 1 }
    })[sensorType] || { label: "其他", unit: "", digits: 2 };
  }
  function formatHardwareSensorValue(item, value) {
    if (!hasValue(value)) return "--";
    const meta = hardwareSensorMeta(item.sensor_type);
    return `${Number(value).toFixed(meta.digits)}${meta.unit ? ` ${meta.unit}` : ""}`;
  }
  function hardwareSensorState(item) {
    if (item.fault || hasValue(item.critical_value) && item.value >= item.critical_value) return "critical";
    if (item.alarm || hasValue(item.min_value) && item.value < item.min_value || hasValue(item.max_value) && item.value > item.max_value) return "warning";
    return "healthy";
  }
  function hardwareSensorSection(items) {
    const rows = (items || []).map((item) => {
      const state = hardwareSensorState(item);
      const threshold = [
        hasValue(item.min_value) ? `下限 ${formatHardwareSensorValue(item, item.min_value)}` : "",
        hasValue(item.max_value) ? `上限 ${formatHardwareSensorValue(item, item.max_value)}` : "",
        hasValue(item.critical_value) ? `临界 ${formatHardwareSensorValue(item, item.critical_value)}` : ""
      ].filter(Boolean).join(" / ") || "--";
      const status = item.fault ? "故障" : item.alarm ? "告警" : state === "critical" ? "临界" : state === "warning" ? "超限" : "正常";
      return `<tr><td>${escapeHTML(hardwareSensorMeta(item.sensor_type).label)}</td><td>${escapeHTML(item.label)}</td><td><strong class="sensor-value ${state}">${formatHardwareSensorValue(item, item.value)}</strong></td><td>${threshold}</td><td><span class="health-badge ${state}">${status}</span></td></tr>`;
    });
    return `<section class="section hardware-sensor-section"><div class="section-head"><div><h2>传感器</h2><p>实体机风扇、电气与功率读数</p></div></div>${table(["类型", "传感器", "当前值", "阈值", "状态"], rows)}</section>`;
  }
  function healthBadge(level) {
    const labels = { healthy: "正常", warning: "注意", critical: "高风险", unknown: "未知" };
    return `<span class="health-badge ${escapeHTML(level || "unknown")}">${labels[level] || labels.unknown}</span>`;
  }
  function raidStateMeta(state) {
    const value = String(state || "").trim();
    const normalized = value.toLowerCase();
    const labels = {
      optl: "最佳", optimal: "最佳", onln: "在线", online: "在线",
      dgrd: "降级", degraded: "降级", pdgd: "部分降级",
      rbld: "重建中", rebuilding: "重建中", "in progress": "进行中",
      jbod: "JBOD", ugood: "未配置良好", ghs: "全局热备", dhs: "专用热备",
      offln: "离线", offline: "离线", ubad: "故障", failed: "故障",
      msng: "缺失", missing: "缺失", "needs attention": "需要注意"
    };
    let level = "unknown";
    if (["optl", "optimal", "onln", "online", "ghs", "dhs"].includes(normalized)) level = "healthy";
    if (["dgrd", "degraded", "pdgd", "rbld", "rebuilding", "in progress", "needs attention"].includes(normalized)) level = "warning";
    if (["offln", "offline", "ubad", "failed", "msng", "missing"].includes(normalized)) level = "critical";
    return { label: labels[normalized] || value || "未知", level };
  }
  function raidStateBadge(state) {
    const meta = raidStateMeta(state);
    const code = state && meta.label !== state ? `<small class="table-subline"><code>${escapeHTML(state)}</code></small>` : "";
    return `<span class="health-badge ${meta.level}">${escapeHTML(meta.label)}</span>${code}`;
  }
  function raidRebuildCell(item) {
    if (hasValue(item.rebuild_progress)) {
      const progress = clamp(Number(item.rebuild_progress), 0, 100);
      return `<div class="raid-rebuild"><strong>${progress.toFixed(1)}%</strong><div class="progress"><i class="warning" style="width:${progress}%"></i></div>${item.estimated_time_left ? `<small>${escapeHTML(item.estimated_time_left)}</small>` : ""}</div>`;
    }
    const rebuilding = raidStateMeta(item.state).label === "重建中" || String(item.rebuild_status || "").toLowerCase() === "in progress";
    return rebuilding ? '<span class="raid-progress-pending">等待进度</span>' : "--";
  }
  function raidSection(controllers) {
    if (!controllers || !controllers.length) return "";
    const virtualDriveCount = controllers.reduce((sum, item) => sum + (item.virtual_drives || []).length, 0);
    const physicalDriveCount = controllers.reduce((sum, item) => sum + (item.physical_drives || []).length, 0);
    const contents = controllers.map((controller) => {
      const virtualRows = (controller.virtual_drives || []).map((item) => `<tr><td><code>${item.drive_group_id}/${item.virtual_drive_id}</code></td><td>${escapeHTML(item.name || item.raid_level)}<small class="table-subline">${escapeHTML(item.raid_level)}</small></td><td>${raidStateBadge(item.state)}</td><td>${escapeHTML(item.access || "--")}<small class="table-subline">一致性 ${escapeHTML(item.consistency || "--")}</small></td><td><code>${escapeHTML(item.cache || "--")}</code></td><td>${formatBytes(item.size_bytes)}</td></tr>`);
      const physicalRows = (controller.physical_drives || []).map((item) => {
        const slot = hasValue(item.enclosure_id) ? `${item.enclosure_id}:${item.slot}` : String(item.slot);
        const driveGroup = hasValue(item.drive_group_id) ? `DG ${item.drive_group_id}` : "未加入磁盘组";
        const sectorSize = item.sector_size_bytes ? `扇区 ${formatBytes(item.sector_size_bytes)}` : "";
        return `<tr><td><code>${escapeHTML(slot)}</code><small class="table-subline">DID ${item.device_id}</small></td><td>${escapeHTML(item.model)}<small class="table-subline">${escapeHTML(driveGroup)}</small></td><td>${raidStateBadge(item.state)}</td><td><strong>${escapeHTML(item.interface)}</strong><small class="table-subline">${escapeHTML(item.media_type)}</small></td><td>${formatBytes(item.size_bytes)}${sectorSize ? `<small class="table-subline">${sectorSize}</small>` : ""}</td><td>${raidRebuildCell(item)}</td></tr>`;
      });
      return `<div class="raid-controller"><div class="raid-controller-head"><div><strong>控制器 ${controller.controller_id} · ${escapeHTML(controller.model)}</strong><small>${controller.drive_group_count} 个磁盘组 · ${controller.virtual_drive_count} 个虚拟盘 · ${controller.physical_drive_count} 块物理盘</small></div>${raidStateBadge(controller.state)}</div><div class="raid-table-block"><h3>虚拟磁盘</h3>${table(["DG/VD", "名称 / RAID", "状态", "访问 / 一致性", "缓存", "容量"], virtualRows)}</div><div class="raid-table-block"><h3>物理磁盘</h3>${table(["机箱:槽位", "型号 / 磁盘组", "状态", "接口 / 介质", "容量 / 扇区", "重建进度"], physicalRows)}</div></div>`;
    }).join("");
    return `<section class="section raid-section"><div class="section-head"><div><h2>RAID 控制器</h2><p>${controllers.length} 张控制器 · ${virtualDriveCount} 个虚拟盘 · ${physicalDriveCount} 块物理盘</p></div></div>${contents}</section>`;
  }
  function storageRiskReasons(reasons) {
    const labels = {
      smart_failed: "SMART 总体失败", prefail_attribute: "预故障属性越界",
      nvme_critical_warning: "NVMe 严重警告", pending_sectors: "存在待映射扇区",
      uncorrectable_sectors: "存在不可校正扇区", reallocated_sectors: "存在重映射扇区",
      device_errors: "存在介质或设备错误", age_attribute: "寿命属性越界",
      device_error_log: "设备错误日志非空", self_test_errors: "自检记录失败",
      wear_exhausted: "寿命已耗尽", wear_high: "剩余寿命偏低",
      scsi_grown_defects: "SAS 存在新增介质缺陷",
      scsi_ecc_errors_increased: "本周期 SAS ECC 纠错增加",
      scsi_non_medium_errors_increased: "本周期 SAS 非介质错误增加"
    };
    return (reasons || []).map((reason) => labels[reason] || reason).join("；");
  }
  function smartHealthDetail(item) {
    if (!item.health_collected_at) return "SMART 未采集";
    if (item.smart_status === "passed" || item.smart_status === "failed") {
      const passthrough = item.raid_passthrough ? "（RAID 透传）" : "";
      return `SMART ${item.smart_status === "passed" ? "通过" : "失败"}${passthrough}`;
    }
    if (!item.smart_available) return "SMART 不可用";
    if (!item.smart_enabled) return "SMART 未启用";
    return "SMART 状态未知";
  }
  function storageHealthSection(items) {
    const rows = (items || []).map((item) => {
      const access = item.raid_passthrough
        ? `<span class="access-badge">RAID 透传</span><code>${escapeHTML(item.smart_device_type || "")}</code>`
        : escapeHTML([item.protocol, item.smart_device_type].filter(Boolean).join(" / ") || item.device_kind);
      const smartDetail = smartHealthDetail(item);
      const smartStatus = `${healthBadge(item.health_collected_at ? item.risk_level : "unknown")}<small class="table-subline">${smartDetail}</small>`;
      const reasons = storageRiskReasons(item.risk_reasons);
      const protocol = String(item.protocol || "").toLowerCase();
      const errorLabel = protocol.includes("scsi") ? "未校正错误" : protocol.includes("nvme") ? "介质错误" : "错误日志";
      const counterWithDelta = (label, total, delta) => hasValue(total)
        ? `${label} ${total}${hasValue(delta) ? ` / 本周期 +${delta}` : ""}`
        : "";
      const formatTBW = (bytes) => {
        const value = Number(bytes);
        if (!Number.isFinite(value) || value < 0) return "--";
        return `${(value / 1e12).toLocaleString("zh-CN", { maximumFractionDigits: 2 })} TB`;
      };
      const counters = [
        hasValue(item.error_count) ? `${errorLabel} ${item.error_count}` : "",
        hasValue(item.reallocated_sectors) ? `重映射 ${item.reallocated_sectors}` : "",
        hasValue(item.pending_sectors) ? `待映射 ${item.pending_sectors}` : "",
        hasValue(item.uncorrectable_sectors) ? `不可校正 ${item.uncorrectable_sectors}` : "",
        hasValue(item.scsi_grown_defects) ? `SAS grown defect ${item.scsi_grown_defects}` : "",
        counterWithDelta("SAS ECC 纠错", item.scsi_ecc_corrected, item.scsi_ecc_corrected_delta),
        counterWithDelta("SAS 非介质错误", item.scsi_non_medium_errors, item.scsi_non_medium_errors_delta),
        hasValue(item.host_writes_bytes) ? `累计写入（TBW） ${formatTBW(item.host_writes_bytes)}` : "",
        hasValue(item.percentage_used) ? `寿命已用 ${Number(item.percentage_used).toFixed(0)}%` : "",
        hasValue(item.read_error_rate_normalized) ? `读错误率 标准化 ${item.read_error_rate_normalized}${hasValue(item.read_error_rate_raw) ? ` / 原始 ${item.read_error_rate_raw}` : ""}` : ""
      ].filter(Boolean);
      return `<tr><td><code>${escapeHTML(item.device_name)}</code><small class="table-subline">${escapeHTML(item.device_kind)}</small></td><td>${escapeHTML(item.model_name || item.vendor || "--")}<small class="table-subline">${escapeHTML(item.serial_number || item.wwn || "")}</small></td><td class="storage-access">${access}</td><td>${formatBytes(item.size_bytes)}</td><td><strong>${formatTemperature(item.temperature_celsius)}</strong></td><td>${formatPowerOnHours(item.power_on_hours)}</td><td>${smartStatus}${reasons ? `<small class="risk-reasons">${escapeHTML(reasons)}</small>` : ""}</td><td>${counters.length ? counters.map((value) => `<small class="counter-line">${escapeHTML(value)}</small>`).join("") : "--"}</td></tr>`;
    });
    const passthroughCount = (items || []).filter((item) => item.raid_passthrough).length;
    const subtitle = passthroughCount > 0 ? `${items.length} 块设备，其中 ${passthroughCount} 块经 RAID 控制器透传` : `${(items || []).length} 块设备`;
    return `<section class="section storage-health-section"><div class="section-head"><div><h2>存储健康</h2><p>${subtitle}</p></div></div>${table(["设备", "型号 / 序列号", "接入方式", "容量", "温度", "通电时长", "SMART / 风险", "错误与寿命"], rows)}</section>`;
  }
  function networkTable(items) {
    return table(["接口", "地址", "链路", "接收", "发送", "首页 IP"], (items || []).map((item) => {
      const hasAddress = (item.addresses || []).length > 0;
      const buttonText = item.is_primary ? '<span aria-hidden="true">✓</span> 已选择' : "选择";
      const disabled = item.is_primary || !hasAddress;
      const title = !hasAddress ? ' title="接口暂无 IP 地址"' : "";
      return `<tr class="${item.is_primary ? "selected-network-row" : ""}"><td><code>${escapeHTML(item.name)}</code><br>${escapeHTML(item.mac_address || "")}</td><td>${(item.addresses || []).map((address) => `<code>${escapeHTML(address)}</code>`).join("<br>") || "--"}</td><td>${item.link_up ? "已连接" : "未连接"}${item.link_speed_mbps ? ` / ${item.link_speed_mbps} Mbps` : ""}</td><td>${formatRate((item.rx_bits_per_second || 0) / 8)}</td><td>${formatRate((item.tx_bits_per_second || 0) / 8)}</td><td><button class="network-select-button ${item.is_primary ? "active" : ""}" type="button" data-primary-interface-id="${escapeHTML(item.interface_id)}" data-interface-name="${escapeHTML(item.name)}"${disabled ? " disabled" : ""}${title}>${buttonText}</button></td></tr>`;
    }));
  }

  function openNetworkPreferenceDialog(nodeID, interfaceID, interfaceName, errorMessage) {
    pendingNetworkPreference = { nodeID, interfaceID, interfaceName };
    networkPreferenceContext.textContent = `${interfaceName} 将作为首页卡片的 IP 来源`;
    networkPreferenceError.textContent = errorMessage || "";
    networkPreferenceError.hidden = !errorMessage;
    networkPreferenceToken.value = currentAdminToken();
    networkPreferenceDialog.showModal();
    networkPreferenceToken.focus();
  }

  function closeNetworkPreferenceDialog() {
    networkPreferenceDialog.close();
  }

  async function updatePrimaryNetworkInterface(nodeID, interfaceID, token) {
    const response = await fetch(`/api/v1/admin/nodes/${encodeURIComponent(nodeID)}/primary-network-interface`, {
      method: "PUT",
      headers: {
        Accept: "application/json",
        Authorization: `Bearer ${token}`,
        "Content-Type": "application/json"
      },
      body: JSON.stringify({ interface_id: interfaceID })
    });
    if (!response.ok) {
      let message = `保存失败 (${response.status})`;
      try { message = (await response.json()).error || message; } catch (_) { /* response is not JSON */ }
      const error = new Error(message);
      error.status = response.status;
      throw error;
    }
  }

  async function selectPrimaryNetworkInterface(nodeID, interfaceID, interfaceName, button) {
    const adminToken = currentAdminToken();
    if (!adminToken) {
      openNetworkPreferenceDialog(nodeID, interfaceID, interfaceName);
      return;
    }
    button.disabled = true;
    button.textContent = "保存中";
    try {
      await updatePrimaryNetworkInterface(nodeID, interfaceID, adminToken);
      await loadDetail(nodeID);
    } catch (error) {
      if (error.status === 401) clearStoredAdminToken();
      openNetworkPreferenceDialog(nodeID, interfaceID, interfaceName, error.status === 401 ? "Admin Token 无效" : error.message);
    }
  }

  async function submitNetworkPreference(event) {
    event.preventDefault();
    if (!networkPreferenceForm.reportValidity() || !pendingNetworkPreference) return;
    const token = networkPreferenceToken.value.trim();
    networkPreferenceError.hidden = true;
    saveNetworkPreference.disabled = true;
    saveNetworkPreference.textContent = "正在保存";
    try {
      await updatePrimaryNetworkInterface(pendingNetworkPreference.nodeID, pendingNetworkPreference.interfaceID, token);
      rememberAdminToken(token);
      const nodeID = pendingNetworkPreference.nodeID;
      closeNetworkPreferenceDialog();
      await loadDetail(nodeID);
    } catch (error) {
      if (error.status === 401) clearStoredAdminToken();
      networkPreferenceError.textContent = error.status === 401 ? "Admin Token 无效" : error.message;
      networkPreferenceError.hidden = false;
    } finally {
      saveNetworkPreference.disabled = false;
      saveNetworkPreference.textContent = "确认选择";
    }
  }

  function openTagDialog(node) {
    pendingTagNodeID = node.node_id;
    tagInputs.forEach((input, index) => { input.value = (node.tags || [])[index] || ""; });
    tagAdminToken.value = currentAdminToken();
    tagError.hidden = true;
    tagError.textContent = "";
    tagDialog.showModal();
    tagInputs[0].focus();
  }

  function closeTagDialog() {
    tagDialog.close();
  }

  async function updateNodeTags(nodeID, tags, token) {
    const response = await fetch(`/api/v1/admin/nodes/${encodeURIComponent(nodeID)}/tags`, {
      method: "PUT",
      headers: {
        Accept: "application/json",
        Authorization: `Bearer ${token}`,
        "Content-Type": "application/json"
      },
      body: JSON.stringify({ tags })
    });
    if (!response.ok) {
      let message = `保存失败 (${response.status})`;
      try { message = (await response.json()).error || message; } catch (_) { /* response is not JSON */ }
      const error = new Error(message);
      error.status = response.status;
      throw error;
    }
    return response.json();
  }

  async function submitTags(event) {
    event.preventDefault();
    if (!tagForm.reportValidity() || !pendingTagNodeID) return;
    const tags = tagInputs.map((input) => input.value.trim()).filter(Boolean);
    const token = tagAdminToken.value.trim();
    tagError.hidden = true;
    saveTags.disabled = true;
    saveTags.textContent = "正在保存";
    try {
      await updateNodeTags(pendingTagNodeID, tags, token);
      rememberAdminToken(token);
      const nodeID = pendingTagNodeID;
      closeTagDialog();
      await loadDetail(nodeID);
    } catch (error) {
      if (error.status === 401) clearStoredAdminToken();
      tagError.textContent = error.status === 401 ? "Admin Token 无效" : error.message;
      tagError.hidden = false;
    } finally {
      saveTags.disabled = false;
      saveTags.textContent = "保存";
    }
  }

  function openDeleteNodeDialog(node) {
    pendingDeleteNodeID = node.node_id;
    const address = node.primary_ip || node.hostname;
    deleteNodeContext.textContent = `${displayName(node)}${address ? ` · ${address}` : ""}`;
    deleteNodeAdminToken.value = currentAdminToken();
    deleteNodeError.hidden = true;
    deleteNodeError.textContent = "";
    deleteNodeDialog.showModal();
    deleteNodeAdminToken.focus();
  }

  function closeDeleteNodeDialog() {
    deleteNodeDialog.close();
  }

  async function deleteNode(nodeID, token) {
    const response = await fetch(`/api/v1/admin/nodes/${encodeURIComponent(nodeID)}`, {
      method: "DELETE",
      headers: {
        Accept: "application/json",
        Authorization: `Bearer ${token}`
      }
    });
    if (!response.ok) {
      let message = `删除失败 (${response.status})`;
      try { message = (await response.json()).error || message; } catch (_) { /* response is not JSON */ }
      const error = new Error(message);
      error.status = response.status;
      throw error;
    }
    const task = await response.json();
    const statusURL = response.headers.get("Location") || task.status_url;
    if (!statusURL) throw new Error("删除任务缺少状态地址");

    let status = task;
    while (status.status !== "completed") {
      if (status.status === "failed") throw new Error(status.error || "后台删除失败");
      await new Promise((resolve) => setTimeout(resolve, 1000));
      const statusResponse = await fetch(statusURL, {
        headers: {
          Accept: "application/json",
          Authorization: `Bearer ${token}`
        }
      });
      if (!statusResponse.ok) {
        let message = `查询删除状态失败 (${statusResponse.status})`;
        try { message = (await statusResponse.json()).error || message; } catch (_) { /* response is not JSON */ }
        const error = new Error(message);
        error.status = statusResponse.status;
        throw error;
      }
      status = await statusResponse.json();
    }
  }

  async function submitDeleteNode(event) {
    event.preventDefault();
    if (!deleteNodeForm.reportValidity() || !pendingDeleteNodeID) return;
    const token = deleteNodeAdminToken.value.trim();
    deleteNodeError.hidden = true;
    confirmDeleteNode.disabled = true;
    confirmDeleteNode.textContent = "正在删除";
    try {
      await deleteNode(pendingDeleteNodeID, token);
      rememberAdminToken(token);
      closeDeleteNodeDialog();
      currentDetail = null;
      currentHistory = { points: [], gpus: [] };
      location.hash = "";
    } catch (error) {
      if (error.status === 401) clearStoredAdminToken();
      deleteNodeError.textContent = error.status === 401 ? "Admin Token 无效" : error.message;
      deleteNodeError.hidden = false;
    } finally {
      confirmDeleteNode.disabled = false;
      confirmDeleteNode.textContent = "删除节点";
    }
  }

  function renderError(error, withBack) {
    app.innerHTML = `<div class="error-state"><strong>数据读取失败</strong><span>${escapeHTML(error.message)}</span>${withBack ? '<button class="back-button" type="button" title="返回节点列表" aria-label="返回节点列表">←</button>' : ""}</div>`;
    const back = app.querySelector(".back-button");
    if (back) back.addEventListener("click", () => { location.hash = ""; });
  }

  function shellQuote(value) {
    return `'${String(value).replace(/'/g, `'\\''`)}'`;
  }

  function powerShellLiteral(value) {
    return `'${String(value).replace(/'/g, "''")}'`;
  }

  function windowsAgentPath(filename) {
    return `[System.IO.Path]::Combine([System.Environment]::CurrentDirectory, ${powerShellLiteral(filename)})`;
  }

  function buildWindowsDownloadStatement(downloadURL, filename) {
    return `(New-Object System.Net.WebClient).DownloadFile(${powerShellLiteral(downloadURL)}, ${windowsAgentPath(filename)})`;
  }

  function buildWindowsProcessStatement(filename, args, failureMessage) {
    const invoke = `& (${windowsAgentPath(filename)}) ${args.map(powerShellLiteral).join(" ")}`;
    return `${invoke}; if ((Get-Variable -Name LASTEXITCODE).Value -ne 0) { throw ${powerShellLiteral(failureMessage)} }`;
  }

  function buildWindowsPowerShellCommand(statements) {
    const preamble = [
      `Set-Variable -Name ErrorActionPreference -Value 'Stop'`,
      `[System.Net.ServicePointManager]::SecurityProtocol = [System.Net.ServicePointManager]::SecurityProtocol -bor 3072`
    ];
    return `powershell.exe -NoLogo -NoProfile -NonInteractive -Command "${preamble.concat(statements).join("; ")}"`;
  }

  function buildInstallCommand(credentials, environment, version, platform) {
    const origin = location.origin;
    if (platform.startsWith("windows-")) {
      const architecture = platform === "windows-386" ? "386" : "amd64";
      const release = version ? `v${version.replace(/^v/, "")}` : "latest";
      const asset = `server-status-agent-windows-${architecture}.exe`;
      const downloadURL = `${origin}/agent/releases/${release}/${asset}`;
      const installArguments = ["install", "--server", origin, "--id", credentials.agent_id, "--token", credentials.token];
      if (environment) installArguments.push("--environment", environment);
      return buildWindowsPowerShellCommand([
        buildWindowsDownloadStatement(downloadURL, "server-status-agent.exe"),
        buildWindowsProcessStatement("server-status-agent.exe", installArguments, "Windows Agent installation failed")
      ]);
    }
    if (platform === "macos") {
      const variables = [
        `SERVER_STATUS_URL=${shellQuote(origin)}`,
        `SERVER_STATUS_AGENT_ID=${shellQuote(credentials.agent_id)}`,
        `SERVER_STATUS_TOKEN=${shellQuote(credentials.token)}`
      ];
      if (environment) variables.push(`SERVER_STATUS_AGENT_ENVIRONMENT=${shellQuote(environment)}`);
      if (version) variables.push(`SERVER_STATUS_AGENT_VERSION=${shellQuote(version)}`);
      return `sudo env ${variables.join(" ")} sh -c "curl -fsSL ${shellQuote(`${origin}/install-agent-macos.sh`)} | sh"`;
    }
    const variables = [
      `SERVER_STATUS_URL=${shellQuote(origin)}`,
      `SERVER_STATUS_AGENT_ID=${shellQuote(credentials.agent_id)}`,
      `SERVER_STATUS_TOKEN=${shellQuote(credentials.token)}`
    ];
    if (environment) variables.push(`SERVER_STATUS_AGENT_ENVIRONMENT=${shellQuote(environment)}`);
    if (version) variables.push(`SERVER_STATUS_AGENT_VERSION=${shellQuote(version)}`);
    return `curl -fsSL ${shellQuote(`${origin}/install-agent.sh`)} | sudo env ${variables.join(" ")} sh`;
  }

  function buildWindowsUpgradeCommand() {
    const asset = "server-status-agent-windows-amd64.exe";
    const filename = "server-status-agent-upgrade.exe";
    const downloadURL = `${location.origin}/agent/releases/latest/${asset}`;
    const deleteUpgradeFile = `[System.IO.File]::Delete(${windowsAgentPath(filename)})`;
    const runUpgrade = buildWindowsProcessStatement(filename, ["upgrade"], "Windows Agent upgrade failed");
    return buildWindowsPowerShellCommand([
      deleteUpgradeFile,
      `try { ${buildWindowsDownloadStatement(downloadURL, filename)}; ${runUpgrade} } finally { ${deleteUpgradeFile} }`
    ]);
  }

  function openAgentUpdateDialog(node) {
    agentUpdateContext.textContent = `${displayName(node)} · 当前 Agent ${node.agent_version || "--"}`;
    agentUpdateCommand.textContent = buildWindowsUpgradeCommand();
    copyAgentUpdateCommand.textContent = "复制命令";
    agentUpdateDialog.showModal();
  }

  function closeAgentUpdateDialog() {
    agentUpdateDialog.close();
  }

  function resetAddNodeDialog() {
    addNodeForm.reset();
    document.getElementById("node-environment").value = "production";
    addNodeForm.hidden = false;
    installCommandResult.hidden = true;
    installCommand.textContent = "";
    addNodeError.hidden = true;
    addNodeError.textContent = "";
    createNodeButton.disabled = false;
    createNodeButton.textContent = "创建节点";
    copyInstallCommand.textContent = "复制命令";
  }

  function closeAddNodeDialog() {
    addNodeDialog.close();
  }

  async function registerNode(event) {
    event.preventDefault();
    if (!addNodeForm.reportValidity()) return;

    const adminToken = document.getElementById("admin-token").value.trim();
    const displayNameValue = document.getElementById("node-display-name").value.trim();
    const environment = document.getElementById("node-environment").value.trim();
    const version = document.getElementById("agent-version").value.trim();
    const platform = document.getElementById("node-platform").value;
    if (!adminToken || !displayNameValue) {
      addNodeError.textContent = "Admin Token 和显示名称不能为空";
      addNodeError.hidden = false;
      return;
    }
    const payload = { display_name: displayNameValue };
    if (environment) payload.labels = { environment };
    if (platform.startsWith("windows-")) {
      payload.os_name = "Windows";
      payload.architecture = platform === "windows-386" ? "386" : "amd64";
      payload.agent_version = "windows-legacy-pending";
    } else if (platform === "macos") {
      payload.os_name = "macOS";
      payload.architecture = "universal";
      payload.agent_version = "macos-script-pending";
    }

    addNodeError.hidden = true;
    createNodeButton.disabled = true;
    createNodeButton.textContent = "正在创建";
    try {
      const response = await fetch("/api/v1/admin/nodes", {
        method: "POST",
        headers: {
          Accept: "application/json",
          Authorization: `Bearer ${adminToken}`,
          "Content-Type": "application/json"
        },
        body: JSON.stringify(payload)
      });
      if (!response.ok) {
        let message = `创建失败 (${response.status})`;
        try { message = (await response.json()).error || message; } catch (_) { /* response is not JSON */ }
        if (response.status === 401) clearStoredAdminToken();
        throw new Error(message);
      }
      const credentials = await response.json();
      rememberAdminToken(adminToken);
      document.getElementById("admin-token").value = "";
      installCommand.textContent = buildInstallCommand(credentials, environment, version, platform);
      addNodeForm.hidden = true;
      installCommandResult.hidden = false;
      await loadNodes(true);
    } catch (error) {
      addNodeError.textContent = error.message;
      addNodeError.hidden = false;
    } finally {
      createNodeButton.disabled = false;
      createNodeButton.textContent = "创建节点";
    }
  }

  async function copyText(text) {
    try {
      await navigator.clipboard.writeText(text);
    } catch (_) {
      const textarea = document.createElement("textarea");
      textarea.value = text;
      textarea.style.position = "fixed";
      textarea.style.opacity = "0";
      document.body.appendChild(textarea);
      textarea.select();
      document.execCommand("copy");
      textarea.remove();
    }
  }

  async function copyCommand() {
    await copyText(installCommand.textContent);
    copyInstallCommand.textContent = "已复制";
  }

  async function downloadNodeExport(token) {
    exportButton.disabled = true;
    exportButton.textContent = "正在导出";
    try {
      const response = await fetch("/api/v1/admin/nodes/export", {
        headers: { Authorization: `Bearer ${token}` }
      });
      if (!response.ok) {
        let message = `导出失败 (${response.status})`;
        try { message = (await response.json()).error || message; } catch (_) { /* response is not JSON */ }
        if (response.status === 401) clearStoredAdminToken();
        throw new Error(message);
      }
      const workbook = await response.blob();
      const url = URL.createObjectURL(workbook);
      const link = document.createElement("a");
      link.href = url;
      link.download = `server-status-nodes-${new Date().toISOString().slice(0, 19).replace(/[-:T]/g, "")}.xlsx`;
      document.body.appendChild(link);
      link.click();
      link.remove();
      URL.revokeObjectURL(url);
      rememberAdminToken(token);
    } finally {
      exportButton.disabled = false;
      exportButton.textContent = "导出 Excel";
    }
  }

  function closeExportDialog() {
    exportDialog.close();
  }

  async function submitExport(event) {
    event.preventDefault();
    if (!exportForm.reportValidity()) return;
    const token = exportAdminToken.value.trim();
    exportError.hidden = true;
    confirmExport.disabled = true;
    confirmExport.textContent = "正在导出";
    try {
      await downloadNodeExport(token);
      closeExportDialog();
    } catch (error) {
      exportError.textContent = error.message;
      exportError.hidden = false;
    } finally {
      confirmExport.disabled = false;
      confirmExport.textContent = "下载 Excel";
    }
  }

  function route() {
    clearInterval(refreshTimer);
    const match = location.hash.match(/^#node\/([0-9a-f-]+)$/i);
    if (match) {
      loadDetail(match[1]);
      refreshTimer = setInterval(() => loadDetail(match[1]), 60000);
    } else {
      historyRequestSequence += 1;
      loadNodes(false);
      refreshTimer = setInterval(() => loadNodes(true), 30000);
    }
  }

  refreshButton.addEventListener("click", () => {
    const match = location.hash.match(/^#node\/([0-9a-f-]+)$/i);
    if (match) loadDetail(match[1]); else loadNodes(false);
  });
  addNodeButton.addEventListener("click", () => {
    resetAddNodeDialog();
    document.getElementById("admin-token").value = currentAdminToken();
    addNodeDialog.showModal();
    document.getElementById("admin-token").focus();
  });
  exportButton.addEventListener("click", async () => {
    const token = currentAdminToken();
    if (!token) {
      exportAdminToken.value = "";
      exportError.hidden = true;
      exportError.textContent = "";
      exportDialog.showModal();
      exportAdminToken.focus();
      return;
    }
    try {
      await downloadNodeExport(token);
    } catch (error) {
      exportError.textContent = error.message;
      exportError.hidden = false;
      exportDialog.showModal();
      exportAdminToken.value = "";
      exportAdminToken.focus();
    }
  });
  document.getElementById("close-export-dialog").addEventListener("click", closeExportDialog);
  exportDialog.querySelector("[data-close-export]").addEventListener("click", closeExportDialog);
  exportDialog.addEventListener("close", () => {
    exportAdminToken.value = "";
    exportError.hidden = true;
    exportError.textContent = "";
  });
  exportForm.addEventListener("submit", submitExport);
  document.getElementById("close-node-dialog").addEventListener("click", closeAddNodeDialog);
  addNodeDialog.querySelectorAll("[data-close-dialog]").forEach((button) => button.addEventListener("click", closeAddNodeDialog));
  addNodeDialog.addEventListener("close", resetAddNodeDialog);
  addNodeForm.addEventListener("submit", registerNode);
  copyInstallCommand.addEventListener("click", copyCommand);
  document.getElementById("close-agent-update-dialog").addEventListener("click", closeAgentUpdateDialog);
  agentUpdateDialog.querySelector("[data-close-agent-update]").addEventListener("click", closeAgentUpdateDialog);
  agentUpdateDialog.addEventListener("close", () => {
    agentUpdateContext.textContent = "";
    agentUpdateCommand.textContent = "";
    copyAgentUpdateCommand.textContent = "复制命令";
  });
  copyAgentUpdateCommand.addEventListener("click", async () => {
    await copyText(agentUpdateCommand.textContent);
    copyAgentUpdateCommand.textContent = "已复制";
  });
  document.getElementById("close-network-preference-dialog").addEventListener("click", closeNetworkPreferenceDialog);
  networkPreferenceDialog.querySelector("[data-close-network-preference]").addEventListener("click", closeNetworkPreferenceDialog);
  networkPreferenceDialog.addEventListener("close", () => {
    pendingNetworkPreference = null;
    networkPreferenceToken.value = "";
    networkPreferenceError.hidden = true;
    networkPreferenceError.textContent = "";
  });
  networkPreferenceForm.addEventListener("submit", submitNetworkPreference);
  document.getElementById("close-tag-dialog").addEventListener("click", closeTagDialog);
  tagDialog.querySelector("[data-close-tag-dialog]").addEventListener("click", closeTagDialog);
  tagDialog.addEventListener("close", () => {
    pendingTagNodeID = null;
    tagInputs.forEach((input) => { input.value = ""; });
    tagAdminToken.value = "";
    tagError.hidden = true;
    tagError.textContent = "";
  });
  tagForm.addEventListener("submit", submitTags);
  document.getElementById("close-delete-node-dialog").addEventListener("click", closeDeleteNodeDialog);
  deleteNodeDialog.querySelector("[data-close-delete-node]").addEventListener("click", closeDeleteNodeDialog);
  deleteNodeDialog.addEventListener("close", () => {
    pendingDeleteNodeID = null;
    deleteNodeContext.textContent = "";
    deleteNodeAdminToken.value = "";
    deleteNodeError.hidden = true;
    deleteNodeError.textContent = "";
  });
  deleteNodeForm.addEventListener("submit", submitDeleteNode);
  window.addEventListener("hashchange", route);
  window.addEventListener("resize", () => {
    if (!currentDetail) return;
    if (resizeFrame) cancelAnimationFrame(resizeFrame);
    resizeFrame = requestAnimationFrame(() => renderCharts(currentHistory));
  });
  window.matchMedia("(prefers-color-scheme: dark)").addEventListener("change", () => {
    if (currentDetail) renderCharts(currentHistory);
  });
  route();
})();
