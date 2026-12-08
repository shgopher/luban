package main

// 四个角色：Source 产出，Flow 变换，Sink 消费，channel 是唯一的连接方式。
type Inlet interface{ In() chan<- any }
type Outlet interface{ Out() <-chan any }

type Source interface {
	Outlet
	Via(Flow) Flow
}

type Flow interface {
	Inlet
	Outlet
	Via(Flow) Flow
	To(Sink)
}

type Sink interface{ Inlet }

// link 把上游的输出接到下游的输入；上游关闭时，下游也关闭。
func link(from <-chan any, to chan<- any) {
	go func() {
		for v := range from {
			to <- v
		}
		close(to)
	}()
}

type sliceSource struct{ out chan any }

func FromSlice(vs []int) *sliceSource {
	out := make(chan any, len(vs))
	for _, v := range vs {
		out <- v
	}
	close(out)
	return &sliceSource{out}
}

func (s *sliceSource) Out() <-chan any { return s.out }
func (s *sliceSource) Via(f Flow) Flow { link(s.out, f.In()); return f }

type mapFlow struct {
	in  chan any
	out chan any
}

func Map(fn func(any) any) *mapFlow {
	m := &mapFlow{in: make(chan any), out: make(chan any)}
	go func() {
		for v := range m.in {
			m.out <- fn(v)
		}
		close(m.out)
	}()
	return m
}

func (m *mapFlow) In() chan<- any  { return m.in }
func (m *mapFlow) Out() <-chan any { return m.out }
func (m *mapFlow) Via(f Flow) Flow { link(m.out, f.In()); return f }
func (m *mapFlow) To(s Sink)       { link(m.out, s.In()) }

// sliceSink 收完所有元素才返回；cap 64 是给「生产快、消费慢」留的缓冲。
type sliceSink struct {
	in   chan any
	got  []any
	done chan struct{}
}

func Collect() *sliceSink {
	s := &sliceSink{in: make(chan any, 64), done: make(chan struct{})}
	go func() {
		defer close(s.done)
		for v := range s.in {
			s.got = append(s.got, v)
		}
	}()
	return s
}

func (s *sliceSink) In() chan<- any { return s.in }

func (s *sliceSink) Wait() []any {
	<-s.done
	return s.got
}
