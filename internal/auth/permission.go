package auth

import (
	"context"

	a "go-llm-inspector/internal/apperror"
	"go-llm-inspector/internal/store"
)

// 在写事务内复核权限，避免鉴权后到提交前角色已被其他请求修改。
func RequireAdmin(ctx context.Context, tx store.Repo, actor store.Actor) error {
	u, err := tx.SharedUser(ctx, actor.ID)
	if err != nil {
		return err
	}
	return check(u, actor)
}

func check(u store.User, actor store.Actor) error {
	if actor.ID == 0 || u.ID != actor.ID || u.Role != "admin" || u.Status != "enabled" || u.TokenVersion != actor.Version {
		return a.Forbidden
	}
	return nil
}
