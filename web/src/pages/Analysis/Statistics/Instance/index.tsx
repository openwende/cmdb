import { useState, useEffect, useMemo, useCallback } from 'react';
import { Row, Col, message, Tooltip } from 'antd';
import { useTranslation } from 'react-i18next';
import { PlusSquareOutlined } from '@ant-design/icons';
import { ChartContainer, PieChart, BarChart } from '../components/Charts';
import EditorModal, { SelectOption } from '../components/ChartEditorModal';
import ConfirmModal from '@/components/common/ConfirmModal';
import { getInstanceStatistics } from '@/api/services/resource';
import { listAuditLogs } from '@/api/services/audit';
import { listDynamicModels } from '@/api/services/model';
import { searchObjectAttribute } from '@/api/services/business';
import { ChartConfig, ChartItem, ChartSourceType } from '../../Types';
import { ModalMode, ChartType, ChartMoveDirection } from '@/pages/Analysis/Types';
import { PROPERTY_TYPES } from '@/pages/Business/constants';
import { X_AXIS_COUNT_MAX } from '../components/Charts/constants';
import { BUILTIN_INSTANCE_CHARTS } from '../builtinCharts';
import './style.css';

type PieDatum = { type: string; value: number };
type BarDatum = { category: string; value: number; type?: string };
type ChartDatum = PieDatum | BarDatum;

const toPieData = (items: ChartDatum[]): PieDatum[] =>
  items.map((item) => ({
    type: 'type' in item && item.type ? item.type : 'category' in item ? item.category : '',
    value: item.value,
  }));

const toBarData = (items: ChartDatum[]): BarDatum[] =>
  items.map((item) => ({
    category: 'category' in item ? item.category : item.type,
    value: item.value,
    ...('type' in item && item.type ? { type: item.type } : {}),
  }));

const BUILTIN_CHART_IDS = BUILTIN_INSTANCE_CHARTS.map((item) => item.configId);
const INSTANCE_CHART_NAME_KEYS: Record<number, string> = {
  7: 'analysis.statistics.chartNames.instance.instanceCount',
  8: 'analysis.statistics.chartNames.instance.instanceChange',
};
const ACTION_LABEL_KEYS: Record<string, string> = {
  create: 'analysis.statistics.sampleData.changeType.create',
  update: 'analysis.statistics.sampleData.changeType.update',
  delete: 'analysis.statistics.sampleData.changeType.delete',
};

