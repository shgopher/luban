"""feeder：扮演「业务系统」，每隔一会儿往 TCP 连接上写一个词。

Flink 的 socketTextStream 就是「连上去、按行读」，所以这就是那个最小数据源。
它跑在 JobManager 容器里：TaskManager 崩了它还在，恢复之后数据继续来。
"""

import argparse
import socket
import time

p = argparse.ArgumentParser()
p.add_argument("--port", type=int, default=9999)
p.add_argument("--interval", type=float, default=0.2)
args = p.parse_args()

# 四个词轮流发，一轮里每个词各出现一次，方便从日志里数「第几次」。
words = ["hello", "spark", "flink", "world"]

srv = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
srv.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
srv.bind(("0.0.0.0", args.port))
srv.listen(5)
print("feeder: 监听 0.0.0.0:%d" % args.port, flush=True)

sent = 0
while True:
    conn, addr = srv.accept()
    print("feeder: 客户端连上 %s:%d" % addr, flush=True)
    try:
        while True:
            word = words[sent % len(words)]
            sent += 1
            conn.sendall((word + "\n").encode())
            print("feeder: 第 %d 条 %s" % (sent, word), flush=True)
            time.sleep(args.interval)
    except OSError as e:
        # 作业重启时会断开重连，这里不退出，回到 accept 等下一个连接。
        print("feeder: 客户端断开（%s），等重连" % e, flush=True)
        conn.close()
