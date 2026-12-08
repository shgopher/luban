package main

import "iter"

type Store struct{ orders []*Order }

func (s *Store) All() iter.Seq[*Order] {
	return func(yield func(*Order) bool) {
		for _, o := range s.orders {
			if !yield(o) { // 调用方 break，这里立即停止
				return
			}
		}
	}
}

func filter(seq iter.Seq[*Order], keep func(*Order) bool) iter.Seq[*Order] {
	return func(yield func(*Order) bool) {
		for o := range seq {
			if keep(o) && !yield(o) {
				return
			}
		}
	}
}

func count(n int) func(yield func(int) bool) {
	return func(yield func(int) bool) {
		for i := 0; i < n; i++ {
			if !yield(i) {
				return
			}
		}
	}
}

func sumSeq(n int) int {
	s := 0
	for v := range count(n) {
		s += v
	}
	return s
}

func sumLoop(n int) int {
	s := 0
	for i := 0; i < n; i++ {
		s += i
	}
	return s
}
