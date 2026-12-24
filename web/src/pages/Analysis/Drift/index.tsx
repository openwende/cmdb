import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  Button,
  Descriptions,
  Drawer,
  Empty,
  Segmented,
  Select,
  Space,
  Table,
  Tag,
  message,
} from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { ReloadOutlined } from '@ant-design/icons';
import dayjs from 'dayjs';
import { useTranslation } from 'react-i18next';
import Pagination from '@/components/common/Pagination';
import {
  listResourceDrift,
  type DriftFieldDiff,
  type DriftStatusFilter,
  type ResourceDriftItem,
} from '@/api/services/p3Graph';
import { listDynamicModels } from '@/api/services/model';
import { getBusinessList } from '@/api/services/resource';
import type { DynamicModelDefinition } from '@/api/types/model';
import type { BusinessDetail } from '@/api/types/resource';
import './style.css';

const DEFAULT_PAGE_SIZE = 20;

const formatValue = (value: unknown): string => {
  if (value === undefined) return '--';
  if (value === null) return 'null';
  if (typeof value === 'object') return JSON.stringify(value);
  return String(value);
};

const statusColor = (status: string): string => {
  switch (status) {
    case 'drifted':
      return 'error';
    case 'in_sync':
      return 'success';
    default:
      return 'default';
  }
};

