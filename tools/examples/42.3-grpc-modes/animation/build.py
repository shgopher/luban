#!/usr/bin/env python3
"""42.3 gRPC 的逐步动画 + 静态关键帧生成器（无第三方依赖）。

同源数据：与 toy/main.go（窗口算术）和 main.go / raw.txt（四种模式输出）逐项对齐。
运行：  python3 build.py
产出：  frames.json / index.html / keyframe-window.svg(.png) / keyframe-bidi.svg(.png)
"""
import json
import subprocess
from pathlib import Path

HERE = Path(__file__).resolve().parent
PRODUCE, CONSUME, WINDOW = 10, 3, 100

# ---------- 数据 1：窗口在途字节（与 toy/main.go 同一组常数） ----------
window_frames = []
inflight = 0
produced_total = consumed_total = 0
for t in range(1, 16):  # 前 15 次；第 14 次起进稳态
    before = inflight
    send = min(PRODUCE, WINDOW - inflight)
    after_send = inflight + send
    consume = min(CONSUME, after_send)
    inflight = after_send - consume
    produced_total += send
    consumed_total += consume
    note = ""
    if t == 13:
        note = "第 13 次后在途 91"
    elif t == 14:
        note = "窗口只剩 9 个名额：send=min(10,100-91)=9"
    elif t >= 15:
        note = "稳态：每次发 3、收 3，在途稳在 97"
    window_frames.append({
        "t": t, "before": before, "send": send, "after_send": after_send,
        "consume": consume, "inflight": inflight,
        "produced": produced_total, "consumed": consumed_total, "note": note,
    })
window_summary = {
    "produced": 15097, "consumed": 15000, "max_inflight": 97,
    "uncontrolled_inflight": 35000, "drain_seconds": 16.7,
    "formula": "15097 = 13 × 10 + 9 + 4986 × 3",
}

# ---------- 数据 2：四种模式时序（与 raw.txt 输出同源） ----------
def arrow(src, dst, label, kind="msg"):
    return {"src": src, "dst": dst, "label": label, "kind": kind}

modes = {
    "unary": {
        "title": "一元 Unary：Ping(7)",
        "legend": "一问一答；没有需要主动关闭的发送方向",
        "frames": [
            arrow("C", "S", "请求 Ping(seq=7)"),
            arrow("S", "C", "响应 pong seq=7"),
            {"src": "-", "dst": "-", "label": "调用结束（无 EOF）", "kind": "end"},
        ],
    },
    "server": {
        "title": "服务端流 Server streaming：Download(5)",
        "legend": "服务端连发 5 条 Chunk，再关自己那一侧",
        "frames": [arrow("C", "S", "请求 Download(5)")]
        + [arrow("S", "C", f"Chunk seq={i}") for i in range(5)]
        + [arrow("S", "C", "EOF（发送方向关闭）", "eof")],
    },
    "client": {
        "title": "客户端流 Client streaming：Upload(5)",
        "legend": "客户端发完 5 条后 CloseSend（半关闭：只关发送方向），服务端才回汇总",
        "frames": [arrow("C", "S", f"Chunk seq={i}") for i in range(5)]
        + [arrow("C", "S", "CloseSend（半关闭，仍在听）", "eof")]
        + [arrow("S", "C", "汇总 count=5 bytes=25")],
    },
    "bidi": {
        "title": "双向流 Bidirectional：Chat(5)",
        "legend": "双方独立收发；各自 CloseSend，各自读 EOF 才收尾",
        "frames": [
            step
            for i, s in enumerate(["a", "b", "c", "d", "e"], start=1)
            for step in (arrow("C", "S", f"消息 {s}"), arrow("S", "C", f"echo#{i}:{s}"))
        ] + [
            arrow("C", "S", "CloseSend（客户端只关自己这一侧）", "eof"),
            arrow("S", "C", "EOF（服务端也关了自己那一侧）", "eof"),
        ],
    },
}

frames = {"window": window_frames, "windowSummary": window_summary, "modes": modes}
(HERE / "frames.json").write_text(json.dumps(frames, ensure_ascii=False, indent=2), encoding="utf-8")

