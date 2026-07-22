package auth

import (
	"context"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type contextKey struct{}

var userContextKey = contextKey{}

// LocalUser 是本地库中的用户身份。
type LocalUser struct {
	ID          int64
	PublicID    string
	ClerkUserID string
	Email       string
	Role        string
}

// Upserter 抽象本地用户落库，便于测试替换。
type Upserter interface {
	UpsertLocalUser(ctx context.Context, claims *Claims) (*LocalUser, error)
}

// pgxpool.Pool 满足该接口。
type poolUpserter struct{ pool *pgxpool.Pool }

func (p poolUpserter) UpsertLocalUser(ctx context.Context, claims *Claims) (*LocalUser, error) {
	publicID, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	u := &LocalUser{}
	// clerk_user_id 唯一，冲突时更新 email（若提供）；原子且并发安全（单条 INSERT ... ON CONFLICT）。
	err = p.pool.QueryRow(ctx,
		`INSERT INTO users (public_id, clerk_user_id, email)
		 VALUES ($1, $2, NULLIF($3, ''))
		 ON CONFLICT (clerk_user_id)
		 DO UPDATE SET email = COALESCE(EXCLUDED.email, users.email)
		 RETURNING id, public_id::text, clerk_user_id, COALESCE(email, ''), role`,
		publicID, claims.ClerkUserID, claims.Email,
	).Scan(&u.ID, &u.PublicID, &u.ClerkUserID, &u.Email, &u.Role)
	if err != nil {
		return nil, err
	}
	return u, nil
}

// Middleware 校验 Bearer JWT 并原子建立/更新本地用户；缺失或无效 token 返回 401。
func Middleware(verifier *Verifier, pool *pgxpool.Pool) func(http.Handler) http.Handler {
	return middlewareWith(verifier, poolUpserter{pool: pool})
}

func middlewareWith(verifier *Verifier, upserter Upserter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authz := r.Header.Get("Authorization")
			const prefix = "Bearer "
			if !strings.HasPrefix(authz, prefix) {
				http.Error(w, `{"error":{"code":"UNAUTHENTICATED","message":"missing bearer token"}}`, http.StatusUnauthorized)
				return
			}
			claims, err := verifier.Verify(strings.TrimPrefix(authz, prefix))
			if err != nil {
				http.Error(w, `{"error":{"code":"UNAUTHENTICATED","message":"invalid token"}}`, http.StatusUnauthorized)
				return
			}
			user, err := upserter.UpsertLocalUser(r.Context(), claims)
			if err != nil {
				http.Error(w, `{"error":{"code":"INTERNAL","message":"user upsert failed"}}`, http.StatusInternalServerError)
				return
			}
			ctx := context.WithValue(r.Context(), userContextKey, user)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// UserFromContext 取出中间件写入的本地用户。
func UserFromContext(ctx context.Context) (*LocalUser, bool) {
	u, ok := ctx.Value(userContextKey).(*LocalUser)
	return u, ok
}

// WithUserContext 为内部组合和测试写入已确认的本地用户身份。
func WithUserContext(ctx context.Context, user *LocalUser) context.Context {
	return context.WithValue(ctx, userContextKey, user)
}
