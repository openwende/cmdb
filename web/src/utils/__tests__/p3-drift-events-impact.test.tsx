import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';

import enUS from '@/locales/en-US.json';
import zhCN from '@/locales/zh-CN.json';
import DriftReconciliationPage from '@/pages/Analysis/Drift';
import EventStreamPage from '@/pages/Analysis/Events';
import ImpactAnalysisPanel from '@/pages/Resource/Model/components/ImpactAnalysisPanel';

beforeAll(() => {
  Object.defineProperty(window, 'matchMedia', {
    writable: true,
    value: (query: string) => ({
      matches: false,
      media: query,
      onchange: null,
      addListener: () => {},
      removeListener: () => {},
      addEventListener: () => {},
      removeEventListener: () => {},
      dispatchEvent: () => false,
    }),
  });
});

const mockAnalyzeInstanceImpact = vi.fn();
const mockListResourceDrift = vi.fn();
const mockListDomainEvents = vi.fn();
const mockListDynamicModels = vi.fn();
const mockGetBusinessList = vi.fn();

vi.mock('@/api/services/p3Graph', () => ({
  analyzeInstanceImpact: (...args: unknown[]) => mockAnalyzeInstanceImpact(...args),
  listResourceDrift: (...args: unknown[]) => mockListResourceDrift(...args),
  listDomainEvents: (...args: unknown[]) => mockListDomainEvents(...args),
}));

vi.mock('@/api/services/model', () => ({
  listDynamicModels: (...args: unknown[]) => mockListDynamicModels(...args),
}));

vi.mock('@/api/services/resource', () => ({
  getBusinessList: (...args: unknown[]) => mockGetBusinessList(...args),
}));

const resolveKey = (source: Record<string, unknown>, key: string): string | undefined => {
  const parts = key.split('.');
  let current: unknown = source;
  for (const part of parts) {
    if (!current || typeof current !== 'object' || !(part in current)) {
      return undefined;
    }
    current = (current as Record<string, unknown>)[part];
  }
  return typeof current === 'string' ? current : undefined;
};

const i18nMock = {
  t: (key: string, params?: Record<string, unknown>) => {
    const template = resolveKey(zhCN as unknown as Record<string, unknown>, key);
    if (!template) {
      return typeof params?.defaultValue === 'string' ? params.defaultValue : key;
    }
    if (!params) {
      return template;
    }
    return template.replace(/\{\{(\w+)\}\}/g, (_match, name: string) =>
      params[name] !== undefined ? String(params[name]) : '',
    );
  },
};

vi.mock('react-i18next', () => ({
  useTranslation: () => i18nMock,
}));

const collectKeys = (value: unknown, prefix = ''): string[] =>
  value && typeof value === 'object'
    ? Object.entries(value).flatMap(([key, child]) =>
        collectKeys(child, prefix ? `${prefix}.${key}` : key),
      )
    : [prefix];

describe('P3 visualization i18n completeness', () => {
  it('keeps zh-CN and en-US keys aligned for P3 routes, impact, drift, and events', () => {
    expect(zhCN.routes.driftReconciliation).toBeTruthy();
    expect(enUS.routes.driftReconciliation).toBeTruthy();
    expect(zhCN.routes.eventStream).toBeTruthy();
    expect(enUS.routes.eventStream).toBeTruthy();

    expect(collectKeys(enUS.resource.model.impact).sort()).toEqual(
      collectKeys(zhCN.resource.model.impact).sort(),
    );
    expect(collectKeys(enUS.analysis.drift).sort()).toEqual(
      collectKeys(zhCN.analysis.drift).sort(),
    );
    expect(collectKeys(enUS.analysis.events).sort()).toEqual(
      collectKeys(zhCN.analysis.events).sort(),
    );
  });
});

