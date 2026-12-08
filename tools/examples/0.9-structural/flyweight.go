package main

import "sync"

// glyph 是不可变享元：一旦创建就不再修改，因此可以安全共享。
type glyph struct {
	ch   rune
	font string
}

// glyphFactory 按 key 复用实例，内部用锁保护 map。
type glyphFactory struct {
	mu    sync.Mutex
	cache map[rune]*glyph
	hits  int
}

func newGlyphFactory() *glyphFactory { return &glyphFactory{cache: map[rune]*glyph{}} }

func (f *glyphFactory) get(ch rune) *glyph {
	f.mu.Lock()
	defer f.mu.Unlock()
	if g, ok := f.cache[ch]; ok {
		f.hits++
		return g
	}
	g := &glyph{ch: ch, font: "NotoSans"}
	f.cache[ch] = g
	return g
}

// rune 是「内在状态」；位置/颜色是「外在状态」，由调用方自己拿着，不进享元。
type placedGlyph struct {
	g    *glyph
	x, y int
}
