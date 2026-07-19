package admin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/zhangxiuzi/crystal/backend/internal/auth"
)

type fakeRoleOperations struct {
	called bool
}

func (f *fakeRoleOperations) ChangeRole(context.Context, Actor, uuid.UUID, string, string) (UserResponse, error) {
	f.called = true
	return UserResponse{ID: uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abc"), Role: "operator"}, nil
}

type fakeAuditOperations struct {
	called bool
}

func (f *fakeAuditOperations) ListAuditLogs(context.Context, Actor, *uuid.UUID, int) (AuditLogListResponse, error) {
	f.called = true
	return AuditLogListResponse{
		Items: []AuditLog{{
			ID:             uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abd"),
			Action:         "user.role_changed",
			TargetType:     "user",
			TargetPublicID: ptrUUID(uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abe")),
			CreatedAt:      time.Unix(0, 0).UTC(),
		}},
	}, nil
}

type fakeUserOperations struct {
	called bool
}

func (f *fakeUserOperations) ListUsers(context.Context, Actor, *uuid.UUID, int) (UserListResponse, error) {
	f.called = true
	return UserListResponse{
		Items: []UserResponse{{
			ID:   uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abc"),
			Role: "customer",
		}},
	}, nil
}

func TestRoleChangeRequiresAdmin(t *testing.T) {
	role := &fakeRoleOperations{}
	audit := &fakeAuditOperations{}
	handler := auth.RequireRole("admin")(httpxRouter(Routes(role, audit)))

	req := httptest.NewRequest(http.MethodPatch, "/admin/users/0198f2a0-3b2c-7d4e-8f90-123456789abc/role", strings.NewReader(`{"role":"operator","reason":"grant"}`))
	req = req.WithContext(auth.WithUserContext(req.Context(), &auth.LocalUser{ID: 1, Role: "operator"}))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("operator role change status = %d, want 403", rec.Code)
	}
	if role.called {
		t.Fatal("role service must not run for non-admin")
	}
}

func TestAuditLogReadRequiresAdminAndOmitsSnapshots(t *testing.T) {
	audit := &fakeAuditOperations{}
	handler := auth.RequireRole("admin")(httpxRouter(Routes(&fakeRoleOperations{}, audit)))

	req := httptest.NewRequest(http.MethodGet, "/admin/audit-logs", nil)
	req = req.WithContext(auth.WithUserContext(req.Context(), &auth.LocalUser{ID: 1, Role: "admin"}))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin audit status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "before") || strings.Contains(body, "after") {
		t.Fatalf("audit response exposes snapshots: %s", body)
	}
	if !audit.called {
		t.Fatal("audit service must run for admin")
	}
}

func TestAdminUserListRequiresAdminAndReturnsUsers(t *testing.T) {
	users := &fakeUserOperations{}
	handler := auth.RequireRole("admin")(httpxRouter(Routes(&fakeRoleOperations{}, &fakeAuditOperations{}, users)))

	req := httptest.NewRequest(http.MethodGet, "/admin/users", nil)
	req = req.WithContext(auth.WithUserContext(req.Context(), &auth.LocalUser{ID: 1, Role: "admin"}))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("admin users status = %d, want 200", rec.Code)
	}
	if !users.called || !strings.Contains(rec.Body.String(), `"role":"customer"`) {
		t.Fatalf("user list response = %s, service_called=%t", rec.Body.String(), users.called)
	}
}

func TestAdminUserListRejectsNonAdmin(t *testing.T) {
	users := &fakeUserOperations{}
	handler := auth.RequireRole("admin")(httpxRouter(Routes(&fakeRoleOperations{}, &fakeAuditOperations{}, users)))

	req := httptest.NewRequest(http.MethodGet, "/admin/users", nil)
	req = req.WithContext(auth.WithUserContext(req.Context(), &auth.LocalUser{ID: 1, Role: "operator"}))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("operator users status = %d, want 403", rec.Code)
	}
	if users.called {
		t.Fatal("user service must not run for non-admin")
	}
}

func httpxRouter(option func(*chi.Mux)) http.Handler {
	router := chi.NewRouter()
	option(router)
	return router
}

func ptrUUID(value uuid.UUID) *uuid.UUID {
	return &value
}
