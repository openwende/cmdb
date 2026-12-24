package dynamic_model

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/openwende/cmdb/server/internal/auth"
	"github.com/openwende/cmdb/server/internal/types"
	"github.com/openwende/cmdb/server/pkg/apperrors"
)

// GraphEventsDriftService provides Layer-1 impact analysis, desired-vs-actual drift
// reconciliation, idempotent discovery ingest, and the append-only CMDB event stream (P3 / ADR-2).
type GraphEventsDriftService interface {
	AnalyzeImpact(ctx context.Context, modelUID string, startID uint64, direction string, maxDepth int, associationUIDs []string) (*types.ImpactAnalysisResult, error)
	ReportObservedState(ctx context.Context, modelUID string, resourceID uint64, req *types.ReportObservedStateRequest) (*types.DiscoveryReportResult, error)
	ReportDiscovery(ctx context.Context, req *types.DiscoveryReportRequest, auditCtx *AuditContext) (*types.DiscoveryReportResult, error)
	ListDrift(ctx context.Context, params *types.DriftQueryParams) ([]types.ResourceDriftItem, int64, error)
	ListEvents(ctx context.Context, params *types.EventQueryParams) (*types.EventStreamResponse, error)
}

func actorFromContext(ctx context.Context, fallback string) string {
	if op := strings.TrimSpace(auth.OperatorFromContext(ctx)); op != "" {
		return op
	}
	if fb := strings.TrimSpace(fallback); fb != "" {
		return fb
	}
	return "system"
}

func (s *service) emitEvent(
	tx *gorm.DB,
	eventType string,
	modelUID string,
	resourceID uint64,
	businessID uint64,
	actor string,
	summary string,
	payload map[string]interface{},
) error {
	if tx == nil || !tx.Migrator().HasTable("cmdb_events") {
		return nil
	}
	if strings.TrimSpace(actor) == "" {
		actor = "system"
	}
	var bizPtr *uint64
	if businessID != 0 {
		v := businessID
		bizPtr = &v
	}
	evt := &types.CMDBEvent{
		EventType:  eventType,
		ModelUID:   modelUID,
		ResourceID: resourceID,
		BusinessID: bizPtr,
		Actor:      actor,
		Summary:    summary,
		Payload:    marshalJSON(payload),
		OccurredAt: time.Now(),
	}
	return tx.Create(evt).Error
}

// computeDriftDiffs compares every collector-observed key against CMDB desired configs.
// Internal metadata keys (business_id) are skipped. Numeric values are normalized via
// JSON round-trip so int(8) and float64(8) compare equal.
func computeDriftDiffs(desired, observed map[string]interface{}) []types.DriftFieldDiff {
	if len(observed) == 0 {
		return []types.DriftFieldDiff{}
	}
	keys := make([]string, 0, len(observed))
	for k := range observed {
		if k == "business_id" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)

	diffs := make([]types.DriftFieldDiff, 0)
	for _, k := range keys {
		actualVal := normalizeJSONValue(observed[k])
		desiredVal, exists := desired[k]
		if exists {
			desiredVal = normalizeJSONValue(desiredVal)
		}
		if !exists || !canonicalJSONEqual(desiredVal, actualVal) {
			diffs = append(diffs, types.DriftFieldDiff{
				Field:   k,
				Desired: desiredVal,
				Actual:  actualVal,
			})
		}
	}
	return diffs
}

func normalizeJSONValue(v interface{}) interface{} {
	if v == nil {
		return nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return v
	}
	var out interface{}
	if err := json.Unmarshal(raw, &out); err != nil {
		return v
	}
	return out
}

func canonicalJSONEqual(a, b interface{}) bool {
	ja, errA := json.Marshal(a)
	jb, errB := json.Marshal(b)
	if errA != nil || errB != nil {
		return fmt.Sprint(a) == fmt.Sprint(b)
	}
	return string(ja) == string(jb)
}

func decodeDriftFields(raw datatypes.JSON) []types.DriftFieldDiff {
	if len(raw) == 0 || string(raw) == "null" {
		return []types.DriftFieldDiff{}
	}
	var diffs []types.DriftFieldDiff
	if err := json.Unmarshal(raw, &diffs); err != nil || diffs == nil {
		return []types.DriftFieldDiff{}
	}
	return diffs
}

