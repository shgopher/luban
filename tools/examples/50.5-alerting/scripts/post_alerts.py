#!/usr/bin/env python3
"""50.5 告警实验：往 Alertmanager 的 /api/v2/alerts 灌一组告警。

为什么要灌而不是全用规则生成：分组和抑制是 Alertmanager 的行为，
和告警从哪来无关。用 API 灌入能精确控制「一次故障的下游扇出」，
又不必真的把 12 个服务全部跑起来；正文会写明这是模拟的下游告警。

用法：python3 post_alerts.py --am http://127.0.0.1:9094 --run c1 [--n 17]
"""
import argparse
import json
import urllib.request
import datetime


def alert(name, severity, cluster, service, run, extra=None, summary=""):
    labels = {
        "alertname": name,
        "severity": severity,
        "cluster": cluster,
        "service": service,
        "run": run,
    }
    if extra:
        labels.update(extra)
    now = datetime.datetime.now(datetime.timezone.utc).isoformat().replace("+00:00", "Z")
    return {
        "labels": labels,
        "annotations": {"summary": summary or name},
        "startsAt": now,
    }


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--am", default="http://127.0.0.1:9094")
    ap.add_argument("--run", required=True)
    args = ap.parse_args()
    run = args.run

    alerts = [
        # 根因：数据库整体不可用（P1）
        alert("DatabaseDown", "P1", "prod-a", "database", run,
              summary="prod-a 数据库主库不可用"),
    ]

    # 6 个下游服务 × 2 种症状 = 12 条 P2，依赖同一个数据库
    downstream = ["order-api", "cart-api", "checkout-api", "pay-api", "search-api", "coupon-api"]
    for svc in downstream:
        alerts.append(alert("DbConnectionTimeout", "P2", "prod-a", svc, run,
                            extra={"depends_on": "database"},
                            summary=f"{svc} 连接数据库超时"))
        alerts.append(alert("DbPoolExhausted", "P2", "prod-a", svc, run,
                            extra={"depends_on": "database"},
                            summary=f"{svc} 连接池耗尽"))

    # 3 台实例的同名症状告警（用于演示分组：同一故障，3 条变 1 条）
    for inst in ["a", "b", "c"]:
        alerts.append(alert("CheckoutErrorBudgetBurnFast", "P1", "prod-a", "checkout", run,
                            extra={"instance": inst},
                            summary=f"结算实例 {inst} 快速烧预算"))

    # 另一个机房里一条真实、独立的 P2（用于演示抑制的 equal 写错的后果）
    alerts.append(alert("SearchLatencyHigh", "P2", "prod-b", "search", run,
                        extra={"region": "prod-b"},
                        summary="prod-b 搜索 P99 超 SLO"))

    req = urllib.request.Request(
        args.am + "/api/v2/alerts",
        data=json.dumps(alerts).encode(),
        headers={"Content-Type": "application/json"},
        method="POST",
    )
    with urllib.request.urlopen(req) as resp:
        print(f"posted {len(alerts)} alerts to {args.am} (run={run}) -> {resp.status}")


if __name__ == "__main__":
    main()
