// 把 0.6-ideas.html 的每一个步骤导出成 PNG 帧，供 make_gifs.py 合成 GIF；
// 同时给每个 tab 导出一张 1200 宽的关键帧 PNG（静态兜底）。
// 用法：node capture.js [帧目录，默认 /tmp/0.6frames] [关键帧目录，默认 /tmp/0.6keyframes]
// 依赖本仓库 node_modules 里的 puppeteer + 系统安装的 Google Chrome。
const fs = require("fs");
const path = require("path");
const puppeteer = require("puppeteer");

const CHROME = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome";
const PAGE = "file://" + path.resolve(__dirname, "0.6-ideas.html");
const OUT = process.argv[2] || "/tmp/0.6frames";
const PNG_OUT = process.argv[3] || "/tmp/0.6keyframes";

// 每个 tab 的「信息最全」的那一帧：
// bloom 选「C 假阳性」被拆开讲的那一帧；reservoir 选最终池子 [e d g] 那一帧。
const KEYFRAME = { "bloom": 7, "reservoir": 6 };
const PNG_WIDTH = 1200;

(async () => {
  fs.mkdirSync(OUT, { recursive: true });
  fs.mkdirSync(PNG_OUT, { recursive: true });
  const browser = await puppeteer.launch({
    executablePath: CHROME,
    args: ["--no-sandbox", "--disable-gpu", "--font-render-hinting=none"],
  });
  const page = await browser.newPage();
  await page.setViewport({ width: 1280, height: 900, deviceScaleFactor: 1 });
  const errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
  page.on("console", (m) => {
    if (m.type() === "error") errors.push(m.text());
  });
  await page.goto(PAGE, { waitUntil: "load" });
  await page.evaluate(() => document.fonts && document.fonts.ready);

  const tabs = await page.evaluate(() => window.vizAPI.tabs);
  for (const t of tabs) {
    const n = await page.evaluate((i) => window.vizAPI.select(i), t.index);
    const dir = path.join(OUT, t.id);
    fs.mkdirSync(dir, { recursive: true });
    for (let k = 0; k < n; k++) {
      await page.evaluate((i) => window.vizAPI.goto(i), k);
      const data = await page.evaluate(() =>
        window.vizAPI.canvas().toDataURL("image/png")
      );
      fs.writeFileSync(
        path.join(dir, String(k).padStart(2, "0") + ".png"),
        Buffer.from(data.split(",")[1], "base64")
      );
    }

    // 关键帧：把 2 倍画布缩到 1200 宽，文字仍然清晰
    const key = KEYFRAME[t.id];
    if (key !== undefined) {
      await page.evaluate((i) => window.vizAPI.goto(i), Math.min(key, n - 1));
      const data = await page.evaluate((w) => {
        const src = window.vizAPI.canvas();
        const h = Math.round((src.height * w) / src.width);
        const c = document.createElement("canvas");
        c.width = w;
        c.height = h;
        c.getContext("2d").drawImage(src, 0, 0, w, h);
        return c.toDataURL("image/png");
      }, PNG_WIDTH);
      fs.writeFileSync(
        path.join(PNG_OUT, t.id + ".png"),
        Buffer.from(data.split(",")[1], "base64")
      );
    }
    console.log(`${t.id}: ${n} 帧（关键帧 ${Math.min(key, n - 1)}）`);
  }
  if (errors.length) {
    console.error("页面报错：", errors);
    process.exitCode = 1;
  }
  await browser.close();
})();
