package domain

import "context"

// Session is a verified server-side identity projection, never decoded from
// incoming transport data. Its constructor is called by the Auth/RBAC adapter.
type Session struct {
	Principal   Principal
	Role        string
	permissions map[string]bool
}

func ValidPermission(p string) bool {
	switch p {
	case "help.catalog.read", "help.topic.read", "help.article.read", "help.search.read", "help.category.manage", "help.topic.manage", "help.capability.manage", "help.article.manage", "help.translation.manage", "help.alias.manage", "help.condition.manage", "help.catalog.preview", "help.catalog.validate", "help.catalog.publish", "help.catalog.rollback", "help.audit.read", "help.analytics.read", "mcp.help.read", "mcp.help.search":
		return true
	}
	return false
}
func NewVerifiedSession(id, roleKey string, permissions []string) (Session, error) {
	if !ValidID(id) || len(permissions) > 32 {
		return Session{}, ErrUnavailable
	}
	if roleKey != "" && (!role(roleKey) || roleKey == "guest") || roleKey == "" && len(permissions) > 0 {
		return Session{}, ErrUnavailable
	}
	s := Session{Principal: Principal{ID: id}, Role: roleKey, permissions: map[string]bool{}}
	for _, p := range permissions {
		if !ValidPermission(p) || s.permissions[p] {
			return Session{}, ErrUnavailable
		}
		s.permissions[p] = true
	}
	return s, nil
}
func (s Session) Require(_ context.Context, p Principal, permission string) error {
	if p.ID == "" || p.ID != s.Principal.ID || !s.permissions[permission] {
		return ErrForbidden
	}
	return nil
}
func (s Session) Scope(required string) AccessScope {
	if !s.permissions[required] || s.Role == "" {
		return AccessScope{}
	}
	out := AccessScope{Subject: s.Principal.ID, Roles: []string{s.Role}}
	for p := range s.permissions {
		out.Facts = append(out.Facts, Condition{Type: "PERMISSION", Value: p})
	}
	return out
}
