(() => {
  "use strict";

  function resourceName(alert) {
    return alert.details?.resource_name || alert.resource_key;
  }

  function alertValue(alert) {
    const details = alert.details || {};
    switch (alert.category) {
      case "offline":
        return "超过 3 分钟未上报";
      case "filesystem":
        return Number.isFinite(Number(details.used_percent)) ? `${Number(details.used_percent).toFixed(1)}% 已用` : "容量不足";
      case "load":
        return Number.isFinite(Number(details.normalized_load)) ? `${Number(details.normalized_load).toFixed(2)} / 线程` : "负载过高";
      case "smart": {
        const reasons = Array.isArray(details.risk_reasons) ? details.risk_reasons.join("、") : "";
        return reasons || details.smart_status || "SMART 异常";
      }
      case "raid":
        return details.state || "RAID 异常";
      case "temperature":
        return Number.isFinite(Number(details.temperature_celsius)) ? `${Number(details.temperature_celsius).toFixed(1)} °C` : "温度过高";
      default:
        return alert.title;
    }
  }

  function formatDuration(seconds) {
    let remaining = Math.max(0, Number(seconds) || 0);
    const days = Math.floor(remaining / 86400);
    remaining %= 86400;
    const hours = Math.floor(remaining / 3600);
    remaining %= 3600;
    const minutes = Math.floor(remaining / 60);
    if (days > 0) return `${days} 天 ${hours} 小时`;
    if (hours > 0) return `${hours} 小时 ${minutes} 分钟`;
    return `${minutes} 分钟`;
  }

  window.ServerStatusAlerts = { resourceName, alertValue, formatDuration };
})();
