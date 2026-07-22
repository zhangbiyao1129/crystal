package auth

import "net/http"

// 角色层级：customer < operator < admin。
var roleRank = map[string]int{
	"customer": 0,
	"operator": 1,
	"admin":    2,
}

// RequireRole 返回一个中间件：要求上下文中的本地用户角色不低于 required。
// 无用户（未认证）返回 401；角色不足返回 403。
func RequireRole(required string) func(http.Handler) http.Handler {
	want := roleRank[required]
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user, ok := UserFromContext(r.Context())
			if !ok || user == nil {
				http.Error(w, `{"error":{"code":"UNAUTHENTICATED","message":"authentication required"}}`, http.StatusUnauthorized)
				return
			}
			if roleRank[user.Role] < want {
				http.Error(w, `{"error":{"code":"FORBIDDEN","message":"insufficient role"}}`, http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