func (s *service) reconcileStateTx(
	tx *gorm.DB,
	res *types.Resource,
	bizID uint64,
	desired map[string]interface{},
	observed map[string]interface{},
	metrics map[string]interface{},
	healthStatus *int,
	reportedBy string,
	actor string,
) (string, []types.DriftFieldDiff, time.Time, error) {
	now := time.Now()
	diffs := computeDriftDiffs(desired, observed)
	status := types.DriftStatusInSync
	if len(diffs) > 0 {
		status = types.DriftStatusDrifted
	}
	diffsJSON, err := json.Marshal(diffs)
	if err != nil {
		return "", nil, now, err
	}

	var prev types.ResourceState
	hasPrev := tx.Where("resource_id = ?", res.ID).First(&prev).Error == nil

	resolvedHealth := 0
	if healthStatus != nil {
		resolvedHealth = *healthStatus
	} else if hasPrev {
		resolvedHealth = prev.HealthStatus
	} else if status == types.DriftStatusDrifted {
		resolvedHealth = 1 // Warn when drifted and caller didn't force health_status
	}

	metricsJSON := prev.Metrics
	if metrics != nil {
		metricsJSON = marshalJSON(metrics)
	}
	if len(metricsJSON) == 0 {
		metricsJSON = datatypes.JSON("{}")
	}

	reporter := strings.TrimSpace(reportedBy)
	if reporter == "" && hasPrev {
		reporter = prev.ReportedBy
	}
	if reporter == "" {
		reporter = actor
	}

	state := &types.ResourceState{
		ResourceID:      res.ID,
		LastCheckTime:   now,
		HealthStatus:    resolvedHealth,
		Metrics:         metricsJSON,
		ObservedConfigs: marshalJSON(observed),
		DriftStatus:     status,
		DriftFields:     datatypes.JSON(diffsJSON),
		ReportedBy:      reporter,
		UpdatedAt:       now,
	}

	if err := tx.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "resource_id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"last_check_time", "health_status", "metrics",
			"observed_configs", "drift_status", "drift_fields",
			"reported_by", "updated_at",
		}),
	}).Create(state).Error; err != nil {
		return "", nil, now, err
	}

	prevStatus := types.DriftStatusUnknown
	prevDiffsStr := "[]"
	if hasPrev {
		prevStatus = prev.DriftStatus
		if len(prev.DriftFields) > 0 {
			prevDiffsStr = string(prev.DriftFields)
		}
	}

	switch {
	case status == types.DriftStatusDrifted && (prevStatus != types.DriftStatusDrifted || prevDiffsStr != string(diffsJSON)):
		if err := s.emitEvent(tx, types.EventDriftDetected, res.ModelUID, res.ID, bizID, actor,
			fmt.Sprintf("资源 %s(%s) 检测到 %d 项配置漂移", res.Name, res.ModelUID, len(diffs)),
			map[string]interface{}{
				"resource_name": res.Name,
				"drift_status":  status,
				"drift_fields":  diffs,
				"reported_by":   reporter,
			},
		); err != nil {
			return "", nil, now, err
		}
	case status == types.DriftStatusInSync && prevStatus == types.DriftStatusDrifted:
		if err := s.emitEvent(tx, types.EventDriftResolved, res.ModelUID, res.ID, bizID, actor,
			fmt.Sprintf("资源 %s(%s) 配置漂移已收敛一致", res.Name, res.ModelUID),
			map[string]interface{}{
				"resource_name": res.Name,
				"drift_status":  status,
				"reported_by":   reporter,
			},
		); err != nil {
			return "", nil, now, err
		}
	}

	return status, diffs, now, nil
}

