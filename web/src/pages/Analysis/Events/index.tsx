import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { Button, Empty, InputNumber, Select, Space, Table, Tag, message } from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { ReloadOutlined, StepForwardOutlined } from '@ant-design/icons';
import dayjs from 'dayjs';
import { useTranslation } from 'react-i18next';
import { listDomainEvents, type CMDBEventView } from '@/api/services/p3Graph';
import { listDynamicModels } from '@/api/services/model';
import { getBusinessList } from '@/api/services/resource';
import type { DynamicModelDefinition } from '@/api/types/model';
import type { BusinessDetail } from '@/api/types/resource';
import './style.css';

const EVENT_TYPES = [
  'resource.created',
  'resource.updated',
  'resource.deleted',
  'resource.discovered',
  'relation.created',
  'relation.deleted',
  'drift.detected',
  'drift.resolved',
];

const eventColor = (eventType: string): string => {
  switch (eventType) {
    case 'drift.detected':
      return 'error';
    case 'drift.resolved':
      return 'success';
    case 'resource.discovered':
      return 'cyan';
    case 'resource.created':
    case 'relation.created':
      return 'blue';
    case 'resource.deleted':
    case 'relation.deleted':
      return 'volcano';
    default:
      return 'default';
  }
};

const EventStreamPage: React.FC = () => {
  const { t } = useTranslation();
  const [eventType, setEventType] = useState<string | undefined>(undefined);
  const [modelUID, setModelUID] = useState<string | undefined>(undefined);
  const [businessID, setBusinessID] = useState<number | undefined>(undefined);
  const [resourceID, setResourceID] = useState<number | null>(null);

  const [loading, setLoading] = useState<boolean>(true);
  const [polling, setPolling] = useState<boolean>(false);
  const [events, setEvents] = useState<CMDBEventView[]>([]);
  const [cursor, setCursor] = useState<number>(0);
  const [hasMore, setHasMore] = useState<boolean>(false);
  const [models, setModels] = useState<DynamicModelDefinition[]>([]);
  const [businesses, setBusinesses] = useState<BusinessDetail[]>([]);

  const businessNameMap = useMemo(() => {
    const map = new Map<number, string>();
    businesses.forEach((b) => map.set(b.id, b.name));
    return map;
  }, [businesses]);

  useEffect(() => {
    const loadMeta = async () => {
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
    void loadMeta();
  }, []);

  const fetchLatest = useCallback(async () => {
    try {
      setLoading(true);
      const resp = await listDomainEvents({
        event_type: eventType,
        model_uid: modelUID,
        business_id: businessID,
        resource_id: resourceID ?? undefined,
        limit: 50,
      });
      setEvents(resp.data.items || []);
      setCursor(resp.data.next_cursor || 0);
      setHasMore(Boolean(resp.data.has_more));
    } catch (error) {
      console.error(error);
      message.error(t('analysis.events.messages.loadFailed'));
    } finally {
      setLoading(false);
    }
  }, [businessID, eventType, modelUID, resourceID, t]);

  useEffect(() => {
    void fetchLatest();
  }, [fetchLatest]);

  const handlePullIncremental = async () => {
    try {
      setPolling(true);
      const resp = await listDomainEvents({
        since_id: cursor,
        event_type: eventType,
        model_uid: modelUID,
        business_id: businessID,
        resource_id: resourceID ?? undefined,
        limit: 50,
      });
      const incoming = resp.data.items || [];
      setCursor(resp.data.next_cursor || cursor);
      setHasMore(Boolean(resp.data.has_more));
      if (incoming.length === 0) {
        message.info(t('analysis.events.messages.noNewEvents'));
        return;
      }
      setEvents((prev) => {
        const seen = new Set(prev.map((e) => e.id));
        const fresh = incoming.filter((e) => !seen.has(e.id)).reverse();
        return [...fresh, ...prev];
      });
      message.success(t('analysis.events.messages.pulledCount', { count: incoming.length }));
    } catch (error) {
      console.error(error);
      message.error(t('analysis.events.messages.loadFailed'));
    } finally {
      setPolling(false);
    }
  };

  const columns: ColumnsType<CMDBEventView> = [
    {
      title: 'ID',
      dataIndex: 'id',
      width: 90,
      render: (id: number) => <code>#{id}</code>,
    },
    {
      title: t('analysis.events.columns.eventType'),
      dataIndex: 'event_type',
      width: 170,
      render: (value: string) => <Tag color={eventColor(value)}>{value}</Tag>,
    },
    {
      title: t('analysis.events.columns.resource'),
      key: 'resource',
      width: 180,
      render: (_value, record) =>
        record.model_uid ? `${record.model_uid}#${record.resource_id}` : `#${record.resource_id}`,
    },
    {
      title: t('analysis.events.columns.business'),
      dataIndex: 'business_id',
      width: 150,
      render: (id?: number | null) =>
        id ? businessNameMap.get(id) || `#${id}` : t('analysis.drift.globalScope'),
    },
    {
      title: t('analysis.events.columns.summary'),
      dataIndex: 'summary',
    },
    {
      title: t('analysis.events.columns.actor'),
      dataIndex: 'actor',
      width: 130,
    },
    {
      title: t('analysis.events.columns.occurredAt'),
      dataIndex: 'occurred_at',
      width: 180,
      render: (value: string) => (value ? dayjs(value).format('YYYY-MM-DD HH:mm:ss') : '--'),
    },
  ];

  return (
    <div className="events-page">
      <div className="events-page__header">
        <div>
          <div className="events-page__title">{t('analysis.events.title')}</div>
          <div className="events-page__subtitle">{t('analysis.events.subtitle')}</div>
        </div>
        <Space wrap>
          <Tag color="processing">
            {t('analysis.events.cursorLabel', { cursor })}
            {hasMore ? ' +' : ''}
          </Tag>
          <Button
            icon={<StepForwardOutlined />}
            onClick={() => void handlePullIncremental()}
            loading={polling}
          >
            {t('analysis.events.actions.pullIncremental')}
          </Button>
          <Button icon={<ReloadOutlined />} onClick={() => void fetchLatest()} loading={loading}>
            {t('resource.model.actions.refresh')}
          </Button>
        </Space>
      </div>

      <div className="events-page__filters">
        <Select
          allowClear
          style={{ width: 200 }}
          placeholder={t('analysis.events.placeholders.eventType')}
          value={eventType}
          onChange={(val) => setEventType(val)}
          options={EVENT_TYPES.map((et) => ({ value: et, label: et }))}
        />
        <Select
          allowClear
          showSearch
          optionFilterProp="label"
          style={{ width: 180 }}
          placeholder={t('analysis.drift.placeholders.model')}
          value={modelUID}
          onChange={(val) => setModelUID(val)}
          options={models.map((m) => ({ value: m.uid, label: `${m.name} (${m.uid})` }))}
        />
        <Select
          allowClear
          showSearch
          optionFilterProp="label"
          style={{ width: 180 }}
          placeholder={t('analysis.drift.placeholders.business')}
          value={businessID}
          onChange={(val) => setBusinessID(val)}
          options={businesses.map((b) => ({ value: b.id, label: b.name }))}
        />
        <InputNumber
          min={1}
          style={{ width: 150 }}
          placeholder={t('analysis.events.placeholders.resourceId')}
          value={resourceID}
          onChange={(val) => setResourceID(val)}
        />
      </div>

      <Table<CMDBEventView>
        rowKey="id"
        loading={loading}
        pagination={false}
        columns={columns}
        dataSource={events}
        expandable={{
          expandedRowRender: (record) => (
            <pre className="events-page__payload">
              {JSON.stringify(record.payload || {}, null, 2)}
            </pre>
          ),
        }}
        locale={{
          emptyText: (
            <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={t('analysis.events.empty')} />
          ),
        }}
      />
    </div>
  );
};

export default EventStreamPage;