const DriftReconciliationPage: React.FC = () => {
  const { t } = useTranslation();
  const [status, setStatus] = useState<DriftStatusFilter>('drifted');
  const [modelUID, setModelUID] = useState<string | undefined>(undefined);
  const [businessID, setBusinessID] = useState<number | undefined>(undefined);
  const [page, setPage] = useState<number>(1);
  const [pageSize, setPageSize] = useState<number>(DEFAULT_PAGE_SIZE);

  const [loading, setLoading] = useState<boolean>(true);
  const [items, setItems] = useState<ResourceDriftItem[]>([]);
  const [total, setTotal] = useState<number>(0);
  const [models, setModels] = useState<DynamicModelDefinition[]>([]);
  const [businesses, setBusinesses] = useState<BusinessDetail[]>([]);
  const [selectedItem, setSelectedItem] = useState<ResourceDriftItem | null>(null);

  const businessNameMap = useMemo(() => {
    const map = new Map<number, string>();
    businesses.forEach((b) => map.set(b.id, b.name));
    return map;
  }, [businesses]);

  const modelNameMap = useMemo(() => {
    const map = new Map<string, string>();
    models.forEach((m) => map.set(m.uid, m.name));
    return map;
  }, [models]);

  useEffect(() => {
    const loadFilters = async () => {
      const [modelResp, bizResp] = await Promise.all([
        listDynamicModels().catch(() => null),
        getBusinessList({ limit: 100, offset: 0 }).catch(() => null),
      ]);
      if (modelResp && Array.isArray(modelResp)) {
        setModels(modelResp);
      }
      if (bizResp?.data?.items) {
        setBusinesses(bizResp.data.items);
      }
    };
    void loadFilters();
  }, []);

  const fetchDrift = useCallback(async () => {
    try {
      setLoading(true);
      const resp = await listResourceDrift({
        status,
        model_uid: modelUID,
        business_id: businessID,
        page,
        page_size: pageSize,
      });
      setItems(resp.data.items || []);
      setTotal(resp.data.pagination?.total ?? 0);
    } catch (error) {
      console.error(error);
      message.error(t('analysis.drift.messages.loadFailed'));
    } finally {
      setLoading(false);
    }
  }, [businessID, modelUID, page, pageSize, status, t]);

  useEffect(() => {
    void fetchDrift();
  }, [fetchDrift]);

  const columns: ColumnsType<ResourceDriftItem> = [
    {
      title: t('analysis.drift.columns.resource'),
      key: 'resource',
      width: 240,
      render: (_value, record) => (
        <div>
          <div className="drift-page__res-name">
            {record.name} <span className="drift-page__res-id">#{record.resource_id}</span>
          </div>
          {record.external_key ? (
            <div className="drift-page__ext-key">{record.external_key}</div>
          ) : null}
        </div>
      ),
    },
    {
      title: t('analysis.drift.columns.model'),
      dataIndex: 'model_uid',
      width: 140,
      render: (uid: string) => <Tag>{modelNameMap.get(uid) || uid}</Tag>,
    },
    {
      title: t('analysis.drift.columns.business'),
      dataIndex: 'business_id',
      width: 160,
      render: (id?: number | null) =>
        id ? businessNameMap.get(id) || `#${id}` : t('analysis.drift.globalScope'),
    },
    {
      title: t('analysis.drift.columns.status'),
      dataIndex: 'drift_status',
      width: 120,
      render: (value: string) => (
        <Tag color={statusColor(value)}>
          {t(`analysis.drift.status.${value}`, { defaultValue: value })}
        </Tag>
      ),
    },
    {
      title: t('analysis.drift.columns.driftFields'),
      dataIndex: 'drift_fields',
      render: (fields?: DriftFieldDiff[]) =>
        fields && fields.length > 0 ? (
          <Space size={[4, 4]} wrap>
            {fields.map((f) => (
              <Tag key={f.field} color="volcano">
                {f.field}
              </Tag>
            ))}
          </Space>
        ) : (
          '--'
        ),
    },
    {
      title: t('analysis.drift.columns.reportedBy'),
      dataIndex: 'reported_by',
      width: 140,
      render: (value?: string) => value || '--',
    },
    {
      title: t('analysis.drift.columns.lastCheckTime'),
      dataIndex: 'last_check_time',
      width: 180,
      render: (value?: string | null) =>
        value ? dayjs(value).format('YYYY-MM-DD HH:mm:ss') : '--',
    },
    {
      title: t('analysis.drift.columns.actions'),
      key: 'actions',
      width: 120,
      render: (_value, record) => (
        <Button type="link" size="small" onClick={() => setSelectedItem(record)}>
          {t('analysis.drift.actions.inspectDiff')}
        </Button>
      ),
    },
  ];

  const diffColumns: ColumnsType<DriftFieldDiff> = [
    {
      title: t('analysis.drift.diff.field'),
      dataIndex: 'field',
      width: 180,
      render: (field: string) => <code>{field}</code>,
    },
    {
      title: t('analysis.drift.diff.desired'),
      dataIndex: 'desired',
      render: (val: unknown) => (
        <span className="drift-page__val drift-page__val--desired">{formatValue(val)}</span>
      ),
    },
    {
      title: t('analysis.drift.diff.actual'),
      dataIndex: 'actual',
      render: (val: unknown) => (
        <span className="drift-page__val drift-page__val--actual">{formatValue(val)}</span>
      ),
    },
  ];

  return (
    <div className="drift-page">
      <div className="drift-page__header">
        <div>
          <div className="drift-page__title">{t('analysis.drift.title')}</div>
          <div className="drift-page__subtitle">{t('analysis.drift.subtitle')}</div>
        </div>
        <Button icon={<ReloadOutlined />} onClick={() => void fetchDrift()} loading={loading}>
          {t('resource.model.actions.refresh')}
        </Button>
      </div>

      <div className="drift-page__filters">
        <Segmented
          value={status}
          onChange={(val) => {
            setStatus(val as DriftStatusFilter);
            setPage(1);
          }}
          options={[
            { value: 'drifted', label: t('analysis.drift.status.drifted') },
            { value: 'in_sync', label: t('analysis.drift.status.in_sync') },
            { value: 'unknown', label: t('analysis.drift.status.unknown') },
            { value: 'all', label: t('analysis.drift.status.all') },
          ]}
        />
        <Space wrap>
          <Select
            allowClear
            showSearch
            optionFilterProp="label"
            style={{ width: 200 }}
            placeholder={t('analysis.drift.placeholders.model')}
            value={modelUID}
            onChange={(val) => {
              setModelUID(val);
              setPage(1);
            }}
            options={models.map((m) => ({ value: m.uid, label: `${m.name} (${m.uid})` }))}
          />
          <Select
            allowClear
            showSearch
            optionFilterProp="label"
            style={{ width: 200 }}
            placeholder={t('analysis.drift.placeholders.business')}
            value={businessID}
            onChange={(val) => {
              setBusinessID(val);
              setPage(1);
            }}
            options={businesses.map((b) => ({ value: b.id, label: b.name }))}
          />
        </Space>
      </div>

      <Table<ResourceDriftItem>
        rowKey={(r) => `${r.model_uid}-${r.resource_id}`}
        loading={loading}
        pagination={false}
        columns={columns}
        dataSource={items}
        locale={{
          emptyText: (
            <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={t('analysis.drift.empty')} />
          ),
        }}
      />

      <Pagination
        total={total}
        current={page}
        pageSize={pageSize}
        onChange={(nextPage, nextPageSize) => {
          setPage(nextPage);
          setPageSize(nextPageSize);
        }}
        onSizeChange={(_current, size) => {
          setPage(1);
          setPageSize(size);
        }}
      />

      <Drawer
        title={
          selectedItem
            ? `${selectedItem.name} (#${selectedItem.resource_id}) · ${t('analysis.drift.diff.title')}`
            : t('analysis.drift.diff.title')
        }
        width={760}
        open={Boolean(selectedItem)}
        onClose={() => setSelectedItem(null)}
        destroyOnClose
      >
        {selectedItem ? (
          <Space direction="vertical" size="large" style={{ width: '100%' }}>
            <Descriptions bordered size="small" column={2}>
              <Descriptions.Item label={t('analysis.drift.columns.model')}>
                {modelNameMap.get(selectedItem.model_uid) || selectedItem.model_uid}
              </Descriptions.Item>
              <Descriptions.Item label={t('analysis.drift.columns.status')}>
                <Tag color={statusColor(selectedItem.drift_status)}>
                  {t(`analysis.drift.status.${selectedItem.drift_status}`, {
                    defaultValue: selectedItem.drift_status,
                  })}
                </Tag>
              </Descriptions.Item>
              <Descriptions.Item label="External Key">
                {selectedItem.external_key || '--'}
              </Descriptions.Item>
              <Descriptions.Item label={t('analysis.drift.columns.reportedBy')}>
                {selectedItem.reported_by || '--'}
              </Descriptions.Item>
            </Descriptions>

            <div>
              <div className="drift-page__section-title">{t('analysis.drift.diff.fieldTable')}</div>
              <Table<DriftFieldDiff>
                rowKey="field"
                size="small"
                pagination={false}
                columns={diffColumns}
                dataSource={selectedItem.drift_fields || []}
                locale={{ emptyText: t('analysis.drift.diff.noFieldDiffs') }}
              />
            </div>

            <div className="drift-page__snapshots">
              <div>
                <div className="drift-page__section-title">{t('analysis.drift.diff.desired')}</div>
                <pre className="drift-page__pre">
                  {JSON.stringify(selectedItem.desired_configs || {}, null, 2)}
                </pre>
              </div>
              <div>
                <div className="drift-page__section-title">{t('analysis.drift.diff.actual')}</div>
                <pre className="drift-page__pre">
                  {JSON.stringify(selectedItem.observed_configs || {}, null, 2)}
                </pre>
              </div>
            </div>
          </Space>
        ) : null}
      </Drawer>
    </div>
  );
};

export default DriftReconciliationPage;