// ReportObservedState records collector-observed actual configs for an existing resource
// and reconciles them against desired state (resources.configs).
func (s *service) ReportObservedState(
	ctx context.Context,
	modelUID string,
	resourceID uint64,
	req *types.ReportObservedStateRequest,
) (*types.DiscoveryReportResult, error) {
	if req == nil || len(req.ObservedConfigs) == 0 {
		return nil, fmt.Errorf("observed_configs is required")
	}

	res, err := s.getResourceByModel(ctx, modelUID, resourceID, false)
	if err != nil {
		return nil, err
	}
	bizID, err := s.resolveResourceBusinessID(ctx, s.db, res)
	if err != nil {
		return nil, err
	}
	if scope := auth.EffectiveScope(ctx); !scope.IsUnrestricted() && bizID != 0 && !scope.CanWriteBusiness(bizID) {
		return nil, apperrors.Wrap(apperrors.ErrForbidden, "FORBIDDEN", "no write access to business resource")
	}

	desired := decodeJSONObject(res.Configs)
	if desired == nil {
		desired = map[string]interface{}{}
	}
	actor := actorFromContext(ctx, req.ReportedBy)

	var (
		status    string
		diffs     []types.DriftFieldDiff
		checkedAt time.Time
	)
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var txErr error
		status, diffs, checkedAt, txErr = s.reconcileStateTx(
			tx, res, bizID, desired, req.ObservedConfigs, req.Metrics, req.HealthStatus, req.ReportedBy, actor,
		)
		return txErr
	})
	if err != nil {
		return nil, err
	}

	extKey := ""
	if res.ExternalKey != nil {
		extKey = *res.ExternalKey
	}
	return &types.DiscoveryReportResult{
		ResourceID:    res.ID,
		ModelUID:      res.ModelUID,
		ExternalKey:   extKey,
		Created:       false,
		DriftStatus:   status,
		DriftFields:   diffs,
		LastCheckTime: checkedAt,
	}, nil
}

