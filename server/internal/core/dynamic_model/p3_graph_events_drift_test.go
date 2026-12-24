package dynamic_model

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/openwende/cmdb/server/internal/auth"
	"github.com/openwende/cmdb/server/internal/types"
	"github.com/openwende/cmdb/server/pkg/apperrors"
)

func TestP3DiscoveryIdempotencyDriftReconciliationAndEvents(t *testing.T) {
	db := setupUnifiedModelTestDB(t)
	svc := NewService(db)
	ctx := auth.WithOperator(context.Background(), "collector-bot")

	require.NoError(t, svc.CreateModel(ctx, &types.DynamicModel{
		UID:            "mysql",
		Name:           "MySQL 实例",
		Classification: "database",
	}))
	for _, attr := range []types.DynamicAttribute{
		{ModelUID: "mysql", FieldUID: "version", FieldName: "版本", FieldType: "string", Category: "config"},
		{ModelUID: "mysql", FieldUID: "max_conn", FieldName: "最大连接数", FieldType: "int", Category: "config"},
	} {
		a := attr
		require.NoError(t, svc.CreateAttribute(ctx, &a))
	}

	bizA := uint64(101)
	auditCtx := &AuditContext{UserID: "collector-bot"}

	// 1. Auto-discovery with auto_create=false fails cleanly when absent
	_, err := svc.ReportDiscovery(ctx, &types.DiscoveryReportRequest{
		ModelUID:        "mysql",
		ExternalKey:     "rds-gz-001",
		BusinessID:      &bizA,
		ObservedConfigs: map[string]interface{}{"name": "pay-mysql-01", "version": "8.0.36", "max_conn": 1000},
		AutoCreate:      false,
	}, auditCtx)
	require.True(t, apperrors.Is(err, apperrors.ErrNotFound))

	// 2. First discovery with auto_create=true creates resource in_sync and emits resource.discovered
	first, err := svc.ReportDiscovery(ctx, &types.DiscoveryReportRequest{
		ModelUID:        "mysql",
		ExternalKey:     "rds-gz-001",
		BusinessID:      &bizA,
		Name:            "pay-mysql-01",
		ObservedConfigs: map[string]interface{}{"name": "pay-mysql-01", "version": "8.0.36", "max_conn": 1000},
		ReportedBy:      "cloud-sync",
		AutoCreate:      true,
	}, auditCtx)
	require.NoError(t, err)
	require.True(t, first.Created)
	require.Equal(t, types.DriftStatusInSync, first.DriftStatus)
	require.Empty(t, first.DriftFields)

	// 3. Repeating identical discovery is 100% idempotent (same resource_id, created=false, zero extra events)
	second, err := svc.ReportDiscovery(ctx, &types.DiscoveryReportRequest{
		ModelUID:        "mysql",
		ExternalKey:     "rds-gz-001",
		BusinessID:      &bizA,
		ObservedConfigs: map[string]interface{}{"name": "pay-mysql-01", "version": "8.0.36", "max_conn": 1000},
		ReportedBy:      "cloud-sync",
		AutoCreate:      true,
	}, auditCtx)
	require.NoError(t, err)
	require.False(t, second.Created)
	require.Equal(t, first.ResourceID, second.ResourceID)
	require.Equal(t, types.DriftStatusInSync, second.DriftStatus)

	var resCount int64
	require.NoError(t, db.Model(&types.Resource{}).Where("model_uid = ?", "mysql").Count(&resCount).Error)
	require.EqualValues(t, 1, resCount)

	// 4. Collector observes manual production change (max_conn 1000 -> 2000) -> drift.detected
	drifted, err := svc.ReportDiscovery(ctx, &types.DiscoveryReportRequest{
		ModelUID:        "mysql",
		ExternalKey:     "rds-gz-001",
		BusinessID:      &bizA,
		ObservedConfigs: map[string]interface{}{"name": "pay-mysql-01", "version": "8.0.36", "max_conn": 2000},
		ReportedBy:      "cloud-sync",
		AutoCreate:      true,
	}, auditCtx)
	require.NoError(t, err)
	require.Equal(t, types.DriftStatusDrifted, drifted.DriftStatus)
	require.Len(t, drifted.DriftFields, 1)
	require.Equal(t, "max_conn", drifted.DriftFields[0].Field)
	require.EqualValues(t, 1000, drifted.DriftFields[0].Desired)
	require.EqualValues(t, 2000, drifted.DriftFields[0].Actual)

	// Repeated identical drifted observation does NOT spam duplicate drift.detected events
	_, err = svc.ReportObservedState(ctx, "mysql", first.ResourceID, &types.ReportObservedStateRequest{
		ObservedConfigs: map[string]interface{}{"name": "pay-mysql-01", "version": "8.0.36", "max_conn": 2000},
		ReportedBy:      "cloud-sync",
	})
	require.NoError(t, err)

	var driftEvtCount int64
	require.NoError(t, db.Model(&types.CMDBEvent{}).Where("event_type = ?", types.EventDriftDetected).Count(&driftEvtCount).Error)
	require.EqualValues(t, 1, driftEvtCount, "identical drifted reports must not emit duplicate drift.detected events")

	// 5. Operator updates desired state in CMDB to match actual (max_conn=2000) -> auto-reconciles & emits drift.resolved
	_, err = svc.UpsertInstanceWithMainline(ctx, "mysql", &first.ResourceID, map[string]interface{}{
		"name":     "pay-mysql-01",
		"version":  "8.0.36",
		"max_conn": 2000,
	}, &bizA, nil, auditCtx)
	require.NoError(t, err)

	driftedItems, total, err := svc.ListDrift(ctx, &types.DriftQueryParams{ModelUID: "mysql", Status: types.DriftStatusDrifted})
	require.NoError(t, err)
	require.EqualValues(t, 0, total)
	require.Empty(t, driftedItems)

	syncedItems, total, err := svc.ListDrift(ctx, &types.DriftQueryParams{ModelUID: "mysql", Status: types.DriftStatusInSync})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Equal(t, first.ResourceID, syncedItems[0].ResourceID)

	// 6. Event stream cursor polling returns exact causal sequence without gaps or duplicates
	page1, err := svc.ListEvents(ctx, &types.EventQueryParams{SinceID: 0, Limit: 2})
	require.NoError(t, err)
	require.Len(t, page1.Items, 2)
	require.True(t, page1.HasMore)

	streamAll, err := svc.ListEvents(ctx, &types.EventQueryParams{SinceID: 1, Limit: 50})
	require.NoError(t, err)
	typesSeen := make([]string, 0, len(streamAll.Items))
	for _, e := range streamAll.Items {
		typesSeen = append(typesSeen, e.EventType)
	}
	require.Equal(t, []string{
		types.EventDriftDetected,
		types.EventResourceUpdated,
		types.EventDriftResolved,
	}, typesSeen)
}