const InstanceStatistics: React.FC = () => {
  const { t } = useTranslation();
  const [charts, setCharts] = useState<ChartItem[]>(() =>
    BUILTIN_INSTANCE_CHARTS.map((config, index) => ({
      id: `inst-chart-${config.configId}`,
      configId: config.configId,
      type: config.chartType,
      name: config.name,
      source: ChartSourceType.Builtin,
      xAxisCount: config.xAxisCount,
      order: index + 1,
      width: config.width,
      stacked: Boolean(config.stacked),
    })),
  );
  const [chartDatas, setChartDatas] = useState<Record<number, ChartDatum[]>>({});
  const [statObjOptions, setStatObjOptions] = useState<SelectOption[]>([]);
  const [statDimsOptions, setStatDimsOptions] = useState<SelectOption[]>([]);
  const [modalVisible, setModalVisible] = useState(false);
  const [modalMode, setModalMode] = useState<ModalMode>(ModalMode.Add);
  const [editingChart, setEditingChart] = useState<ChartItem | undefined>();
  const [deleteConfirmVisible, setDeleteConfirmVisible] = useState(false);
  const [deletingChartId, setDeletingChartId] = useState<string>();

  useEffect(() => {
    let cancelled = false;
    const loadMetadata = async () => {
      try {
        const models = await listDynamicModels();
        if (cancelled) return;
        const options = models.map((model) => ({
          value: model.uid,
          label: model.name || model.uid,
        }));
        setStatObjOptions(options);

        if (models.length > 0) {
          const attrs = await searchObjectAttribute(models[0].uid);
          if (!cancelled) {
            setStatDimsOptions(
              attrs
                .filter((attr) => attr.bk_property_type === PROPERTY_TYPES.ENUM)
                .map((attr) => ({
                  value: attr.bk_property_id,
                  label: attr.bk_property_name,
                })),
            );
          }
        }
      } catch {
        if (!cancelled) {
          setStatObjOptions([]);
          setStatDimsOptions([]);
        }
      }
    };
    void loadMetadata();
    return () => {
      cancelled = true;
    };
  }, []);

  useEffect(() => {
    let cancelled = false;
    const loadChartData = async () => {
      const next: Record<number, ChartDatum[]> = { 7: [], 8: [] };
      const [statsResult, auditResult] = await Promise.allSettled([
        getInstanceStatistics(),
        listAuditLogs({
          audit_type: 'resource',
          page: 1,
          page_size: 200,
        }),
      ]);

      if (statsResult.status === 'fulfilled' && statsResult.value?.data) {
        next[7] = (statsResult.value.data.by_model || []).map((b) => ({
          category: b.name,
          value: b.count,
        }));
      }

      if (auditResult.status === 'fulfilled' && auditResult.value?.data?.info) {
        const buckets = new Map<string, { category: string; type: string; value: number }>();
        for (const item of auditResult.value.data.info) {
          const category = item.resource_type || 'resource';
          const rawAction = String(item.action || '').toLowerCase();
          const labelKey = ACTION_LABEL_KEYS[rawAction];
          const type = labelKey ? t(labelKey) : item.action || 'other';
          const key = `${category}::${type}`;
          const existing = buckets.get(key);
          if (existing) {
            existing.value += 1;
          } else {
            buckets.set(key, { category, type, value: 1 });
          }
        }
        next[8] = Array.from(buckets.values());
      }

      if (!cancelled) {
        setChartDatas(next);
      }
    };
    void loadChartData();
    return () => {
      cancelled = true;
    };
  }, [charts, t]);

  const getChartDisplayName = useCallback(
    (chart: Pick<ChartItem, 'configId' | 'name'>) => {
      const nameKey = INSTANCE_CHART_NAME_KEYS[chart.configId];
      return nameKey ? t(nameKey) : chart.name;
    },
    [t],
  );

  const builtInOptions = useMemo(() => {
    return BUILTIN_INSTANCE_CHARTS.map((config, index) => {
      const chart: ChartItem = {
        id: `inst-chart-${config.configId}`,
        configId: config.configId,
        type: config.chartType,
        name: config.name,
        source: ChartSourceType.Builtin,
        xAxisCount: config.xAxisCount,
        order: index + 1,
        width: config.width,
        stacked: Boolean(config.stacked),
      };
      return {
        value: config.configId,
        label: getChartDisplayName(chart),
        disabled: charts.some((c) => c.configId === config.configId),
        chartData: chart,
      };
    });
  }, [charts, getChartDisplayName]);

  const maxXAxisCount = useMemo(() => {
    if (modalMode === ModalMode.Edit && editingChart) {
      const actualDataLength = chartDatas[editingChart.configId]?.length || 0;
      return Math.min(actualDataLength, X_AXIS_COUNT_MAX);
    }
    return X_AXIS_COUNT_MAX;
  }, [modalMode, editingChart, chartDatas]);

  const handleAdd = () => {
    setModalMode(ModalMode.Add);
    setEditingChart(undefined);
    setModalVisible(true);
  };

  const handleChartEdit = (chartId: string) => {
    const chart = charts.find((c) => c.id === chartId);
    if (chart) {
      setEditingChart(chart);
      setModalMode(ModalMode.Edit);
      setModalVisible(true);
    }
  };

  const handleChartDelete = (chartId: string) => {
    setDeletingChartId(chartId);
    setDeleteConfirmVisible(true);
  };

  const handleConfirmDelete = () => {
    if (deletingChartId) {
      const newCharts = charts.filter((c) => c.id !== deletingChartId);
      newCharts.forEach((chart, index) => {
        chart.order = index + 1;
      });
      setCharts(newCharts);
      message.success(t('analysis.statistics.messages.deleteSuccess'));
      setDeleteConfirmVisible(false);
      setDeletingChartId(undefined);
    }
  };

  const handleCancelDelete = () => {
    setDeleteConfirmVisible(false);
    setDeletingChartId(undefined);
  };

  const handleChartMove = (chartId: string, direction: ChartMoveDirection) => {
    const currentIndex = charts.findIndex((chart) => chart.id === chartId);
    if (currentIndex === -1) return;

    const newCharts = [...charts];
    const targetIndex = direction === ChartMoveDirection.Up ? currentIndex - 1 : currentIndex + 1;

    if (targetIndex >= 0 && targetIndex < charts.length) {
      [newCharts[currentIndex], newCharts[targetIndex]] = [
        newCharts[targetIndex],
        newCharts[currentIndex],
      ];

      newCharts.forEach((chart, index) => {
        chart.order = index + 1;
      });

      setCharts(newCharts);
    }
  };

  const handleModalClose = () => {
    setModalVisible(false);
    setEditingChart(undefined);
  };

  const handleModalSubmit = (formData: ChartConfig) => {
    if (modalMode === ModalMode.Add) {
      const configId = formData.configId || Date.now();
      const newChart: ChartItem = {
        id: `inst-chart-${configId}`,
        configId,
        type: formData.chartType as ChartType,
        name: formData.name,
        source: BUILTIN_CHART_IDS.includes(configId) ? ChartSourceType.Builtin : formData.source,
        xAxisCount: formData.xAxisCount,
        order: charts.length + 1,
        width: parseInt(formData.width, 10),
        stacked: configId === 8,
      };
      setCharts([...charts, newChart]);
      message.success(t('analysis.statistics.messages.addSuccess'));
    } else {
      const newCharts = charts.map((chart) => {
        if (chart.id === editingChart?.id) {
          return {
            ...chart,
            width: parseInt(formData.width, 10),
            xAxisCount: formData.xAxisCount,
          };
        }
        return chart;
      });
      setCharts(newCharts);
      message.success(t('analysis.statistics.messages.editSuccess'));
    }
    setModalVisible(false);
    setEditingChart(undefined);
  };

  const renderChart = (chart: ChartItem) => {
    const data = chartDatas[chart.configId] || [];

    switch (chart.type) {
      case ChartType.Pie:
        return <PieChart data={toPieData(data)} />;
      case ChartType.Bar:
        return <BarChart data={toBarData(data)} stacked={chart.stacked} />;
      default:
        return <div>{t('analysis.statistics.chart.unknownType')}</div>;
    }
  };

  return (
    <div className="instance-statistics">
      <div className="section-header">
        <h3>{t('analysis.statistics.instance.title')}</h3>
        <Tooltip title={t('analysis.statistics.modal.addInstanceChart')}>
          <PlusSquareOutlined className="add-icon" onClick={handleAdd} />
        </Tooltip>
      </div>

      <Row gutter={[24, 24]}>
        {charts.map((chart, index) => (
          <Col key={chart.id} xs={24} xl={chart.width === 50 ? 12 : 24}>
            <ChartContainer
              id={chart.id}
              title={getChartDisplayName(chart)}
              canMoveUp={index > 0}
              canMoveDown={index < charts.length - 1}
              onMoveUp={() => handleChartMove(chart.id, ChartMoveDirection.Up)}
              onMoveDown={() => handleChartMove(chart.id, ChartMoveDirection.Down)}
              onEdit={() => handleChartEdit(chart.id)}
              onDelete={() => handleChartDelete(chart.id)}
            >
              {renderChart(chart)}
            </ChartContainer>
          </Col>
        ))}
      </Row>

      <EditorModal
        visible={modalVisible}
        mode={modalMode}
        type="instance"
        editData={
          editingChart
            ? {
                ...editingChart,
                name: getChartDisplayName(editingChart),
              }
            : undefined
        }
        builtInOptions={builtInOptions}
        statObjOptions={statObjOptions}
        statDimsOptions={statDimsOptions}
        maxXAxisCount={maxXAxisCount}
        onClose={handleModalClose}
        onSubmit={handleModalSubmit}
      />

      <ConfirmModal
        visible={deleteConfirmVisible}
        title={t('analysis.statistics.confirm.deleteTitle')}
        description={t('analysis.statistics.confirm.deleteContent')}
        okText={t('common.confirm')}
        cancelText={t('common.cancel')}
        onOk={handleConfirmDelete}
        onCancel={handleCancelDelete}
      />
    </div>
  );
};

export default InstanceStatistics;
