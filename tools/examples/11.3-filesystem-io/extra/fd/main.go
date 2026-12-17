package main

import (
	"fmt"
	"io"
	"os"
	"syscall"
)

func off(f *os.File) int64 { n, _ := f.Seek(0, io.SeekCurrent); return n }
func offFd(fd int) int64   { n, _ := syscall.Seek(fd, 0, io.SeekCurrent); return n }
func size(name string) int64 { fi, _ := os.Stat(name); return fi.Size() }

func main() {
	f1, _ := os.OpenFile("/tmp/fd-demo.txt", os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0644)
	f2, _ := os.OpenFile("/tmp/fd-demo.txt", os.O_RDWR, 0)
	f1.WriteString("A")
	f2.WriteString("BB")
	fmt.Printf("two_opens: f1_off=%d f2_off=%d size=%d\n", off(f1), off(f2), size(f1.Name()))

	d, _ := syscall.Dup(int(f1.Fd()))
	syscall.Write(d, []byte("C"))
	fmt.Printf("after_dup_write: f1_off=%d dup_off=%d\n", off(f1), offFd(d))
	f1.Seek(0, io.SeekStart)
	b := make([]byte, 2)
	syscall.Read(d, b)
	fmt.Printf("shared_offset_read=%s f1_off_after=%d\n", b, off(f1))
	syscall.Close(d)

	f3, _ := os.OpenFile("/tmp/fd-demo.txt", os.O_RDONLY, 0)
	b2 := make([]byte, 2)
	f3.Read(b2)
	fmt.Printf("new_open_starts_at_zero=%s\n", b2)
	f1.Seek(0, io.SeekStart)
	all, _ := io.ReadAll(f1)
	fmt.Printf("content=%s\n", all)
}
