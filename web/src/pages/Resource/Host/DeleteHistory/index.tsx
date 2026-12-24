import React, { useEffect, useState } from 'react';
import { Table, DatePicker, Input } from 'antd';
import dayjs, { Dayjs } from 'dayjs';
import type { RangePickerProps } from 'antd/es/date-picker';
import { useTranslation } from 'react-i18next';
import Pagination from '@/components/common/Pagination';
import { listAuditLogs, type AuditLogRaw } from '@/api/services/audit';
import OperationDetails from '../components/OperationDetails';
import './style.css';

const { RangePicker } = DatePicker;

export interface DeleteHistoryItem {
  id: number;
  resource_id: number;
  resource_name: string;
  operation_time: string;
  user: string;
  biz_name?: string;
  pre_data?: Record<string, unknown> | null;
}

const PAGE_SIZE = 20;

const mapAuditLogToDeleteItem = (row: AuditLogRaw): DeleteHistoryItem => ({
  id: row.id,
  resource_id: row.resource_id,
  resource_name: row.resource_name,
  operation_time: row.operation_time,
  user: row.user,
  biz_name: row.biz_name,
  pre_data: row.operation_detail?.details?.pre_data ?? null,
});

const DeleteHistory: React.FC = () => {
  const { t } = useTranslation();
  const [deleteList, setDeleteList] = useState<DeleteHistoryItem[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(PAGE_SIZE);
  const [keyword, setKeyword] = useState<string>('');
  const [timeRange, setTimeRange] = useState<[Dayjs, Dayjs] | null>(null);
  const [detailVisible, setDetailVisible] = useState(false);
  const [selectedRow, setSelectedRow] = useState<DeleteHistoryItem | null>(null);

  useEffect(() => {
    let cancelled = false;
    const fetchDeleteHistory = async () => {
      setLoading(true);
      try {
        const resp = await listAuditLogs({
          audit_type: 'host',
          action: 'delete',
          host: keyword.trim() || undefined,
          start_time: timeRange ? dayjs(timeRange[0]).format('YYYY-MM-DD') : undefined,
          end_time: timeRange ? dayjs(timeRange[1]).format('YYYY-MM-DD') : undefined,
          page,
          page_size: pageSize,
        });
        if (!cancelled) {
          setDeleteList((resp?.data?.info ?? []).map(mapAuditLogToDeleteItem));
          setTotal(resp?.data?.count ?? 0);
        }
      } catch {
        if (!cancelled) {
          setDeleteList([]);
          setTotal(0);
        }
      } finally {
        if (!cancelled) {
          setLoading(false);
        }
      }
    };
    void fetchDeleteHistory();
    return () => {
      cancelled = true;
    };
  }, [timeRange, keyword, page, pageSize]);

  const columns = [
    {
      title: 'ID',
      dataIndex: 'resource_id',
      width: 500,
    },
    {
      title: 'IP',
      dataIndex: 'resource_name',
      width: 500,
    },
    {
      title: t('resource.host.deleteHistory.columns.updateTime'),
      dataIndex: 'operation_time',
    },
    {
      title: t('resource.host.deleteHistory.columns.operationAccount'),
      dataIndex: 'user',
    },
  ];

  const handleDateChange: RangePickerProps['onChange'] = (vals) => {
    if (!vals || vals.length < 2 || !vals[0] || !vals[1]) {
      setTimeRange(null);
    } else {
      setTimeRange([vals[0], vals[1]]);
    }
    setPage(1);
  };

  return (
    <div className="delete-history-wrapper">
      <div className="operation-bar">
        <RangePicker value={timeRange} onChange={handleDateChange} />
        <Input.Search
          placeholder={t('resource.host.deleteHistory.search.placeholder')}
          allowClear
          onSearch={(val) => {
            setKeyword(val);
            setPage(1);
          }}
        />
      </div>

      <Table
        columns={columns}
        dataSource={deleteList}
        loading={loading}
        rowKey={(rec) => rec.id}
        pagination={false}
        className="delete-list"
        onRow={(record) => ({
          onClick: () => {
            setSelectedRow(record);
            setDetailVisible(true);
          },
        })}
      />

      <Pagination
        total={total}
        current={page}
        pageSize={pageSize}
        onChange={setPage}
        onSizeChange={(_, size) => {
          setPageSize(size);
          setPage(1);
        }}
      />

      {selectedRow && (
        <OperationDetails
          visible={detailVisible}
          data={selectedRow}
          onClose={() => setDetailVisible(false)}
        />
      )}
    </div>
  );
};

export default DeleteHistory;
