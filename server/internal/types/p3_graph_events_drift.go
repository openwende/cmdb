package types

import (
	"time"

	"gorm.io/datatypes"
)

// Drift status values for desired-vs-actual state reconciliation (P3).
const (
	DriftStatusUnknown = "unknown"
	DriftStatusInSync  = "in_sync"
	DriftStatusDrifted = "drifted"
)

// Unified domain event types persisted in cmdb_events (P3).
const (
	EventResourceCreated    = "resource.created"
	EventResourceUpdated    = "resource.updated"
	EventResourceDeleted    = "resource.deleted"
	EventResourceDiscovered = "resource.discovered"
	EventRelationCreated    = "relation.created"
	EventRelationDeleted    = "relation.deleted"
	EventDriftDetected      = "drift.detected"
	EventDriftResolved      = "drift.resolved"
)

// CMDBEvent is an append-only domain event row stored in PostgreSQL (P3).
type CMDBEvent struct {
	ID         uint64         `gorm:"primaryKey" json:"id"`
	EventType  string         `gorm:"size:64;not null;index" json:"event_type"`
	ModelUID   string         `gorm:"size:50;not null;default:''" json:"model_uid"`
	ResourceID uint64         `gorm:"not null;default:0" json:"resource_id"`
	BusinessID *uint64        `gorm:"index" json:"business_id,omitempty"`
	Actor      string         `gorm:"size:100;not null;default:'system'" json:"actor"`
	Summary    string         `gorm:"size:500;not null;default:''" json:"summary"`
	Payload    datatypes.JSON `gorm:"type:jsonb;not null" json:"payload"`
	OccurredAt time.Time      `gorm:"not null" json:"occurred_at"`
}

func (CMDBEvent) TableName() string {
	return "cmdb_events"
}

// CMDBEventView is the API/MCP representation of a domain event.
type CMDBEventView struct {
	ID         uint64                 `json:"id"`
	EventType  string                 `json:"event_type"`
	ModelUID   string                 `json:"model_uid"`
	ResourceID uint64                 `json:"resource_id"`
	BusinessID *uint64                `json:"business_id,omitempty"`
	Actor      string                 `json:"actor"`
	Summary    string                 `json:"summary"`
	Payload    map[string]interface{} `json:"payload,omitempty"`
	OccurredAt time.Time              `json:"occurred_at"`
}

// EventQueryParams filters the append-only CMDB event stream.
type EventQueryParams struct {
	SinceID    uint64
	EventType  string
	ModelUID   string
	ResourceID uint64
	BusinessID *uint64
	Limit      int
}

// EventStreamResponse returns events along with the cursor for incremental consumers.
type EventStreamResponse struct {
	Items      []CMDBEventView `json:"items"`
	NextCursor uint64          `json:"next_cursor"`
	HasMore    bool            `json:"has_more"`
}

// DriftFieldDiff describes a single field mismatch between desired and actual state.
type DriftFieldDiff struct {
	Field   string      `json:"field"`
	Desired interface{} `json:"desired"`
	Actual  interface{} `json:"actual"`
}

// ReportObservedStateRequest submits collector-observed state for a known resource ID.
type ReportObservedStateRequest struct {
	ObservedConfigs map[string]interface{} `json:"observed_configs" binding:"required"`
	Metrics         map[string]interface{} `json:"metrics,omitempty"`
	HealthStatus    *int                   `json:"health_status,omitempty"`
	ReportedBy      string                 `json:"reported_by,omitempty"`
}

// DiscoveryReportRequest submits idempotent collector discovery keyed by (model_uid, external_key).
type DiscoveryReportRequest struct {
	ModelUID        string                 `json:"model_uid" binding:"required"`
	ExternalKey     string                 `json:"external_key" binding:"required"`
	BusinessID      *uint64                `json:"business_id,omitempty"`
	Name            string                 `json:"name,omitempty"`
	ObservedConfigs map[string]interface{} `json:"observed_configs" binding:"required"`
	Metrics         map[string]interface{} `json:"metrics,omitempty"`
	HealthStatus    *int                   `json:"health_status,omitempty"`
	ReportedBy      string                 `json:"reported_by,omitempty"`
	AutoCreate      bool                   `json:"auto_create"`
}

// DiscoveryReportResult summarizes the outcome of an idempotent discovery / observed-state report.
type DiscoveryReportResult struct {
	ResourceID    uint64           `json:"resource_id"`
	ModelUID      string           `json:"model_uid"`
	ExternalKey   string           `json:"external_key,omitempty"`
	Created       bool             `json:"created"`
	DriftStatus   string           `json:"drift_status"`
	DriftFields   []DriftFieldDiff `json:"drift_fields"`
	LastCheckTime time.Time        `json:"last_check_time"`
}

// ResourceDriftItem represents one resource's reconciliation status.
type ResourceDriftItem struct {
	ResourceID      uint64                 `json:"resource_id"`
	ModelUID        string                 `json:"model_uid"`
	ExternalKey     string                 `json:"external_key,omitempty"`
	Name            string                 `json:"name"`
	BusinessID      *uint64                `json:"business_id,omitempty"`
	DriftStatus     string                 `json:"drift_status"`
	HealthStatus    int                    `json:"health_status"`
	DriftFields     []DriftFieldDiff       `json:"drift_fields"`
	DesiredConfigs  map[string]interface{} `json:"desired_configs,omitempty"`
	ObservedConfigs map[string]interface{} `json:"observed_configs,omitempty"`
	ReportedBy      string                 `json:"reported_by,omitempty"`
	LastCheckTime   *time.Time             `json:"last_check_time,omitempty"`
}

// DriftQueryParams filters resources by reconciliation/drift status.
type DriftQueryParams struct {
	ModelUID   string
	BusinessID *uint64
	Status     string // drifted | in_sync | unknown | all
	Page       int
	PageSize   int
}

// ImpactAnalysisNode is a single node reached during cycle-safe graph traversal.
type ImpactAnalysisNode struct {
	ResourceID       uint64   `json:"resource_id"`
	ModelUID         string   `json:"model_uid"`
	ExternalKey      string   `json:"external_key,omitempty"`
	Name             string   `json:"name"`
	BusinessID       *uint64  `json:"business_id,omitempty"`
	Depth            int      `json:"depth"`
	Path             []uint64 `json:"path"`
	AssociationChain []string `json:"association_chain"`
	DriftStatus      string   `json:"drift_status"`
	HealthStatus     int      `json:"health_status"`
	IsRoot           bool     `json:"is_root"`
}

// ImpactAnalysisSummary aggregates blast-radius statistics for operators and AI agents.
type ImpactAnalysisSummary struct {
	TotalImpacted   int            `json:"total_impacted"`
	MaxDepthReached int            `json:"max_depth_reached"`
	DriftedCount    int            `json:"drifted_count"`
	ByModel         map[string]int `json:"by_model"`
}

// ImpactAnalysisResult is the full Layer-1 dependency & blast-radius view.
type ImpactAnalysisResult struct {
	Root          ImpactAnalysisNode    `json:"root"`
	Direction     string                `json:"direction"`
	MaxDepth      int                   `json:"max_depth"`
	ImpactedNodes []ImpactAnalysisNode  `json:"impacted_nodes"`
	Edges         []TopologyGraphEdge   `json:"edges"`
	Summary       ImpactAnalysisSummary `json:"summary"`
}
