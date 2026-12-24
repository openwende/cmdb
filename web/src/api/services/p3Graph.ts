import axios from '../axiosInstance';
import type {
  CMDBEventView,
  CodeEnvelope_DiscoveryReportResult,
  CodeEnvelope_EventStreamResponse,
  CodeEnvelope_ImpactAnalysisResult,
  DiscoveryReportRequest,
  DiscoveryReportResult,
  DriftFieldDiff,
  EventStreamResponse,
  ImpactAnalysisNode,
  ImpactAnalysisResult,
  ImpactAnalysisSummary,
  ListEnvelope_ResourceDriftItem,
  ReportObservedStateRequest,
  ResourceDriftItem,
  TopologyGraphEdge,
} from '../generated/schema';

export type {
  CMDBEventView,
  DiscoveryReportRequest,
  DiscoveryReportResult,
  DriftFieldDiff,
  EventStreamResponse,
  ImpactAnalysisNode,
  ImpactAnalysisResult,
  ImpactAnalysisSummary,
  ReportObservedStateRequest,
  ResourceDriftItem,
  TopologyGraphEdge,
};

export type ImpactDirection = 'downstream' | 'upstream' | 'both';
export type DriftStatusFilter = 'drifted' | 'in_sync' | 'unknown' | 'all';

export interface AnalyzeImpactParams {
  direction?: ImpactDirection;
  max_depth?: number;
  association_uids?: string;
}

export interface ListDriftParams {
  model_uid?: string;
  business_id?: number;
  status?: DriftStatusFilter;
  page?: number;
  page_size?: number;
}

export interface ListEventsParams {
  since_id?: number;
  event_type?: string;
  model_uid?: string;
  resource_id?: number;
  business_id?: number;
  limit?: number;
}

export const analyzeInstanceImpact = (
  modelUID: string,
  resourceID: string | number,
  params?: AnalyzeImpactParams,
): Promise<CodeEnvelope_ImpactAnalysisResult> => {
  return axios.get(
    `/v1/dynamic-models/${encodeURIComponent(modelUID)}/instances/${encodeURIComponent(String(resourceID))}/impact`,
    { params },
  );
};

export const reportInstanceObservedState = (
  modelUID: string,
  resourceID: string | number,
  payload: ReportObservedStateRequest,
): Promise<CodeEnvelope_DiscoveryReportResult> => {
  return axios.post(
    `/v1/dynamic-models/${encodeURIComponent(modelUID)}/instances/${encodeURIComponent(String(resourceID))}/observed-state`,
    payload,
  );
};

export const listResourceDrift = (
  params?: ListDriftParams,
): Promise<ListEnvelope_ResourceDriftItem> => {
  return axios.get('/v1/drift', { params });
};

export const listDomainEvents = (
  params?: ListEventsParams,
): Promise<CodeEnvelope_EventStreamResponse> => {
  return axios.get('/v1/events', { params });
};
