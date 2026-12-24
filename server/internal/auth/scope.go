package auth

import (
	"context"
	"fmt"
	"sort"

	"github.com/google/uuid"

	"github.com/openwende/cmdb/server/internal/types"
)

type accessScopeContextKey struct{}

// AccessScope is the resolved business-level authorization scope shared by both
// REST endpoints and MCP tools for a single request.
type AccessScope struct {
	UserID       uuid.UUID
	Username     string
	IsAdmin      bool
	CanWrite     bool
	CanReadPool  bool
	unrestricted bool
	businessIDs  []uint64
	businessSet  map[uint64]struct{}
}

// UnrestrictedScope represents an internal/unscoped caller (e.g. startup seed or
// direct unit test without an HTTP/MCP auth context).
func UnrestrictedScope() AccessScope {
	return AccessScope{
		IsAdmin:      true,
		CanWrite:     true,
		CanReadPool:  true,
		unrestricted: true,
	}
}

// NewAccessScope builds a normalized AccessScope for an authenticated user.
func NewAccessScope(user *CurrentUser, businessIDs []uint64) AccessScope {
	if user == nil {
		return AccessScope{}
	}
	isAdmin := hasRole(user.Roles, types.AuthRoleAdmin)
	canWrite := isAdmin || hasRole(user.Roles, types.AuthRoleEditor)

	if isAdmin {
		return AccessScope{
			UserID:       user.UserID,
			Username:     user.Username,
			IsAdmin:      true,
			CanWrite:     true,
			CanReadPool:  true,
			unrestricted: true,
		}
	}

	dedup := make(map[uint64]struct{}, len(businessIDs))
	normalized := make([]uint64, 0, len(businessIDs))
	for _, id := range businessIDs {
		if id == 0 {
			continue
		}
		if _, exists := dedup[id]; exists {
			continue
		}
		dedup[id] = struct{}{}
		normalized = append(normalized, id)
	}
	sort.Slice(normalized, func(i, j int) bool { return normalized[i] < normalized[j] })

	return AccessScope{
		UserID:      user.UserID,
		Username:    user.Username,
		IsAdmin:     false,
		CanWrite:    canWrite,
		CanReadPool: canWrite && len(normalized) > 0,
		businessIDs: normalized,
		businessSet: dedup,
	}
}

// ScopeResolver resolves the effective business scope for an authenticated user.
// This single seam decouples CMDB enforcement from local auth tables so a future
// external unified IAM/permission platform can be plugged in without changing
// handlers, core services, or MCP tools.
type ScopeResolver interface {
	Resolve(ctx context.Context, user *CurrentUser) (AccessScope, error)
}

// BusinessScopeLookup fetches authorized business IDs for a user.
type BusinessScopeLookup func(ctx context.Context, userID uuid.UUID) ([]uint64, error)

type lookupScopeResolver struct {
	lookup BusinessScopeLookup
}

// NewLookupScopeResolver constructs a ScopeResolver backed by a lookup function.
func NewLookupScopeResolver(lookup BusinessScopeLookup) ScopeResolver {
	return &lookupScopeResolver{lookup: lookup}
}

func (r *lookupScopeResolver) Resolve(ctx context.Context, user *CurrentUser) (AccessScope, error) {
	if user == nil {
		return AccessScope{}, nil
	}
	if hasRole(user.Roles, types.AuthRoleAdmin) {
		return NewAccessScope(user, nil), nil
	}
	if r == nil || r.lookup == nil {
		return NewAccessScope(user, nil), nil
	}
	ids, err := r.lookup(ctx, user.UserID)
	if err != nil {
		return AccessScope{}, err
	}
	return NewAccessScope(user, ids), nil
}

// WithAccessScope attaches a resolved AccessScope to ctx.
func WithAccessScope(ctx context.Context, scope AccessScope) context.Context {
	return context.WithValue(ctx, accessScopeContextKey{}, scope)
}

// AccessScopeFromContext returns the attached AccessScope, if any.
func AccessScopeFromContext(ctx context.Context) (AccessScope, bool) {
	if ctx == nil {
		return AccessScope{}, false
	}
	scope, ok := ctx.Value(accessScopeContextKey{}).(AccessScope)
	return scope, ok
}