describe('P3 frontend visualization views', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockListDynamicModels.mockResolvedValue([
      {
        id: 1,
        uid: 'service',
        name: '应用服务',
        classification: 'business',
        icon: '',
        is_builtin: false,
        is_mainline: false,
        mainline_scope: 'none',
        is_topology_builtin: false,
        is_paused: false,
        description: '',
        unique_fields: null,
        created_at: '2026-12-24T00:00:00Z',
        updated_at: '2026-12-24T00:00:00Z',
      },
      {
        id: 2,
        uid: 'database',
        name: '数据库',
        classification: 'resource',
        icon: '',
        is_builtin: false,
        is_mainline: false,
        mainline_scope: 'none',
        is_topology_builtin: false,
        is_paused: false,
        description: '',
        unique_fields: null,
        created_at: '2026-12-24T00:00:00Z',
        updated_at: '2026-12-24T00:00:00Z',
      },
    ]);
    mockGetBusinessList.mockResolvedValue({
      code: 0,
      data: {
        items: [{ id: 101, name: '支付业务', language: 'zh', timezone: 'UTC', sres: [] }],
        total: 1,
      },
    });
  });

  it('renders ImpactAnalysisPanel blast-radius SVG, KPIs, and switches direction', async () => {
    mockAnalyzeInstanceImpact.mockResolvedValue({
      code: 0,
      data: {
        root: {
          resource_id: 10,
          model_uid: 'service',
          name: 'payment-api',
          external_key: 'k8s:prod/payment-api',
          business_id: 101,
          health_status: 1,
          drift_status: 'in_sync',
          depth: 0,
          is_root: true,
          path: [10],
          association_chain: [],
        },
        direction: 'downstream',
        max_depth: 5,
        impacted_nodes: [
          {
            resource_id: 20,
            model_uid: 'database',
            name: 'order-db',
            external_key: 'aws:rds:order-db',
            business_id: 101,
            health_status: 1,
            drift_status: 'drifted',
            depth: 1,
            is_root: false,
            path: [10, 20],
            association_chain: ['depends_on'],
          },
          {
            resource_id: 30,
            model_uid: 'cache',
            name: 'redis-cache',
            external_key: 'aws:elasticache:redis-01',
            business_id: 101,
            health_status: 1,
            drift_status: 'in_sync',
            depth: 2,
            is_root: false,
            path: [10, 20, 30],
            association_chain: ['depends_on', 'caches'],
          },
        ],
        edges: [
          {
            id: 1,
            source_id: 10,
            source_model_uid: 'service',
            target_id: 20,
            target_model_uid: 'database',
            association_uid: 'depends_on',
            association_name: '依赖',
          },
          {
            id: 2,
            source_id: 20,
            source_model_uid: 'database',
            target_id: 30,
            target_model_uid: 'cache',
            association_uid: 'caches',
            association_name: '缓存',
          },
        ],
        summary: {
          total_impacted: 2,
          max_depth_reached: 2,
          drifted_count: 1,
          by_model: { database: 1, cache: 1 },
        },
      },
    });

    const modelMap = new Map<string, string>([
      ['service', '应用服务'],
      ['database', '数据库'],
    ]);

    render(
      <ImpactAnalysisPanel modelUID="service" resourceID={10} modelDisplayNameMap={modelMap} />,
    );

    await waitFor(() => {
      expect(screen.getByText('order-db (#20)')).toBeInTheDocument();
    });

    expect(mockAnalyzeInstanceImpact).toHaveBeenCalledWith('service', 10, {
      direction: 'downstream',
      max_depth: 5,
    });
    expect(screen.getByText('k8s:prod/payment-api')).toBeInTheDocument();
    expect(screen.getByText('依赖')).toBeInTheDocument();
    expect(screen.getByText('缓存')).toBeInTheDocument();

    fireEvent.click(screen.getByText('order-db (#20)'));
    expect(screen.getByText('aws:rds:order-db')).toBeInTheDocument();

    fireEvent.click(screen.getByText('上游依赖'));
    await waitFor(() => {
      expect(mockAnalyzeInstanceImpact).toHaveBeenCalledWith('service', 10, {
        direction: 'upstream',
        max_depth: 5,
      });
    });
  });

  it('renders DriftReconciliationPage and opens side-by-side Desired vs Actual diff drawer', async () => {
    mockListResourceDrift.mockResolvedValue({
      code: 0,
      data: {
        items: [
          {
            resource_id: 20,
            model_uid: 'database',
            name: 'prod-db-01',
            external_key: 'aws:rds:prod-db-01',
            business_id: 101,
            health_status: 1,
            drift_status: 'drifted',
            reported_by: 'cloud-scanner',
            last_check_time: '2026-12-24T10:00:00Z',
            desired_configs: { instance_class: 'db.r6g.large', backup_retention: 7 },
            observed_configs: { instance_class: 'db.r6g.xlarge', backup_retention: 3 },
            drift_fields: [
              { field: 'instance_class', desired: 'db.r6g.large', actual: 'db.r6g.xlarge' },
              { field: 'backup_retention', desired: 7, actual: 3 },
            ],
          },
        ],
        pagination: { page: 1, page_size: 20, total: 1, total_pages: 1 },
      },
    });

    render(<DriftReconciliationPage />);

    await waitFor(() => {
      expect(screen.getByText('prod-db-01')).toBeInTheDocument();
    });

    expect(screen.getByText('aws:rds:prod-db-01')).toBeInTheDocument();
    expect(screen.getByText('支付业务')).toBeInTheDocument();
    expect(screen.getByText('instance_class')).toBeInTheDocument();
    expect(screen.getByText('cloud-scanner')).toBeInTheDocument();

    fireEvent.click(screen.getByText('查看差异'));

    await waitFor(() => {
      expect(screen.getByText('db.r6g.large')).toBeInTheDocument();
    });
    expect(screen.getByText('db.r6g.xlarge')).toBeInTheDocument();
  });

  it('renders EventStreamPage and pulls incremental events using monotonic since_id cursor', async () => {
    mockListDomainEvents
      .mockResolvedValueOnce({
        code: 0,
        data: {
          items: [
            {
              id: 42,
              event_type: 'drift.detected',
              model_uid: 'database',
              resource_id: 20,
              business_id: 101,
              actor: 'cloud-scanner',
              summary: 'Detected 2 drifted fields on database#20',
              payload: { drift_count: 2 },
              occurred_at: '2026-12-24T10:00:00Z',
            },
          ],
          next_cursor: 42,
          has_more: false,
        },
      })
      .mockResolvedValueOnce({
        code: 0,
        data: {
          items: [
            {
              id: 43,
              event_type: 'drift.resolved',
              model_uid: 'database',
              resource_id: 20,
              business_id: 101,
              actor: 'reconciler',
              summary: 'Drift resolved on database#20',
              payload: { drift_count: 0 },
              occurred_at: '2026-12-24T10:05:00Z',
            },
          ],
          next_cursor: 43,
          has_more: false,
        },
      });

    render(<EventStreamPage />);

    await waitFor(() => {
      expect(screen.getByText('Detected 2 drifted fields on database#20')).toBeInTheDocument();
    });

    expect(screen.getByText('游标 #42')).toBeInTheDocument();

    fireEvent.click(screen.getByText('拉取增量'));

    await waitFor(() => {
      expect(screen.getByText('Drift resolved on database#20')).toBeInTheDocument();
    });

    expect(mockListDomainEvents).toHaveBeenLastCalledWith({
      since_id: 42,
      event_type: undefined,
      model_uid: undefined,
      business_id: undefined,
      resource_id: undefined,
      limit: 50,
    });
    expect(screen.getByText('游标 #43')).toBeInTheDocument();
  });
});
