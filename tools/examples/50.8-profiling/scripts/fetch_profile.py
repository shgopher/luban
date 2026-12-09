#!/usr/bin/env python3
"""从 Pyroscope 取一段时间的合并 profile，存成标准 pprof 文件。

Pyroscope 的 SelectMergeProfile 是 connect 协议：请求体用 protobuf 编码时，
响应直接就是 pprof 的 protobuf 字节，可以交给 `go tool pprof` 打开。

用法：
  fetch_profile.py <profile_type_id> <label_selector> <start_ms> <end_ms> <out.pprof>
"""
import sys
import urllib.request

SERVER = "http://127.0.0.1:4040"


def varint(n: int) -> bytes:
    out = b""
    while True:
        b = n & 0x7F
        n >>= 7
        if n:
            out += bytes([b | 0x80])
        else:
            out += bytes([b])
            return out


def field(num: int, wire: int, payload: bytes) -> bytes:
    return varint((num << 3) | wire) + payload


def str_field(num: int, s: str) -> bytes:
    b = s.encode()
    return field(num, 2, varint(len(b)) + b)


def int_field(num: int, n: int) -> bytes:
    return field(num, 0, varint(n))


def main():
    if len(sys.argv) != 6:
        print(__doc__)
        sys.exit(2)
    ptype, selector, start, end, out = sys.argv[1:6]
    selector = selector.replace("SERVICE", "checkout")
    body = (
        str_field(1, ptype)
        + str_field(2, selector)
        + int_field(3, int(start))
        + int_field(4, int(end))
        + int_field(5, 1000000)
    )
    req = urllib.request.Request(
        f"{SERVER}/querier.v1.QuerierService/SelectMergeProfile",
        data=body,
        headers={"Content-Type": "application/proto", "Connect-Protocol-Version": "1"},
    )
    try:
        with urllib.request.urlopen(req) as r:
            data = r.read()
    except urllib.error.HTTPError as e:
        print("query failed:", e.code, e.read().decode(errors="replace"))
        sys.exit(1)
    with open(out, "wb") as f:
        f.write(data)
    print(f"{out}: {len(data)} bytes, selector={selector}")


if __name__ == "__main__":
    main()
