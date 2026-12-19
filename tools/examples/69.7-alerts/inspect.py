#!/usr/bin/env python3
"""69.7 告警示例的检查助手：抓取 Prometheus / Alertmanager / 服务的 JSON 并打印关键字段。"""
import json
import sys
import urllib.request

PROM = "http://127.0.0.1:19090"
AM = "http://127.0.0.1:19093"
SVC = "http://127.0.0.1:16972"
ADMIN = "http://127.0.0.1:16971"


def get(url):
    with urllib.request.urlopen(url, timeout=5) as r:
        return json.loads(r.read().decode())


def show_prom():
    data = get(PROM + "/api/v1/alerts")["data"]["alerts"]
    print(f"Prometheus 活跃告警 {len(data)} 条")
    for a in sorted(data, key=lambda x: (x["labels"].get("alertname", ""), x["labels"].get("device", x["labels"].get("gateway", "")))):
        lb = a["labels"]
        target = lb.get("device") or lb.get("gateway") or "-"
        print(f"  {lb.get('alertname'):<12} target={target:<6} state={a['state']:<8} value={a.get('value', '-')}")


def show_am():
    alerts = get(AM + "/api/v2/alerts")
    print(f"Alertmanager 当前告警 {len(alerts)} 条")
    for a in sorted(alerts, key=lambda x: (x["labels"].get("alertname", ""), x["labels"].get("device", x["labels"].get("gateway", "")))):
        lb = a["labels"]
        target = lb.get("device") or lb.get("gateway") or "-"
        print(
            f"  {lb.get('alertname'):<12} target={target:<6} state={a['status']['state']:<8} "
            f"inhibitedBy={a.get('status', {}).get('inhibitedBy', [])} silencedBy={a.get('status', {}).get('silencedBy', [])}"
        )


def show_incidents():
    items = get(SVC + "/incidents") or []
    print(f"事件台账 {len(items)} 条")
    for it in items:
        extra = []
        if it.get("ack_by"):
            extra.append("ack=" + it["ack_by"])
        if it.get("postmortem"):
            extra.append("复盘=" + it["postmortem"])
        print(f"  {it['id']} {it['key']:<20} state={it['state']:<8} 通知={it['notify_count']} {' '.join(extra)}")


def show_notifs():
    items = get(SVC + "/notifications") or []
    print(f"webhook 收到通知 {len(items)} 条")
    for n in items:
        print(f"  {n['at']} status={n['status']:<8} alerts={n['count']} group={n['group'][:60]}")


def show_counts():
    inc = get(SVC + "/incidents")
    nf = get(SVC + "/notifications")
    inc = inc or []
    nf = nf or []
    print(f"台账 {len(inc)} 条 / 通知 {len(nf)} 条")


if __name__ == "__main__":
    cmd = sys.argv[1]
    {"prom": show_prom, "am": show_am, "inc": show_incidents, "notif": show_notifs, "counts": show_counts}[cmd]()