# ---------- HTML（自包含，file:// 可直接打开） ----------
html = r"""<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>42.3 gRPC：四种模式 / 流控 单步动画</title>
<style>
  :root { --ink:#1b1f24; --muted:#5b6570; --line:#d8dee5; --bg:#f7f9fb;
          --send:#1d6fc4; --recv:#0f8a62; --halt:#b23a34; --panel:#fff; }
  * { box-sizing:border-box }
  body { margin:0; background:var(--bg); color:var(--ink);
         font:15px/1.6 -apple-system,BlinkMacSystemFont,"Segoe UI","Noto Sans CJK SC",sans-serif }
  header { background:#12233a; color:#fff; padding:14px 20px }
  header h1 { font-size:18px; margin:0 0 4px }
  header p { margin:0; font-size:13px; color:#cfe0f5 }
  .wrap { max-width:1040px; margin:18px auto; padding:0 16px }
  .tabs button { border:1px solid var(--line); background:#fff; padding:8px 14px;
                 border-radius:8px; cursor:pointer; margin-right:8px; font-size:14px }
  .tabs button[aria-selected="true"] { background:#12233a; color:#fff; border-color:#12233a }
  .panel { background:var(--panel); border:1px solid var(--line); border-radius:12px;
           padding:18px; margin-top:14px; box-shadow:0 2px 10px #00000008 }
  .hidden { display:none }
  h2 { font-size:17px; margin:0 0 6px }
  .inputs, .legend { color:var(--muted); font-size:13px; margin:0 0 12px }
  .stage { border:1px dashed var(--line); border-radius:10px; padding:18px; min-height:150px;
           display:flex; align-items:center; justify-content:center; flex-direction:column }
  .lanes { display:flex; align-items:center; justify-content:space-between; width:100%; gap:12px }
  .lane { width:180px; text-align:center; border:1px solid var(--line); border-radius:10px;
          padding:14px 8px; font-weight:600; background:#fbfcfe }
  .lane.on { border-color:var(--send); background:#eaf3fd; color:var(--send) }
  .arrow { flex:1; text-align:center; min-width:220px; font-weight:600; color:var(--send) }
  .arrow .bar { height:4px; background:var(--send); border-radius:2px; position:relative; margin:8px 0 }
  .arrow .bar::after { content:"▲"; position:absolute; right:-6px; top:-11px; color:var(--send) }
  .arrow.rev { color:var(--recv) }
  .arrow.rev .bar { background:var(--recv) }
  .arrow.rev .bar::after { right:auto; left:-6px; transform:scaleX(-1); color:var(--recv) }
  .arrow.eof { color:var(--halt) }
  .arrow.eof .bar { background:var(--halt) }
  .arrow.eof .bar::after { color:var(--halt) }
  .caption { margin-top:14px; font-size:15px; min-height:46px }
  .caption b { color:var(--send) }
  .caption .eof { color:var(--halt) }
  .counters { display:flex; gap:18px; flex-wrap:wrap; margin:12px 0; font-variant-numeric:tabular-nums }
  .counters div { background:#f3f6fa; border-radius:8px; padding:8px 12px }
  .counters span { color:var(--muted); font-size:12px; display:block }
  .barwrap { background:#e8edf3; height:26px; border-radius:6px; overflow:hidden; position:relative }
  .barfill { height:100%; background:linear-gradient(90deg,#1d6fc4,#5aa3e8); transition:width .25s }
  .barlabel { position:absolute; inset:0; display:flex; align-items:center; justify-content:center;
              font-size:12px; color:#10263f; font-weight:600 }
  table { border-collapse:collapse; width:100%; margin-top:14px; font-size:13px }
  th,td { border:1px solid var(--line); padding:5px 8px; text-align:center }
  th { background:#f0f4f8 }
  tr.active td { background:#eaf3fd; font-weight:700 }
  .controls { display:flex; gap:8px; align-items:center; flex-wrap:wrap; margin:14px 0 }
  .controls button { border:1px solid var(--line); background:#fff; padding:7px 12px;
                     border-radius:8px; cursor:pointer }
  .controls label { font-size:13px; color:var(--muted) }
  .stepno { font-variant-numeric:tabular-nums; color:var(--muted); font-size:13px }
  .note { font-size:12px; color:var(--muted); margin-top:8px }
  code { background:#eef2f7; padding:1px 4px; border-radius:4px }
</style>
</head>
<body>
<header>
  <h1>42.3 gRPC：四种模式 / 流控 单步动画</h1>
  <p>按键：← 上一步 · → 下一步 · 空格 播放/暂停 · R 重置 ｜ 与正文手算表、raw.txt / toy.txt 同源</p>
</header>
<div class="wrap">
  <div class="tabs" role="tablist">
    <button id="tab-modes" role="tab" aria-selected="true">一、四种模式时序</button>
    <button id="tab-window" role="tab" aria-selected="false">二、窗口与在途字节</button>
  </div>

  <section class="panel" id="panel-modes">
    <h2 id="mode-title"></h2>
    <p class="inputs" id="mode-legend"></p>
    <div class="stage">
      <div class="lanes">
        <div class="lane" id="lane-c">客户端 C</div>
        <div class="arrow" id="arrow">
          <div id="arrow-label"></div><div class="bar"></div>
          <div class="stepno" id="mode-step"></div>
        </div>
        <div class="lane" id="lane-s">服务端 S</div>
      </div>
    </div>
    <div class="caption" id="mode-caption"></div>
    <p class="note">第一帧就有标题、图例和输入；红色为关闭方向（半关闭 / EOF），不是错误。</p>
  </section>

  <section class="panel hidden" id="panel-window">
    <h2>窗口 100：每毫秒生产 10 条、消费 3 条，走 15 步</h2>
    <p class="inputs">输入：producePerTick=10，consumePerTick=3，window=100。在途上限 = 窗口 + 一条消息。</p>
    <div class="stage">
      <div style="width:100%">
        <div class="counters">
          <div><span>第几次</span><b id="w-t"></b></div>
          <div><span>可发 = min(10, 100-在途)</span><b id="w-send"></b></div>
          <div><span>发后在途</span><b id="w-after"></b></div>
          <div><span>消费 = min(3, 发后在途)</span><b id="w-consume"></b></div>
          <div><span>消费后在途</span><b id="w-inflight"></b></div>
        </div>
        <div class="barwrap"><div class="barfill" id="w-bar"></div>
          <div class="barlabel" id="w-barlabel"></div></div>
        <div class="caption" id="w-caption"></div>
      </div>
    </div>
    <table id="w-table">
      <thead><tr><th>次数</th><th>发前在途</th><th>send</th><th>发后</th><th>consume</th><th>发后在途</th><th>累计发送</th></tr></thead>
      <tbody></tbody>
    </table>
    <p class="note" id="w-summary"></p>
    <p class="note">静态兜底：<code>keyframe-window.svg</code> / <code>keyframe-window.png</code>（第 14 步）；时序兜底见 <code>keyframe-bidi.svg</code>。</p>
  </section>

  <div class="controls">
    <button id="prev">← 上一步</button>
    <button id="next">下一步 →</button>
    <button id="play">播放 / 暂停</button>
    <button id="reset">重置 R</button>
    <label>速度 <select id="speed"><option value="1200">0.5×</option><option value="600" selected>1×</option><option value="250">2×</option></select></label>
    <span class="stepno" id="global-step"></span>
  </div>
</div>
<script>
const DATA = __DATA__;
const MODE_KEYS = ["unary", "server", "client", "bidi"];
let tab = "modes", modeIdx = 0, stepIdx = 0, timer = null;

const $ = id => document.getElementById(id);
function maxSteps() {
  if (tab === "modes") return DATA.modes[MODE_KEYS[modeIdx]].frames.length;
  return DATA.window.length;
}
function render() {
  $("global-step").textContent = (tab === "modes"
    ? `模式 ${modeIdx + 1}/${MODE_KEYS.length} · 帧 ${stepIdx + 1}/${maxSteps()}`
    : `帧 ${stepIdx + 1}/${maxSteps()}`);
  if (tab === "modes") renderMode(); else renderWindow();
}
function renderMode() {
  const key = MODE_KEYS[modeIdx], m = DATA.modes[key], f = m.frames[stepIdx];
  $("mode-title").textContent = m.title;
  $("mode-legend").textContent = `图例：${m.legend}`;
  $("mode-step").textContent = `第 ${stepIdx + 1} / ${m.frames.length} 帧`;
  $("lane-c").classList.toggle("on", f.src === "C");
  $("lane-s").classList.toggle("on", f.src === "S");
  const a = $("arrow");
  a.className = "arrow" + (f.dst === "C" ? " rev" : "") + (f.kind === "eof" || f.kind === "end" ? " eof" : "");
  $("arrow-label").textContent = f.src === "-" ? f.label : `${f.src === "C" ? "客户端" : "服务端"} → ${f.dst === "C" ? "客户端" : "服务端"}：${f.label}`;
  $("mode-caption").innerHTML = `${f.kind === "eof"
    ? `<span class="eof">关闭方向</span>：` : `<b>本帧：</b>`}${f.label}`;
}
function renderWindow() {
  const f = DATA.window[stepIdx];
  $("w-t").textContent = f.t;
  $("w-send").textContent = f.send;
  $("w-after").textContent = f.after_send;
  $("w-consume").textContent = f.consume;
  $("w-inflight").textContent = f.inflight;
  $("w-bar").style.width = Math.min(100, f.inflight / DATA.windowSummary.max_inflight * 100) + "%";
  $("w-barlabel").textContent = `发后在途 ${f.inflight} / 100（窗口）`;
  $("w-caption").innerHTML = `<b>第 ${f.t} 次：</b>${f.before} + ${f.send} = ${f.after_send}，`
    + `再消费 ${f.consume} → 在途 <b>${f.inflight}</b>`
    + (f.note ? `。${f.note}` : "");
  const rows = $("w-table").querySelector("tbody");
  rows.innerHTML = DATA.window.map((r, i) =>
    `<tr class="${i === stepIdx ? "active" : ""}"><td>${r.t}</td><td>${r.before}</td><td>${r.send}</td>`
    + `<td>${r.after_send}</td><td>${r.consume}</td><td>${r.inflight}</td><td>${r.produced}</td></tr>`).join("");
  const s = DATA.windowSummary;
  $("w-summary").textContent = `5000 次结果：累计发送 ${s.produced}，消费 ${s.consumed}，最大在途 ${s.max_inflight}；`
    + `${s.formula}。不流控则 5 秒积压 ${s.uncontrolled_inflight} 条，推完 50000 条要 ${s.drain_seconds} 秒。`;
}
function goto(n) {
  if (n < 0 || n >= maxSteps()) return;
  stepIdx = n; render();
}
function next() {
  if (stepIdx + 1 < maxSteps()) goto(stepIdx + 1);
  else if (tab === "modes" && modeIdx + 1 < MODE_KEYS.length) { modeIdx++; stepIdx = 0; render(); }
  else stop();
}
function stop() { if (timer) clearInterval(timer); timer = null; $("play").textContent = "播放 / 暂停"; }
function play() {
  if (timer) { stop(); return; }
  $("play").textContent = "暂停";
  timer = setInterval(next, Number($("speed").value));
}
function selectTab(t) {
  stop(); tab = t; stepIdx = 0;
  $("panel-modes").classList.toggle("hidden", t !== "modes");
  $("panel-window").classList.toggle("hidden", t !== "window");
  $("tab-modes").setAttribute("aria-selected", String(t === "modes"));
  $("tab-window").setAttribute("aria-selected", String(t === "window"));
  render();
}
$("tab-modes").onclick = () => selectTab("modes");
$("tab-window").onclick = () => selectTab("window");
$("prev").onclick = () => goto(stepIdx - 1);
$("next").onclick = next;
$("play").onclick = play;
$("reset").onclick = () => { stop(); modeIdx = 0; stepIdx = 0; render(); };
$("speed").onchange = () => { if (timer) { stop(); play(); } };
document.addEventListener("keydown", e => {
  if (e.key === "ArrowRight") { e.preventDefault(); next(); }
  else if (e.key === "ArrowLeft") { e.preventDefault(); goto(stepIdx - 1); }
  else if (e.key === " ") { e.preventDefault(); play(); }
  else if (e.key.toLowerCase() === "r") { $("reset").click(); }
});
render();
</script>
</body>
</html>
""".replace("__DATA__", json.dumps(frames, ensure_ascii=False))

