package main

import (
	"fmt"
	"sync"
	"time"
)

type Content struct {
	ID         int
	AuthorID   int
	Title      string
	Body       string
	Status     string // draft / scheduled / published / deleted / editing_review
	Visibility string // private / public
	Version    int
	AI         bool
	AILabel    string
	PublishAt  time.Time
}

type Store struct {
	mu      sync.Mutex
	nextID  int
	items   map[int]*Content
	history map[int][]string
	events  []string
}

func NewStore() *Store {
	return &Store{nextID: 1, items: map[int]*Content{}, history: map[int][]string{}}
}

func (s *Store) CreateDraft(author int, title, body string, ai bool) *Content {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := &Content{ID: s.nextID, AuthorID: author, Title: title, Body: body,
		Status: "draft", Visibility: "private", Version: 1, AI: ai}
	s.nextID++
	if ai {
		c.AILabel = "AI生成内容" // 服务端强制写入，不信任客户端传空
	}
	s.items[c.ID] = c
	s.history[c.ID] = []string{fmt.Sprintf("v1 %s", title)}
	return c
}

// 乐观锁编辑：只有 expectedVersion 等于当前版本才成功
func (s *Store) Edit(id, expectedVersion int, title, body string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.items[id]
	if !ok || c.Status == "deleted" {
		return 0, fmt.Errorf("content not found or deleted")
	}
	if c.Version != expectedVersion {
		return 0, fmt.Errorf("version conflict: current=%d expected=%d", c.Version, expectedVersion)
	}
	c.Version++
	c.Title = title
	c.Body = body
	if c.Status == "published" {
		c.Status = "editing_review"
		c.Visibility = "private"
	}
	s.history[id] = append(s.history[id], fmt.Sprintf("v%d %s", c.Version, title))
	return c.Version, nil
}

func (s *Store) ApproveEdit(id int) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.items[id]
	if !ok || c.Status != "editing_review" {
		return 0
	}
	c.Status = "published"
	c.Visibility = "public"
	s.events = append(s.events, fmt.Sprintf("publish_reapprove content=%d v%d", id, c.Version))
	return 1
}

func (s *Store) Schedule(id int, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.items[id]
	if !ok || c.Status != "draft" {
		return fmt.Errorf("only draft can be scheduled")
	}
	c.Status = "scheduled"
	c.PublishAt = at
	return nil
}

// 到期发布：条件更新，多个 worker 同时扫只有一条能成功
func (s *Store) PublishDue(id int, now time.Time) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.items[id]
	if !ok || c.Status != "scheduled" || c.PublishAt.After(now) {
		return 0
	}
	c.Status = "published"
	c.Visibility = "public"
	s.events = append(s.events, fmt.Sprintf("publish_scheduled content=%d v%d", id, c.Version))
	return 1
}

func (s *Store) Delete(id int) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.items[id]
	if !ok || c.Status == "deleted" {
		return 0
	}
	c.Status = "deleted"
	c.Visibility = "private"
	return 1
}

func (s *Store) TryRemoveAILabel(id int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.items[id]
	if c.AI {
		return fmt.Errorf("AI 标识不可修改或清除")
	}
	return nil
}

func (s *Store) Visible(id int, viewer string) bool {
	c := s.items[id]
	if c.Status == "deleted" {
		return false
	}
	if viewer == "author" {
		return true
	}
	return c.Status == "published" && c.Visibility == "public"
}

func main() {
	st := NewStore()
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)

	// 1. 草稿、AI 标识、乐观锁并发编辑
	c1 := st.CreateDraft(401, "我的旅行计划", "第一天洛阳", true)
	fmt.Printf("创建草稿 id=%d status=%s visibility=%s v%d AI=%v label=%q\n",
		c1.ID, c1.Status, c1.Visibility, c1.Version, c1.AI, c1.AILabel)
	var wg sync.WaitGroup
	okCount, conflict := 0, 0
	var mu sync.Mutex
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := st.Edit(c1.ID, 1, fmt.Sprintf("并发修改-%d", i), "正文")
			mu.Lock()
			if err == nil {
				okCount++
			} else {
				conflict++
			}
			mu.Unlock()
		}(i)
	}
	wg.Wait()
	fmt.Printf("10 并发编辑 expectedVersion=1：成功=%d 冲突=%d 当前版本=v%d 版本数=%d\n",
		okCount, conflict, st.items[c1.ID].Version, len(st.history[c1.ID]))
	if err := st.TryRemoveAILabel(c1.ID); err != nil {
		fmt.Printf("尝试清除 AI 标识：被拒绝（%v），label 仍为 %q\n", err, st.items[c1.ID].AILabel)
	}

	// 2. 已发布内容编辑 -> 修改待审 + 私密，复核通过后恢复公开
	c2 := st.CreateDraft(402, "已发布文章", "旧正文", false)
	st.Schedule(c2.ID, now.Add(-time.Minute))
	st.PublishDue(c2.ID, now)
	_, _ = st.Edit(c2.ID, 1, "已发布文章（修改）", "新正文")
	fmt.Printf("已发布内容编辑后：status=%s visibility=%s v%d 公开可见=%v 作者可见=%v\n",
		st.items[c2.ID].Status, st.items[c2.ID].Visibility, st.items[c2.ID].Version,
		st.Visible(c2.ID, "public"), st.Visible(c2.ID, "author"))
	ra := st.ApproveEdit(c2.ID)
	fmt.Printf("复核通过：affected=%d status=%s visibility=%s 公开可见=%v\n",
		ra, st.items[c2.ID].Status, st.items[c2.ID].Visibility, st.Visible(c2.ID, "public"))

	// 3. 定时发布：未到期 0 条，到期后 10 个 worker 只有一个赢家
	c3 := st.CreateDraft(403, "定时发布文章", "预约内容", false)
	st.Schedule(c3.ID, now.Add(2*time.Second))
	before := st.PublishDue(c3.ID, now)
	due := 0
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if st.PublishDue(c3.ID, now.Add(3*time.Second)) == 1 {
				mu.Lock()
				due++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	fmt.Printf("定时发布：未到期扫描=%d 到期 10 并发成功=%d status=%s 事件=%d\n",
		before, due, st.items[c3.ID].Status, len(st.events))

	// 4. 删除幂等
	d1 := st.Delete(c3.ID)
	d2 := st.Delete(c3.ID)
	fmt.Printf("删除：第一次 affected=%d 第二次 affected=%d status=%s 公开可见=%v\n",
		d1, d2, st.items[c3.ID].Status, st.Visible(c3.ID, "public"))

	fmt.Println("发布事件：")
	for _, e := range st.events {
		fmt.Println(" ", e)
	}
}
