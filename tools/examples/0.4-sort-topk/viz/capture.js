// 把 0.4-sorting.html 的每一个步骤导出成 PNG 帧，供 make_gifs.py 合成 GIF。
// 用法：node capture.js [输出目录，默认 /tmp/0.4frames]
// 依赖本仓库 node_modules 里的 puppeteer + 系统安装的 Google Chrome。
const fs = require("fs");
const path = require("path");
const puppeteer = require("puppeteer");

const CHROME = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome";
const PAGE = "file://" + path.resolve(__dirname, "0.4-sorting.html");
const OUT = process.argv[2] || "/tmp/0.4frames";

(async () => {
  fs.mkdirSync(OUT, { recursive: true });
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
    console.log(`${t.id}: ${n} 帧`);
  }
  if (errors.length) {
    console.error("页面报错：", errors);
    process.exitCode = 1;
  }
  await browser.close();
})();
