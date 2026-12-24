import React, { useEffect, useMemo } from 'react';
import { Drawer, Table } from 'antd';
import { useTranslation } from 'react-i18next';
import './style.css';
import { hostDetailAttrs } from '@/pages/Resource/constants';
import { DeleteHistoryItem } from '../../DeleteHistory';

interface DetailRow {
  key: string;
  attr: string;
  before: string;
}

interface OperationDetailsProps {
  visible: boolean;
  onClose: () => void;
  data: DeleteHistoryItem;
}

const formatSnapshotValue = (value: unknown): string => {
  if (value === null || value === undefined || value === '') {
    return '--';
  }
  if (typeof value === 'object') {
    return JSON.stringify(value);
  }
  return String(value);
};

const OperationDetails: React.FC<OperationDetailsProps> = ({ visible, onClose, data }) => {
  const { t } = useTranslation();
  const [tableY, setTableY] = React.useState<number>(() => window.innerHeight - 292);

  useEffect(() => {
    const handler = () => setTableY(window.innerHeight - 292);
    window.addEventListener('resize', handler);
    return () => window.removeEventListener('resize', handler);
  }, []);

  const metaList = [
    {
      label: t('resource.operation.meta.business'),
      value: data.biz_name || t('resource.operation.values.noBusiness'),
    },
    { label: t('resource.operation.meta.object'), value: t('resource.operation.values.host') },
    { label: t('resource.operation.meta.action'), value: t('resource.operation.values.delete') },
    { label: t('resource.operation.meta.modelType'), value: t('resource.operation.values.host') },
    { label: t('resource.operation.meta.instance'), value: data.resource_name },
    {
      label: t('resource.operation.meta.description'),
      value: t('resource.operation.values.deleteDescription', { name: data.resource_name }),
    },
    { label: t('resource.operation.meta.time'), value: data.operation_time },
    { label: t('resource.operation.meta.user'), value: data.user },
  ];

  const detailRows: DetailRow[] = useMemo(() => {
    const preData = data.pre_data;
    if (preData && Object.keys(preData).length > 0) {
      return Object.entries(preData).map(([key, value]) => ({
        key,
        attr: key,
        before: formatSnapshotValue(value),
      }));
    }
    return hostDetailAttrs.map((attr, idx) => ({
      key: `${idx}`,
      attr: t(attr),
      before: '--',
    }));
  }, [data.pre_data, t]);

  const columns = [
    {
      title: t('resource.operation.columns.attribute'),
      dataIndex: 'attr',
      width: '50%',
      align: 'right' as const,
    },
    {
      title: t('resource.operation.columns.before'),
      dataIndex: 'before',
      width: '50%',
      align: 'left' as const,
    },
  ];

  return (
    <Drawer
      open={visible}
      width={760}
      title={<span className="drawer-title">{t('resource.operation.title')}</span>}
      onClose={onClose}
      className="operation-details-drawer"
    >
      <div className="meta-info">
        {metaList.map((item) => (
          <div className="info-item" key={item.label}>
            <span className="info-label">{item.label}：</span>
            <span className="info-value">{item.value}</span>
          </div>
        ))}
      </div>

      <div className="detail-table-wrapper">
        <Table
          columns={columns}
          dataSource={detailRows}
          pagination={false}
          bordered
          rowKey="key"
          className="detail-table"
          scroll={{ y: tableY }}
          sticky
        />
      </div>
    </Drawer>
  );
};

export default OperationDetails;
