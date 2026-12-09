#!/usr/bin/env python3
"""为 0.15 生成「回溯怎么一步步走」的单步动画。

输出：
  gif/backtrack.gif   8 帧，循环，每帧 1.1 秒
  png/backtrack.png   第 3 帧的静态兜底（打印 / 无法播放时用）

重生成：
  /Users/shgopher/.dsh/dsh-runtimes/dsh-primary-runtime/dependencies/python/bin/python3 \\
      v2/内功/0-内功/assets/0.15/gen_backtrack_gif.py

数据来源：正文第四节的实测与手算，文本 aaa!、正则 (a+)+$，共 2^(3-1)=4 种切法。
"""
import os

from PIL import Image, ImageDraw, ImageFont

HERE = os.path.dirname(os.path.abspath(__file__))
FONT = "/System/Library/Fonts/Hiragino Sans GB.ttc"
W, H = 920, 430

TEXT = ["a", "a", "a", "!"]
# 每帧：(当前切法, 第几步, 主状态, 补充说明, 已试过并失败的切法)
CUTS = [
    ([3], 1, "开始：a+ 贪婪，第一组先把 3 个 a 全吃掉", "位置停在 3；下一组必须非空，可这里是 !", []),
    ([3], 2, "① 失败：正则要求「这里是结尾」，但读到的是 !", "退回去：让第一组少吃一个", []),
    ([2, 1], 3, "② 换一种切法：(aa)(a)", "两组吃完，位置又停在 3", ["(aaa)"]),
    ([2, 1], 4, "失败：还是停在 ! 上，$ 不满足", "第二组已无更短写法，只能退回第一组", ["(aaa)"]),
    ([1, 2], 5, "③ 再换：(a)(aa)", "位置依旧停在 3", ["(aaa)", "(aa)(a)"]),
    ([1, 2], 6, "失败：同一个 ! 挡住了这一条路", "退回去：只剩最后一种切法", ["(aaa)", "(aa)(a)"]),
    ([1, 1, 1], 7, "④ 最后一种：(a)(a)(a)", "位置停在 3，仍然是 !", ["(aaa)", "(aa)(a)", "(a)(aa)"]),
    ([], 8, "全部切法试完：匹配失败", "3 个 a 共 4 种切法；n 个 a 就是 2 的 (n-1) 次方 种", ["(aaa)", "(aa)(a)", "(a)(aa)", "(a)(a)(a)"]),
]


def font(size):
    return ImageFont.truetype(FONT, size, index=0)


def draw_frame(cut, attempt, line1, line2, tried):
    img = Image.new("RGB", (W, H), "#fcfbf8")
    d = ImageDraw.Draw(img)

    d.text((40, 26), "(a+)+$ 匹配 aaa!：第 %d 步" % attempt, font=font(24), fill="#172033")
    d.text((40, 62), "同一个 aaa，外层 + 决定切几组，内层 a+ 决定每组几个", font=font(13), fill="#667085")

    # 字符格
    x0, y0, cw, ch, gap = 140, 104, 56, 62, 12

    def cell_x(i):
        return x0 + i * (cw + gap)

    for i, c in enumerate(TEXT):
        fill = "#fdf3f2" if c == "!" else "#ffffff"
        d.rounded_rectangle([cell_x(i), y0, cell_x(i) + cw, y0 + ch], radius=8,
                            fill=fill, outline="#b42318" if c == "!" else "#b9b3a6", width=2)
        f = font(26)
        tw = d.textlength(c, font=f)
        d.text((cell_x(i) + (cw - tw) / 2, y0 + 14), c, font=f, fill="#172033")

    # 切分括号
    by = y0 + ch + 16
    start = 0
    for g, n in enumerate(cut):
        left = cell_x(start)
        right = cell_x(start + n - 1) + cw
        d.line([left, by, right, by], fill="#0f766e", width=2)
        d.line([left, by - 7, left, by], fill="#0f766e", width=2)
        d.line([right, by - 7, right, by], fill="#0f766e", width=2)
        label = "组%d" % (g + 1)
        lw = d.textlength(label, font=font(12))
        d.text(((left + right - lw) / 2, by + 6), label, font=font(12), fill="#0f766e")
        start += n

    if not cut:
        d.text((cell_x(0), by - 14), "已经没有可选的切法了", font=font(13), fill="#b42318")

    # 尝试次数徽标
    d.rounded_rectangle([700, 104, 880, 166], radius=10, fill="#f4f1e8", outline="#c9b98a", width=1)
    d.text((716, 116), "已试切法", font=font(12), fill="#5b4a1e")
    d.text((716, 134), "%d / 4" % len(tried), font=font(18), fill="#172033")

    # 已试过并失败的切法
    d.text((140, 246), "试过并失败的切法：", font=font(12), fill="#667085")
    hx = 268
    if not tried:
        d.text((hx, 246), "（还没有）", font=font(12), fill="#9a9384")
    for t in tried:
        tw = d.textlength(t, font=font(13))
        d.rounded_rectangle([hx, 238, hx + tw + 34, 264], radius=6, fill="#fbe4e1", outline="#e5b5ae", width=1)
        d.text((hx + 6, 242), t, font=font(13), fill="#7a2e28")
        d.text((hx + tw + 12, 242), "×", font=font(13), fill="#b42318")
        hx += tw + 44

    # 状态
    d.rounded_rectangle([40, 286, 880, 392], radius=12, fill="#f7f5ef", outline="#d9d2c2", width=1)
    d.text((60, 302), line1, font=font(16), fill="#172033")
    d.text((60, 334), line2, font=font(13), fill="#7a2e28")
    d.text((60, 362), "计数的单位是「试过几种切法」，不是「读了几个字符」——后者永远是 3。",
           font=font(12), fill="#667085")
    return img


def main():
    frames = [draw_frame(*f) for f in CUTS]
    os.makedirs(os.path.join(HERE, "gif"), exist_ok=True)
    os.makedirs(os.path.join(HERE, "png"), exist_ok=True)
    frames[0].save(os.path.join(HERE, "gif", "backtrack.gif"), save_all=True,
                   append_images=frames[1:], duration=1100, loop=0, optimize=True)
    frames[2].save(os.path.join(HERE, "png", "backtrack.png"))
    size = os.path.getsize(os.path.join(HERE, "gif", "backtrack.gif"))
    print("gif 帧数=%d 体积=%.1f KB" % (len(frames), size / 1024))


if __name__ == "__main__":
    main()