func TestP3CycleSafeImpactAnalysisIdempotentEdgesAndBusinessIsolation(t *testing.T) {
	db := setupUnifiedModelTestDB(t)
	svc := NewService(db)
	ctx := auth.WithOperator(context.Background(), "admin")

	require.NoError(t, svc.CreateModel(ctx, &types.DynamicModel{UID: "service", Name: "微服务"}))
	require.NoError(t, svc.CreateModel(ctx, &types.DynamicModel{UID: "db", Name: "数据库"}))

	// Allow service -depends_on-> db and service -depends_on-> service
	require.NoError(t, svc.CreateModelAssociation(ctx, &types.DynamicModelAssociation{
		SourceModelUID: "service",
		TargetModelUID: "db",
		AssociationUID: types.AssocDependsOn,
		Mapping:        "N:N",
	}))
	require.NoError(t, svc.CreateModelAssociation(ctx, &types.DynamicModelAssociation{
		SourceModelUID: "service",
		TargetModelUID: "service",
		AssociationUID: types.AssocDependsOn,
		Mapping:        "N:N",
	}))

	bizA := uint64(101)
	bizB := uint64(202)

	dbA, err := svc.UpsertInstanceWithMainline(ctx, "db", nil, map[string]interface{}{"name": "pay-db"}, &bizA, nil, nil)
	require.NoError(t, err)
	svcA1, err := svc.UpsertInstanceWithMainline(ctx, "service", nil, map[string]interface{}{"name": "pay-core"}, &bizA, nil, nil)
	require.NoError(t, err)
	svcA2, err := svc.UpsertInstanceWithMainline(ctx, "service", nil, map[string]interface{}{"name": "pay-gateway"}, &bizA, nil, nil)
	require.NoError(t, err)
	svcB, err := svc.UpsertInstanceWithMainline(ctx, "service", nil, map[string]interface{}{"name": "risk-secret"}, &bizB, nil, nil)
	require.NoError(t, err)

	// Mark svcA2 as drifted so impact summary reports drifted_count=1
	_, err = svc.ReportObservedState(ctx, "service", svcA2, &types.ReportObservedStateRequest{
		ObservedConfigs: map[string]interface{}{"name": "pay-gateway-drifted"},
	})
	require.NoError(t, err)

	// Self-loop must be rejected
	require.Error(t, svc.CreateRelation(ctx, svcA1, svcA1, types.AssocDependsOn))

	// Build graph with an intentional cycle: svcA2 -> svcA1 -> svcA2, svcA1 -> dbA, svcB -> dbA
	require.NoError(t, svc.CreateRelation(ctx, svcA1, dbA, types.AssocDependsOn))
	// Duplicate relation call is idempotent (no duplicate edge!)
	require.NoError(t, svc.CreateRelation(ctx, svcA1, dbA, types.AssocDependsOn))
	require.NoError(t, svc.CreateRelation(ctx, svcA2, svcA1, types.AssocDependsOn))
	require.NoError(t, svc.CreateRelation(ctx, svcA1, svcA2, types.AssocDependsOn))
	require.NoError(t, svc.CreateRelation(ctx, svcB, dbA, types.AssocDependsOn))

	var edgeCount int64
	require.NoError(t, db.Model(&types.Relation{}).Where("source_id = ? AND target_id = ?", svcA1, dbA).Count(&edgeCount).Error)
	require.EqualValues(t, 1, edgeCount, "duplicate relation calls must be deduplicated")

	// 1. Admin downstream impact from dbA terminates safely despite svcA1 <-> svcA2 cycle and sees all 3 dependents
	adminImpact, err := svc.AnalyzeImpact(ctx, "db", dbA, "downstream", 5, nil)
	require.NoError(t, err)
	require.Equal(t, 3, adminImpact.Summary.TotalImpacted)
	require.Equal(t, 2, adminImpact.Summary.MaxDepthReached)
	require.Equal(t, 1, adminImpact.Summary.DriftedCount)
	require.Equal(t, 3, adminImpact.Summary.ByModel["service"])

	// 2. Viewer scoped to Biz A sees ONLY svcA1 and svcA2 (NEVER svcB from Biz B!)
	viewerACtx := auth.WithAccessScope(ctx, auth.NewAccessScope(&auth.CurrentUser{
		UserID:   uuid.New(),
		Username: "viewer_a",
		Roles:    []string{types.AuthRoleViewer},
	}, []uint64{bizA}))

	scopedImpact, err := svc.AnalyzeImpact(viewerACtx, "db", dbA, "downstream", 5, nil)
	require.NoError(t, err)
	require.Equal(t, 2, scopedImpact.Summary.TotalImpacted)
	for _, n := range scopedImpact.ImpactedNodes {
		require.NotEqual(t, svcB, n.ResourceID, "unauthorized Biz B node must never appear in Biz A impact graph")
	}

	// 3. Viewer scoped to Biz A cannot analyze Biz B root, nor query Biz B drift/events
	_, err = svc.AnalyzeImpact(viewerACtx, "service", svcB, "both", 5, nil)
	require.True(t, apperrors.Is(err, apperrors.ErrForbidden))

	_, _, err = svc.ListDrift(viewerACtx, &types.DriftQueryParams{BusinessID: &bizB, Status: "all"})
	require.True(t, apperrors.Is(err, apperrors.ErrForbidden))

	_, err = svc.ListEvents(viewerACtx, &types.EventQueryParams{BusinessID: &bizB})
	require.True(t, apperrors.Is(err, apperrors.ErrForbidden))
}
