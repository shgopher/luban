#!/usr/bin/env python3
"""解析 Spark event log：按 job 描述列出 stage 数、shuffle 字节/记录数与单 task 分布。

用法：python3 scripts/event_jobs.py events/app-20261217...
"""
import collections
import json
import sys


def load(path):
    jobs, stages, tasks = {}, {}, collections.defaultdict(list)
    for line in open(path, encoding="utf-8"):
        e = json.loads(line)
        ev = e.get("Event")
        if ev == "SparkListenerJobStart":
            props = e.get("Properties") or {}
            desc = props.get("spark.job.description") or props.get("callSite.short") or ""
            jobs[e["Job ID"]] = {"desc": desc, "stages": e.get("Stage IDs", [])}
        elif ev == "SparkListenerStageCompleted":
            si = e["Stage Info"]
            stages[si["Stage ID"]] = si
        elif ev == "SparkListenerTaskEnd":
            tm = e.get("Task Metrics") or {}
            w = tm.get("Shuffle Write Metrics") or {}
            r = tm.get("Shuffle Read Metrics") or {}
            inp = tm.get("Input Metrics") or {}
            tasks[e["Stage ID"]].append({
                "input_bytes": inp.get("Bytes Read", 0),
                "write_bytes": w.get("Shuffle Bytes Written", 0),
                "write_recs": w.get("Shuffle Records Written", 0),
                "read_bytes": r.get("Remote Bytes Read", 0) + r.get("Local Bytes Read", 0),
                "read_recs": r.get("Total Records Read", 0),
                "run_ms": tm.get("Executor Run Time", 0) / 1000.0,
            })
    return jobs, stages, tasks


def main():
    jobs, stages, tasks = load(sys.argv[1])
    for jid in sorted(jobs):
        j = jobs[jid]
        print("JOB %d desc=%s stages=%d" % (jid, j["desc"], len(j["stages"])))
        for sid in sorted(j["stages"]):
            ts = tasks.get(sid, [])
            si = stages.get(sid, {})
            print("  STAGE %d name=%s tasks=%d input=%dB shuffleWrite=%dB/%drec shuffleRead=%dB/%drec "
                  "taskRunMs=%s readBytesPerTask=%s" % (
                      sid, si.get("Stage Name", "?"), len(ts),
                      sum(t["input_bytes"] for t in ts),
                      sum(t["write_bytes"] for t in ts), sum(t["write_recs"] for t in ts),
                      sum(t["read_bytes"] for t in ts), sum(t["read_recs"] for t in ts),
                      [round(t["run_ms"]) for t in ts],
                      [t["read_bytes"] for t in ts]))


if __name__ == "__main__":
    main()