(HERE / "index.html").write_text(html, encoding="utf-8")

# ---------- 静态关键帧（SVG，静态兜底；rsvg-convert 转 PNG） ----------
def svg_window():
    f = window_frames[13]  # 第 14 次：send=9，在途=97
    rows = "".join(
        f'<tr class="{"hi" if i == 13 else ""}"><td>{r["t"]}</td><td>{r["send"]}</td><td>{r["inflight"]}</td></tr>'
        for i, r in enumerate(window_frames))
    return f'''<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 680 470" width="680" height="470">
<style>text{{font-family:-apple-system,"Noto Sans CJK SC",sans-serif;fill:#1b1f24;font-size:13px}}
.hi{{font-weight:700;fill:#1d6fc4}}.small{{font-size:11px;fill:#5b6570}}</style>
<rect width="680" height="470" fill="#fff"/>
<text x="20" y="30" style="font-size:17px;font-weight:700">窗口 100：第 14 次关键帧（在途稳在 97）</text>
<text x="20" y="52" class="small">输入：每毫秒生产 10、消费 3；与 toy.txt 第 14 次输出同源</text>
<rect x="20" y="72" width="180" height="90" rx="10" fill="#eaf3fd" stroke="#1d6fc4"/>
<text x="36" y="100">生产者</text><text x="36" y="124" style="font-size:22px">想发 10</text>
<text x="36" y="148" class="small">窗口满 → 只能发 9</text>
<rect x="250" y="72" width="180" height="90" rx="10" fill="#f3f6fa" stroke="#d8dee5"/>
<text x="266" y="100">在途窗口</text><text x="266" y="124" style="font-size:22px">91 → 100 → 97</text>
<text x="266" y="148" class="small">发后 100，消费 3</text>
<rect x="480" y="72" width="180" height="90" rx="10" fill="#eaf7f2" stroke="#0f8a62"/>
<text x="496" y="100">消费者</text><text x="496" y="124" style="font-size:22px">消费 3</text>
<text x="496" y="148" class="small">每毫秒处理 3 条</text>
<rect x="20" y="190" width="640" height="24" rx="6" fill="#e8edf3"/>
<rect x="20" y="190" width="{(f["inflight"]/100)*640:.1f}" height="24" rx="6" fill="#1d6fc4"/>
<text x="290" y="207" style="fill:#fff;font-size:12px">在途 {f["inflight"]} / 窗口 100</text>
<text x="20" y="240" style="font-weight:700">手算表（与动画逐帧一致）</text>
<text x="20" y="258" class="small">次数</text><text x="90" y="258" class="small">send</text><text x="160" y="258" class="small">消费后在途</text>
{''.join(f'<text x="20" y="{275+i*12}" class="{ "hi" if i==13 else "small"}">{r["t"]}</text><text x="90" y="{275+i*12}" class="{ "hi" if i==13 else "small"}">{r["send"]}</text><text x="160" y="{275+i*12}" class="{ "hi" if i==13 else "small"}">{r["inflight"]}</text>' for i,r in enumerate(window_frames))}
<text x="300" y="290">15097 = 13 × 10 + 9 + 4986 × 3</text>
<text x="300" y="312" class="small">推完 50000 条要 16.7 秒</text>
<text x="300" y="330" class="small">不流控 5 秒积压 35000 条</text>
</svg>'''