// ReportDiscovery performs strong-identity idempotent ingestion keyed by (model_uid, external_key).
// Existing resources are reconciled without overwriting desired configs; new resources can be
// auto-created with desired = observed when auto_create=true.
func (s *service) ReportDiscovery(
	ctx context.Context,
	req *types.DiscoveryReportRequest,
	auditCtx *AuditContext,
) (*types.DiscoveryReportResult, error) {
	if req == nil {
		return nil, fmt.Errorf("request is required")
	}
	modelUID := strings.TrimSpace(req.ModelUID)
	extKey := strings.TrimSpace(req.ExternalKey)
	if modelUID == "" || extKey == "" {
		return nil, fmt.Errorf("model_uid and external_key are required")
	}
	if len(req.ObservedConfigs) == 0 {
		return nil, fmt.Errorf("observed_configs is required")
	}

	scope := auth.EffectiveScope(ctx)
	var reqBizID uint64
	if req.BusinessID != nil && *req.BusinessID != 0 {
		reqBizID = *req.BusinessID
	} else if parsed := parseBusinessID(req.ObservedConfigs["business_id"]); parsed != 0 {
		reqBizID = parsed
	}
	if reqBizID != 0 && !scope.CanWriteBusiness(reqBizID) {
		return nil, apperrors.Wrap(apperrors.ErrForbidden, "FORBIDDEN", "no write access to business")
	}

	model, err := s.modelCache.Get(modelUID)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, NewModelNotFoundError(modelUID)
		}
		return nil, err
	}
	if model.IsPaused {
		return nil, fmt.Errorf("模型 %s 已停用", modelUID)
	}

	attributes, err := s.attrCache.Get(modelUID)
	if err != nil {
		return nil, err
	}

	actor := actorFromContext(ctx, req.ReportedBy)
	if auditCtx != nil && strings.TrimSpace(auditCtx.UserID) != "" {
		actor = auditCtx.UserID
	}

	var result *types.DiscoveryReportResult
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing types.Resource
		findErr := tx.Where("model_uid = ? AND external_key = ? AND deleted_at IS NULL", modelUID, extKey).
			First(&existing).Error

		switch {
		case findErr == nil:
			existingBizID, bizErr := s.resolveResourceBusinessID(ctx, tx, &existing)
			if bizErr != nil {
				return bizErr
			}
			if existingBizID != 0 && !scope.CanWriteBusiness(existingBizID) {
				return apperrors.Wrap(apperrors.ErrForbidden, "FORBIDDEN", "no write access to business resource")
			}
			desired := decodeJSONObject(existing.Configs)
			if desired == nil {
				desired = map[string]interface{}{}
			}
			status, diffs, checkedAt, recErr := s.reconcileStateTx(
				tx, &existing, existingBizID, desired, req.ObservedConfigs, req.Metrics, req.HealthStatus, req.ReportedBy, actor,
			)
			if recErr != nil {
				return recErr
			}
			result = &types.DiscoveryReportResult{
				ResourceID:    existing.ID,
				ModelUID:      existing.ModelUID,
				ExternalKey:   extKey,
				Created:       false,
				DriftStatus:   status,
				DriftFields:   diffs,
				LastCheckTime: checkedAt,
			}
			return nil

		case findErr != gorm.ErrRecordNotFound:
			return findErr
		}

		// Resource not yet present
		if !req.AutoCreate {
			return apperrors.NotFoundError("resource", modelUID+":"+extKey)
		}

		seedData := make(map[string]interface{}, len(req.ObservedConfigs)+2)
		for k, v := range req.ObservedConfigs {
			seedData[k] = v
		}
		if strings.TrimSpace(req.Name) != "" {
			seedData["name"] = strings.TrimSpace(req.Name)
		}
		if reqBizID != 0 {
			seedData["business_id"] = reqBizID
		}

		validatedData, valErr := NewValidator(attributes).ValidateData(seedData)
		if valErr != nil {
			return valErr
		}
		configData, stateData := SplitDataByCategory(validatedData, attributes)
		if reqBizID != 0 {
			configData["business_id"] = reqBizID
		}

		mergedMetrics := make(map[string]interface{})
		for k, v := range stateData {
			mergedMetrics[k] = v
		}
		for k, v := range req.Metrics {
			mergedMetrics[k] = v
		}

		extKeyCopy := extKey
		res := &types.Resource{
			ModelUID:    modelUID,
			ExternalKey: &extKeyCopy,
			Name:        getResourceName(configData),
			Configs:     marshalJSON(configData),
		}
		if createErr := tx.Create(res).Error; createErr != nil {
			return ParseDBError(createErr, modelUID)
		}
		if auditCtx != nil {
			if histErr := s.recordHistory(tx, res.ID, modelUID, "create", res.Name, nil, res.Configs, auditCtx); histErr != nil {
				return histErr
			}
		}

		status, diffs, checkedAt, recErr := s.reconcileStateTx(
			tx, res, reqBizID, configData, req.ObservedConfigs, mergedMetrics, req.HealthStatus, req.ReportedBy, actor,
		)
		if recErr != nil {
			return recErr
		}

		if evtErr := s.emitEvent(tx, types.EventResourceDiscovered, modelUID, res.ID, reqBizID, actor,
			fmt.Sprintf("自动发现创建资源 %s(%s, key=%s)", res.Name, modelUID, extKey),
			map[string]interface{}{
				"external_key": extKey,
				"name":         res.Name,
				"drift_status": status,
				"reported_by":  req.ReportedBy,
			},
		); evtErr != nil {
			return evtErr
		}

		result = &types.DiscoveryReportResult{
			ResourceID:    res.ID,
			ModelUID:      res.ModelUID,
			ExternalKey:   extKey,
			Created:       true,
			DriftStatus:   status,
			DriftFields:   diffs,
			LastCheckTime: checkedAt,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// AnalyzeImpact performs cycle-safe, ADR-5 business-scoped BFS traversal over Layer-1 relations.
// direction:
//   - "downstream" (default): follows incoming relations (target_id -> source_id), showing dependents impacted if root changes/fails.
//   - "upstream": follows outgoing relations (source_id -> target_id), showing dependencies root relies on.
//   - "both": traverses both directions.
func (s *service) AnalyzeImpact(
	ctx context.Context,
	modelUID string,
	startID uint64,
	direction string,
	maxDepth int,
	associationUIDs []string,
) (*types.ImpactAnalysisResult, error) {
	dir := strings.ToLower(strings.TrimSpace(direction))
	if dir == "" {
		dir = "downstream"
	}
	if dir != "downstream" && dir != "upstream" && dir != "both" {
		return nil, fmt.Errorf("invalid direction %q: must be downstream, upstream, or both", direction)
	}
	if maxDepth <= 0 {
		maxDepth = 5
	}
	if maxDepth > 10 {
		maxDepth = 10
	}

	rootRes, err := s.getResourceByModel(ctx, modelUID, startID, false)
	if err != nil {
		return nil, err
	}
	scope := auth.EffectiveScope(ctx)

	assocFilter := make(map[string]struct{}, len(associationUIDs))
	for _, a := range associationUIDs {
		if trimmed := strings.TrimSpace(a); trimmed != "" {
			assocFilter[trimmed] = struct{}{}
		}
	}

	type bfsItem struct {
		id         uint64
		depth      int
		path       []uint64
		assocChain []string
	}

	visited := map[uint64]bool{rootRes.ID: true}
	reachedMeta := map[uint64]bfsItem{
		rootRes.ID: {id: rootRes.ID, depth: 0, path: []uint64{rootRes.ID}, assocChain: []string{}},
	}
	resourceByID := map[uint64]types.Resource{rootRes.ID: *rootRes}
	visibleBizByID := map[uint64]uint64{}
	if rootBizID, bErr := s.resolveResourceBusinessID(ctx, s.db, rootRes); bErr == nil {
		visibleBizByID[rootRes.ID] = rootBizID
	}

	frontier := []bfsItem{reachedMeta[rootRes.ID]}
	collectedEdges := map[uint64]topologyEdgeRow{}

	for depth := 0; depth < maxDepth && len(frontier) > 0; depth++ {
		frontierIDs := make([]uint64, len(frontier))
		frontierByID := make(map[uint64]bfsItem, len(frontier))
		for i, item := range frontier {
			frontierIDs[i] = item.id
			frontierByID[item.id] = item
		}

		q := s.db.WithContext(ctx).
			Table("relations AS r").
			Select(`
				r.id,
				r.source_id,
				r.target_id,
				r.source_model_uid,
				r.target_model_uid,
				r.association_uid,
				COALESCE(at.name, r.association_uid) AS association_name,
				r.properties
			`).
			Joins("LEFT JOIN association_types AS at ON at.uid = r.association_uid")

		switch dir {
		case "downstream":
			q = q.Where("r.target_id IN ?", frontierIDs)
		case "upstream":
			q = q.Where("r.source_id IN ?", frontierIDs)
		case "both":
			q = q.Where("r.source_id IN ? OR r.target_id IN ?", frontierIDs, frontierIDs)
		}
		if len(assocFilter) > 0 {
			q = q.Where("r.association_uid IN ?", associationUIDs)
		}

		var edgeRows []topologyEdgeRow
		if err := q.Order("r.id ASC").Scan(&edgeRows).Error; err != nil {
			return nil, err
		}
		if len(edgeRows) == 0 {
			break
		}

		// Collect candidate neighbor IDs not yet visited
		candidateSet := make(map[uint64]struct{})
		for _, e := range edgeRows {
			if _, ok := frontierByID[e.SourceID]; ok && (dir == "upstream" || dir == "both") && !visited[e.TargetID] {
				candidateSet[e.TargetID] = struct{}{}
			}
			if _, ok := frontierByID[e.TargetID]; ok && (dir == "downstream" || dir == "both") && !visited[e.SourceID] {
				candidateSet[e.SourceID] = struct{}{}
			}
		}

		candidateIDs := make([]uint64, 0, len(candidateSet))
		for id := range candidateSet {
			candidateIDs = append(candidateIDs, id)
		}

		allowedNeighbors := make(map[uint64]types.Resource)
		if len(candidateIDs) > 0 {
			var candidates []types.Resource
			if err := s.db.WithContext(ctx).Where("id IN ? AND deleted_at IS NULL", candidateIDs).Find(&candidates).Error; err != nil {
				return nil, err
			}
			bizMap, err := s.resolveResourceBusinessIDs(ctx, candidates)
			if err != nil {
				return nil, err
			}
			for _, cand := range candidates {
				bizID := bizMap[cand.ID]
				if !scope.IsUnrestricted() && bizID != 0 && !scope.CanReadBusiness(bizID) {
					continue
				}
				allowedNeighbors[cand.ID] = cand
				resourceByID[cand.ID] = cand
				visibleBizByID[cand.ID] = bizID
			}
		}

		var nextFrontier []bfsItem
		for _, e := range edgeRows {
			tryExpand := func(fromID, toID uint64) {
				parent, ok := frontierByID[fromID]
				if !ok {
					return
				}
				if _, isVisible := resourceByID[toID]; !isVisible {
					return
				}
				collectedEdges[e.ID] = e
				if visited[toID] {
					return
				}
				if _, ok := allowedNeighbors[toID]; !ok {
					return
				}
				visited[toID] = true
				newPath := append(append([]uint64{}, parent.path...), toID)
				newChain := append(append([]string{}, parent.assocChain...), e.AssociationUID)
				nextItem := bfsItem{
					id:         toID,
					depth:      parent.depth + 1,
					path:       newPath,
					assocChain: newChain,
				}
				reachedMeta[toID] = nextItem
				nextFrontier = append(nextFrontier, nextItem)
			}

			if dir == "upstream" || dir == "both" {
				tryExpand(e.SourceID, e.TargetID)
			}
			if dir == "downstream" || dir == "both" {
				tryExpand(e.TargetID, e.SourceID)
			}
		}
		frontier = nextFrontier
	}

	// Batch-load resource_states to include drift_status & health_status on every node
	allIDs := make([]uint64, 0, len(reachedMeta))
	for id := range reachedMeta {
		allIDs = append(allIDs, id)
	}
	stateByID := make(map[uint64]types.ResourceState)
	if len(allIDs) > 0 && s.db.Migrator().HasTable("resource_states") {
		var states []types.ResourceState
		if err := s.db.WithContext(ctx).Where("resource_id IN ?", allIDs).Find(&states).Error; err == nil {
			for _, st := range states {
				stateByID[st.ResourceID] = st
			}
		}
	}

	toNode := func(id uint64) types.ImpactAnalysisNode {
		res := resourceByID[id]
		meta := reachedMeta[id]
		st, hasState := stateByID[id]
		drift := types.DriftStatusUnknown
		health := 0
		if hasState {
			if st.DriftStatus != "" {
				drift = st.DriftStatus
			}
			health = st.HealthStatus
		}
		var bizPtr *uint64
		if bizID := visibleBizByID[id]; bizID != 0 {
			v := bizID
			bizPtr = &v
		}
		extKey := ""
		if res.ExternalKey != nil {
			extKey = *res.ExternalKey
		}
		return types.ImpactAnalysisNode{
			ResourceID:       res.ID,
			ModelUID:         res.ModelUID,
			ExternalKey:      extKey,
			Name:             res.Name,
			BusinessID:       bizPtr,
			Depth:            meta.depth,
			Path:             meta.path,
			AssociationChain: meta.assocChain,
			DriftStatus:      drift,
			HealthStatus:     health,
			IsRoot:           res.ID == rootRes.ID,
		}
	}

	rootNode := toNode(rootRes.ID)
	impacted := make([]types.ImpactAnalysisNode, 0, len(reachedMeta)-1)
	byModel := make(map[string]int)
	maxDepthReached := 0
	driftedCount := 0

	for id := range reachedMeta {
		if id == rootRes.ID {
			continue
		}
		node := toNode(id)
		impacted = append(impacted, node)
		byModel[node.ModelUID]++
		if node.Depth > maxDepthReached {
			maxDepthReached = node.Depth
		}
		if node.DriftStatus == types.DriftStatusDrifted {
			driftedCount++
		}
	}

	sort.Slice(impacted, func(i, j int) bool {
		if impacted[i].Depth == impacted[j].Depth {
			return impacted[i].ResourceID < impacted[j].ResourceID
		}
		return impacted[i].Depth < impacted[j].Depth
	})

	edges := make([]types.TopologyGraphEdge, 0, len(collectedEdges))
	for _, row := range collectedEdges {
		if _, okA := reachedMeta[row.SourceID]; !okA {
			continue
		}
		if _, okB := reachedMeta[row.TargetID]; !okB {
			continue
		}
		edges = append(edges, types.TopologyGraphEdge{
			ID:              row.ID,
			SourceID:        row.SourceID,
			TargetID:        row.TargetID,
			SourceModelUID:  row.SourceModelUID,
			TargetModelUID:  row.TargetModelUID,
			AssociationUID:  row.AssociationUID,
			AssociationName: row.AssociationName,
			Properties:      decodeJSONObject(row.Properties),
		})
	}
	sort.Slice(edges, func(i, j int) bool { return edges[i].ID < edges[j].ID })

	return &types.ImpactAnalysisResult{
		Root:          rootNode,
		Direction:     dir,
		MaxDepth:      maxDepth,
		ImpactedNodes: impacted,
		Edges:         edges,
		Summary: types.ImpactAnalysisSummary{
			TotalImpacted:   len(impacted),
			MaxDepthReached: maxDepthReached,
			DriftedCount:    driftedCount,
			ByModel:         byModel,
		},
	}, nil
}

// ListDrift returns resources filtered by desired-vs-actual reconciliation status within caller's ADR-5 scope.
func (s *service) ListDrift(ctx context.Context, params *types.DriftQueryParams) ([]types.ResourceDriftItem, int64, error) {
	if params == nil {
		params = &types.DriftQueryParams{}
	}
	page := params.Page
	if page < 1 {
		page = 1
	}
	pageSize := params.PageSize
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	statusFilter := strings.ToLower(strings.TrimSpace(params.Status))
	if statusFilter == "" {
		statusFilter = types.DriftStatusDrifted
	}

	scope := auth.EffectiveScope(ctx)
	if !scope.IsUnrestricted() && params.BusinessID != nil && *params.BusinessID != 0 {
		if !scope.CanReadBusiness(*params.BusinessID) {
			return nil, 0, apperrors.Wrap(apperrors.ErrForbidden, "FORBIDDEN", "no access to business")
		}
	}

	q := s.db.WithContext(ctx).Model(&types.Resource{}).Where("deleted_at IS NULL")
	if modelUID := strings.TrimSpace(params.ModelUID); modelUID != "" {
		q = q.Where("model_uid = ?", modelUID)
	}

	var resources []types.Resource
	if err := q.Order("id DESC").Find(&resources).Error; err != nil {
		return nil, 0, err
	}
	if len(resources) == 0 {
		return []types.ResourceDriftItem{}, 0, nil
	}

	bizMap, err := s.resolveResourceBusinessIDs(ctx, resources)
	if err != nil {
		return nil, 0, err
	}

	ids := make([]uint64, len(resources))
	for i, r := range resources {
		ids[i] = r.ID
	}
	stateByID := make(map[uint64]types.ResourceState)
	if s.db.Migrator().HasTable("resource_states") {
		var states []types.ResourceState
		if err := s.db.WithContext(ctx).Where("resource_id IN ?", ids).Find(&states).Error; err != nil {
			return nil, 0, err
		}
		for _, st := range states {
			stateByID[st.ResourceID] = st
		}
	}

	matched := make([]types.ResourceDriftItem, 0)
	for _, r := range resources {
		bizID := bizMap[r.ID]
		if !scope.IsUnrestricted() && bizID != 0 && !scope.CanReadBusiness(bizID) {
			continue
		}
		if params.BusinessID != nil && *params.BusinessID != 0 && bizID != *params.BusinessID {
			continue
		}

		st, hasState := stateByID[r.ID]
		driftStatus := types.DriftStatusUnknown
		health := 0
		var diffs []types.DriftFieldDiff
		var observed map[string]interface{}
		var reportedBy string
		var lastCheck *time.Time
		if hasState {
			if st.DriftStatus != "" {
				driftStatus = st.DriftStatus
			}
			health = st.HealthStatus
			diffs = decodeDriftFields(st.DriftFields)
			observed = decodeJSONObject(st.ObservedConfigs)
			reportedBy = st.ReportedBy
			if !st.LastCheckTime.IsZero() {
				t := st.LastCheckTime
				lastCheck = &t
			}
		} else {
			diffs = []types.DriftFieldDiff{}
		}

		if statusFilter != "all" && driftStatus != statusFilter {
			continue
		}

		var bizPtr *uint64
		if bizID != 0 {
			v := bizID
			bizPtr = &v
		}
		extKey := ""
		if r.ExternalKey != nil {
			extKey = *r.ExternalKey
		}

		matched = append(matched, types.ResourceDriftItem{
			ResourceID:      r.ID,
			ModelUID:        r.ModelUID,
			ExternalKey:     extKey,
			Name:            r.Name,
			BusinessID:      bizPtr,
			DriftStatus:     driftStatus,
			HealthStatus:    health,
			DriftFields:     diffs,
			DesiredConfigs:  decodeJSONObject(r.Configs),
			ObservedConfigs: observed,
			ReportedBy:      reportedBy,
			LastCheckTime:   lastCheck,
		})
	}

	total := int64(len(matched))
	offset := (page - 1) * pageSize
	if offset >= len(matched) {
		return []types.ResourceDriftItem{}, total, nil
	}
	end := offset + pageSize
	if end > len(matched) {
		end = len(matched)
	}
	return matched[offset:end], total, nil
}

// ListEvents queries the append-only cmdb_events stream with cursor pagination and ADR-5 scope filtering.
func (s *service) ListEvents(ctx context.Context, params *types.EventQueryParams) (*types.EventStreamResponse, error) {
	if params == nil {
		params = &types.EventQueryParams{}
	}
	limit := params.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}

	scope := auth.EffectiveScope(ctx)
	if !scope.IsUnrestricted() && params.BusinessID != nil && *params.BusinessID != 0 {
		if !scope.CanReadBusiness(*params.BusinessID) {
			return nil, apperrors.Wrap(apperrors.ErrForbidden, "FORBIDDEN", "no access to business")
		}
	}

	if !s.db.Migrator().HasTable("cmdb_events") {
		return &types.EventStreamResponse{Items: []types.CMDBEventView{}, NextCursor: params.SinceID}, nil
	}

	q := s.db.WithContext(ctx).Model(&types.CMDBEvent{})
	if !scope.IsUnrestricted() {
		allowed := scope.AllowedBusinessIDs()
		if len(allowed) == 0 {
			q = q.Where("business_id IS NULL")
		} else {
			q = q.Where("business_id IS NULL OR business_id IN ?", allowed)
		}
	}

	if params.SinceID > 0 {
		q = q.Where("id > ?", params.SinceID)
	}
	if et := strings.TrimSpace(params.EventType); et != "" {
		q = q.Where("event_type = ?", et)
	}
	if m := strings.TrimSpace(params.ModelUID); m != "" {
		q = q.Where("model_uid = ?", m)
	}
	if params.ResourceID > 0 {
		q = q.Where("resource_id = ?", params.ResourceID)
	}
	if params.BusinessID != nil && *params.BusinessID != 0 {
		q = q.Where("business_id = ?", *params.BusinessID)
	}

	order := "id DESC"
	if params.SinceID > 0 {
		order = "id ASC"
	}

	var rows []types.CMDBEvent
	if err := q.Order(order).Limit(limit + 1).Find(&rows).Error; err != nil {
		return nil, err
	}

	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}

	items := make([]types.CMDBEventView, 0, len(rows))
	nextCursor := params.SinceID
	for _, row := range rows {
		if row.ID > nextCursor {
			nextCursor = row.ID
		}
		items = append(items, types.CMDBEventView{
			ID:         row.ID,
			EventType:  row.EventType,
			ModelUID:   row.ModelUID,
			ResourceID: row.ResourceID,
			BusinessID: row.BusinessID,
			Actor:      row.Actor,
			Summary:    row.Summary,
			Payload:    decodeJSONObject(row.Payload),
			OccurredAt: row.OccurredAt,
		})
	}

	return &types.EventStreamResponse{
		Items:      items,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}, nil
}
