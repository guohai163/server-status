(() => {
  "use strict";

  const { resourceName, alertValue, formatDuration } = window.ServerStatusAlerts;
  const byID = (id) => document.getElementById(`dashboard-${id}`);
  const elements = {
    alerts: byID("alerts"),
    alertTotal: byID("alert-total"),
    cards: byID("cards"),
    content: byID("content"),
    environments: byID("environments"),
    filters: byID("filters"),
    refresh: byID("refresh"),
    status: byID("status"),
    tags: byID("tags"),
    updatedAt: byID("updated-at"),
  };
  const cards = [
    { key: "cpu", title: "CPU 使用率", group: "cpu" },
    { key: "memory", title: "内存使用率", group: "memory" },
    { key: "filesystem", title: "文件系统使用率", group: "filesystem" },
    { key: "network_tx", title: "主网卡发送", group: "network", divisor: 1e6, unit: " Mbps" },
    { key: "network_rx", title: "主网卡接收", group: "network", divisor: 1e6, unit: " Mbps" },
    { key: "disk_read", title: "磁盘读取", group: "disk", divisor: 1024 ** 2, unit: " MiB/s" },
    { key: "disk_write", title: "磁盘写入", group: "disk", divisor: 1024 ** 2, unit: " MiB/s" },
  ];
  const readings = new Intl.NumberFormat("zh-CN", { maximumFractionDigits: 2 });
  const dateTime = new Intl.DateTimeFormat("zh-CN", {
    timeZone: "Asia/Shanghai", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", second: "2-digit", hourCycle: "h23",
  });
  const refreshInterval = 60_000;
  let request;
  let successfulQuery;
  let lastSuccess = 0;
  let filterOptions;

  function escapeHTML(value) {
    return String(value ?? "").replace(/[&<>'"]/g, (character) => ({
      "&": "&amp;", "<": "&lt;", ">": "&gt;", "'": "&#39;", '"': "&quot;",
    })[character]);
  }

  function displayNode(node) {
    return node.display_name || node.hostname || node.primary_ip || "未命名节点";
  }

  function formatTime(value) {
    const date = new Date(value);
    return value && !Number.isNaN(date.getTime()) ? dateTime.format(date) : "";
  }

  function formatAmount(value, unit) {
    if (value > 0 && value < 0.01) return `<0.01${unit}`;
    return `${readings.format(value)}${unit}`;
  }

  function formatGiB(bytes) {
    return formatAmount(bytes / (1024 ** 3), " GiB");
  }

  function renderHTML(element, markup) {
    const focusedKey = element.contains(document.activeElement) ? document.activeElement.dataset.focus : undefined;
    element.innerHTML = markup;
    if (focusedKey !== undefined) {
      Array.from(element.querySelectorAll("[data-focus]")).find((item) => item.dataset.focus === focusedKey)?.focus({ preventScroll: true });
    }
  }

  function activeFilters() {
    const search = new URLSearchParams(location.search);
    const params = new URLSearchParams();
    for (const name of ["environment", "tag"]) {
      const value = search.get(name);
      if (value) params.set(name, value);
    }
    return params;
  }

  function renderFilterOptions(group, choices, selected, anyLabel) {
    const values = [...new Set(["", ...(choices || []), selected])];
    renderHTML(group, values.map((value) => `
      <button class="secondary-button" type="button" data-filter-value="${escapeHTML(value)}" data-focus="${escapeHTML(value)}" aria-pressed="${value === selected}">${escapeHTML(value || anyLabel)}</button>
    `).join(""));
  }

  function renderFilters(options, params) {
    renderFilterOptions(elements.environments, options?.environments, params.get("environment") || "", "全部环境");
    const tags = options?.tags || [];
    const tag = params.get("tag") || "";
    const matchingTag = tags.find((value) => value.toLowerCase() === tag.toLowerCase());
    renderFilterOptions(elements.tags, tags, matchingTag ?? tag, "全部标签");
    elements.filters.hidden = false;
  }

  function alertDetails(alert) {
    const details = alert.details || {};
    if (alert.category === "offline") {
      const lastSeen = formatTime(details.last_seen_at);
      return lastSeen ? `最后上报 ${lastSeen}` : alertValue(alert);
    }
    const parts = [resourceName(alert), alertValue(alert)];
    if (alert.category === "filesystem" && Number.isFinite(details.available_bytes)) {
      parts.push(`剩余 ${formatGiB(details.available_bytes)}`);
    }
    return parts.filter(Boolean).join(" · ");
  }

  function renderAlerts(alerts, total) {
    elements.alertTotal.textContent = `${readings.format(total)} 条未恢复`;
    if (!alerts.length) {
      elements.alerts.innerHTML = '<p class="dashboard-empty">当前范围没有未恢复的告警</p>';
      return;
    }
    renderHTML(elements.alerts, `<ul class="dashboard-alert-list" role="list">${alerts.map((alert) => {
      const severity = alert.severity === "critical" ? "critical" : "warning";
      const query = new URLSearchParams({ node_id: alert.node_id, category: alert.category });
      return `<li>
        <a class="dashboard-alert-link" href="/alerts?${escapeHTML(query)}" data-focus="${escapeHTML(alert.alert_id)}">
          <div class="dashboard-alert-severity">
            <span class="alert-severity ${severity}"><i aria-hidden="true"></i>${severity === "critical" ? "严重" : "警告"}</span>
            <small>持续 ${formatDuration(alert.duration_seconds)}</small>
          </div>
          <strong>${escapeHTML(displayNode(alert))} · ${escapeHTML(alert.title)}</strong>
          <small>${escapeHTML(alertDetails(alert))}</small>
        </a>
      </li>`;
    }).join("")}</ul>`);
  }

  function rankingContext(key, entry) {
    if (key === "memory" && entry.memory_total_bytes > 0 && Number.isFinite(entry.memory_used_bytes)) {
      return `${formatGiB(entry.memory_used_bytes)} / ${formatGiB(entry.memory_total_bytes)}`;
    }
    if (key === "filesystem") {
      const mount = entry.mount_point || "";
      return Number.isFinite(entry.available_bytes) ? `${mount} · 剩余 ${formatGiB(entry.available_bytes)}` : mount;
    }
    return "";
  }

  function renderCard(card, ranking, scale) {
    const { key, title, group, divisor = 1, unit = "%" } = card;
    const entries = ranking?.entries || [];
    const period = key === "filesystem" ? "最新样本 · 最满挂载点" : "近 5 分钟均值";
    const rows = entries.map((entry, index) => {
      const context = rankingContext(key, entry);
      const link = `/#node/${encodeURIComponent(entry.node_id)}`;
      return `<li class="dashboard-rank-row">
        <span class="dashboard-rank" aria-hidden="true">${index + 1}</span>
        <div>
          <a class="dashboard-node-link" href="${link}" data-focus="${key}-${escapeHTML(entry.node_id)}">${escapeHTML(displayNode(entry))}</a>
          ${context ? `<small class="dashboard-context">${escapeHTML(context)}</small>` : ""}
        </div>
        <span class="dashboard-value">${escapeHTML(formatAmount(entry.value / divisor, unit))}</span>
        <progress class="dashboard-meter" aria-hidden="true" value="${Number(entry.value) / divisor}" max="${scale}"></progress>
      </li>`;
    }).join("");
    return `<section class="dashboard-panel dashboard-card dashboard-${group}${card.unit ? " dashboard-rate-card" : ""}" aria-labelledby="dashboard-card-${key}">
      <h3 id="dashboard-card-${key}">${title}</h3>
      <p class="dashboard-card-subtitle">${period} · ${ranking?.sample_count || 0} 台有数据</p>
      ${entries.length ? `<ol class="dashboard-ranking-list" role="list">${rows}</ol>
      <div class="dashboard-scale" aria-hidden="true"><span>0</span><span>${formatAmount(scale, unit)}</span></div>` : '<p class="dashboard-empty">暂无有效样本</p>'}
    </section>`;
  }

  function rateScale(rankings, group) {
    const readings = cards.filter((card) => card.group === group)
      .flatMap((card) => (rankings[card.key]?.entries || []).map((entry) => entry.value / card.divisor));
    const peak = Math.max(0, ...readings);
    if (peak <= 0.01) return 0.01;
    const magnitude = 10 ** Math.floor(Math.log10(peak));
    return [1, 2, 5, 10].map((step) => step * magnitude).find((step) => step >= peak) || peak;
  }

  function renderDashboard(payload, params) {
    filterOptions = payload.filters;
    renderFilters(filterOptions, params);
    for (const key of ["monitored", "normal", "alerting", "offline"]) {
      byID(key).textContent = readings.format(payload.summary[key]);
    }
    renderAlerts(payload.alerts || [], payload.alert_total);
    const rankings = payload.rankings;
    const networkScale = rateScale(rankings, "network");
    const diskScale = rateScale(rankings, "disk");
    const limits = { network: networkScale, disk: diskScale };
    renderHTML(elements.cards, cards.map((card) => renderCard(card, rankings[card.key], limits[card.group] || 100)).join(""));
    const updateTime = formatTime(payload.generated_at);
    elements.updatedAt.textContent = updateTime ? `数据更新于 ${updateTime}（北京时间）` : "";
    elements.content.hidden = false;
  }

  function showStatus(message, error = false) {
    elements.status.textContent = message;
    elements.status.hidden = !message;
    elements.status.classList.toggle("is-error", error);
  }

  async function loadDashboard() {
    const params = activeFilters();
    const query = params.toString();
    request?.abort();
    const controller = new AbortController();
    request = controller;
    renderFilters(filterOptions, params);
    const showPrevious = query === successfulQuery;
    elements.content.hidden = !showPrevious;
    if (!showPrevious) {
      elements.updatedAt.textContent = "";
      showStatus("正在读取运维数据");
    }
    elements.refresh.setAttribute("aria-disabled", "true");
    elements.refresh.classList.add("dashboard-refreshing");
    const timeout = window.setTimeout(() => controller.abort(), 15_000);
    try {
      const response = await fetch(query ? `/api/v1/dashboard?${query}` : "/api/v1/dashboard", {
        cache: "no-store",
        headers: { Accept: "application/json" },
        signal: controller.signal,
      });
      if (!response.ok) throw new Error(String(response.status));
      const payload = await response.json();
      if (request !== controller) return;
      renderDashboard(payload, params);
      successfulQuery = query;
      lastSuccess = Date.now();
      showStatus("");
    } catch (_) {
      if (request !== controller) return;
      showStatus(showPrevious ? "刷新失败，正在显示上次成功读取的数据" : "运维数据读取失败，可点击「刷新数据」重试", true);
    } finally {
      window.clearTimeout(timeout);
      if (request === controller) {
        request = undefined;
        elements.refresh.removeAttribute("aria-disabled");
        elements.refresh.classList.remove("dashboard-refreshing");
      }
    }
  }

  function updateFilter(name, event) {
    const button = event.target.closest("[data-filter-value]");
    if (!button || button.getAttribute("aria-pressed") === "true") return;
    const params = activeFilters();
    const value = button.dataset.filterValue;
    if (value) params.set(name, value);
    else params.delete(name);
    const query = params.toString();
    history.pushState(null, "", query ? `/dashboard?${query}` : "/dashboard");
    loadDashboard();
  }

  elements.environments.addEventListener("click", (event) => updateFilter("environment", event));
  elements.tags.addEventListener("click", (event) => updateFilter("tag", event));
  elements.refresh.addEventListener("click", () => { if (!request) loadDashboard(); });
  window.addEventListener("popstate", loadDashboard);
  document.addEventListener("visibilitychange", () => {
    if (!document.hidden && !request && Date.now() - lastSuccess >= refreshInterval) loadDashboard();
  });
  window.setInterval(() => { if (!document.hidden && !request) loadDashboard(); }, refreshInterval);
  loadDashboard();
})();