def svg_bidi():
    frames = modes["bidi"]["frames"]
    i = len(frames) - 2  # 客户端 CloseSend 关键帧
    f = frames[i]
    return f'''<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 680 260" width="680" height="260">
<style>text{{font-family:-apple-system,"Noto Sans CJK SC",sans-serif;fill:#1b1f24;font-size:14px}}
.small{{font-size:12px;fill:#5b6570}}</style>
<rect width="680" height="260" fill="#fff"/>
<text x="20" y="28" style="font-size:17px;font-weight:700">双向流关键帧：客户端 CloseSend（半关闭）</text>
<text x="20" y="50" class="small">红色箭头 = 关闭发送方向；不是错误，也不关接收方向</text>
<rect x="30" y="80" width="150" height="60" rx="10" fill="#eaf3fd" stroke="#1d6fc4"/>
<text x="60" y="116">客户端 C</text>
<rect x="500" y="80" width="150" height="60" rx="10" fill="#f3f6fa" stroke="#d8dee5"/>
<text x="530" y="116">服务端 S</text>
<line x1="180" y1="110" x2="500" y2="110" stroke="#b23a34" stroke-width="3"/>
<polygon points="500,110 488,104 488,116" fill="#b23a34"/>
<text x="250" y="100" style="fill:#b23a34">CloseSend：我这边说完了</text>
<text x="250" y="140" class="small">仍在听：下一步服务端回 EOF</text>
<text x="20" y="190" class="small">此前收发：a→echo#1:a，b→echo#2:b，c→echo#3:c，d→echo#4:d，e→echo#5:e</text>
<text x="20" y="216" class="small">关键判据：半关闭只关发送方向；服务端读完 io.EOF 才收尾</text>
<text x="20" y="240" class="small">与 raw.txt 双向流那行同源；动画用 5 条，拦截器小节的 3 条是另一次调用</text>
</svg>'''

for name, svg in (("keyframe-window", svg_window()), ("keyframe-bidi", svg_bidi())):
    (HERE / f"{name}.svg").write_text(svg, encoding="utf-8")
    subprocess.run(["rsvg-convert", "-o", str(HERE / f"{name}.png"), str(HERE / f"{name}.svg")], check=True)

print("生成完成：frames.json index.html keyframe-window.svg/.png keyframe-bidi.svg/.png")