// EffectiveScope returns the attached AccessScope, or UnrestrictedScope when no
// request-level auth scope is present in ctx.
func EffectiveScope(ctx context.Context) AccessScope {
	if scope, ok := AccessScopeFromContext(ctx); ok {
		return scope
	}
	return UnrestrictedScope()
}

func (s AccessScope) IsUnrestricted() bool {
	return s.IsAdmin || s.unrestricted
}

func (s AccessScope) CanReadBusiness(businessID uint64) bool {
	if s.IsUnrestricted() {
		return true
	}
	if businessID == 0 {
		return false
	}
	_, ok := s.businessSet[businessID]
	return ok
}

func (s AccessScope) CanWriteBusiness(businessID uint64) bool {
	if s.IsUnrestricted() {
		return true
	}
	if !s.CanWrite || businessID == 0 {
		return false
	}
	_, ok := s.businessSet[businessID]
	return ok
}

func (s AccessScope) CanAccessPool() bool {
	return s.IsUnrestricted() || s.CanReadPool
}

func (s AccessScope) AllowedBusinessIDs() []uint64 {
	if len(s.businessIDs) == 0 {
		return nil
	}
	out := make([]uint64, len(s.businessIDs))
	copy(out, s.businessIDs)
	return out
}

func (s AccessScope) AllowedBusinessIDStrings() []string {
	if len(s.businessIDs) == 0 {
		return nil
	}
	out := make([]string, len(s.businessIDs))
	for i, id := range s.businessIDs {
		out[i] = fmt.Sprint(id)
	}
	return out
}

// CanReadHostPlacements decides whether the caller may inspect a host given its
// current placements. Shared by REST host endpoints and MCP host tools.
func (s AccessScope) CanReadHostPlacements(placements []types.HostPlacement) bool {
	if s.IsUnrestricted() {
		return true
	}
	if len(placements) == 0 {
		return s.CanAccessPool()
	}
	for _, p := range placements {
		switch p.Kind {
		case types.HostPlacementBusiness:
			if s.CanReadBusiness(p.BusinessID) {
				return true
			}
		case types.HostPlacementPool:
			if s.CanAccessPool() {
				return true
			}
		}
	}
	return false
}

// CanWriteHostPlacements decides whether the caller may mutate or reclaim a host
// given its current placements.
func (s AccessScope) CanWriteHostPlacements(placements []types.HostPlacement) bool {
	if s.IsUnrestricted() {
		return true
	}
	if !s.CanWrite {
		return false
	}
	if len(placements) == 0 {
		return s.CanAccessPool()
	}
	hasBusiness := false
	for _, p := range placements {
		switch p.Kind {
		case types.HostPlacementBusiness:
			hasBusiness = true
			if !s.CanWriteBusiness(p.BusinessID) {
				return false
			}
		case types.HostPlacementPool:
			if !s.CanAccessPool() {
				return false
			}
		}
	}
	return hasBusiness || s.CanAccessPool()
}

// CanReadAuditSnapshots decides whether a history record with before/after JSON
// snapshots is visible under s. Shared by REST /api/v1/audit and MCP query_host_changes.
func (s AccessScope) CanReadAuditSnapshots(snapshots ...map[string]any) bool {
	if s.IsUnrestricted() {
		return true
	}
	for _, snap := range snapshots {
		if id, ok := extractSnapshotBusinessID(snap); ok && s.CanReadBusiness(id) {
			return true
		}
	}
	return false
}

func extractSnapshotBusinessID(snap map[string]any) (uint64, bool) {
	if snap == nil {
		return 0, false
	}
	raw, exists := snap["business_id"]
	if !exists || raw == nil {
		return 0, false
	}
	switch v := raw.(type) {
	case float64:
		if v > 0 {
			return uint64(v), true
		}
	case int:
		if v > 0 {
			return uint64(v), true
		}
	case int64:
		if v > 0 {
			return uint64(v), true
		}
	case uint64:
		if v > 0 {
			return v, true
		}
	case string:
		var id uint64
		if _, err := fmt.Sscanf(v, "%d", &id); err == nil && id > 0 {
			return id, true
		}
	}
	return 0, false
}
