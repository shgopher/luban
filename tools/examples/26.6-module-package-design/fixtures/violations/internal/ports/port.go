package ports

import "context"

// Repo 是应用向外声明的存储能力。
type Repo interface {
	Save(ctx context.Context, id string) error
}
