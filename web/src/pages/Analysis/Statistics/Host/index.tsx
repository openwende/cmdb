import { useState, useEffect, useMemo, useCallback } from 'react';
import { Row, Col, message, Tooltip } from 'antd';
import { useTranslation } from 'react-i18next';
import { PlusSquareOutlined } from '@ant-design/icons';
import dayjs, { type Dayjs } from 'dayjs';
import { ChartContainer, PieChart, BarChart, LineChart, ChartFilters } from '../components/Charts';
import EditorModal, { SelectOption } from '../components/ChartEditorModal';
import ConfirmModal from '@/components/common/ConfirmModal';
import { getHostStatistics } from '@/api/services/resource';
import { listAuditLogs } from '@/api/services/audit';
import { searchObjectAttribute } from '@/api/services/business';
import { ChartConfig, ChartItem, ChartSourceType } from '../../Types';
import { ModalMode, ChartType, ChartMoveDirection } from '@/pages/Analysis/Types';
import { PROPERTY_TYPES } from '@/pages/Business/constants';
import { X_AXIS_COUNT_MAX } from '../components/Charts/constants';
import { BUILTIN_HOST_CHARTS } from '../builtinCharts';
import './style.css';

type PieDatum = { type: string; value: number };
type BarDatum = { category: string; value: number; type?: string };
type LineDatum = { date: string; value: number };
type ChartDatum = PieDatum | BarDatum | LineDatum;

const toPieData = (items: ChartDatum[]): PieDatum[] =>
  items.map((item) => ({
    type: 'type' in item && item.type ? item.type : 'category' in item ? item.category : '',
    value: item.value,
  }));

const toBarData = (items: ChartDatum[]): BarDatum[] =>
  items.map((item) => ({
    category:
      'category' in item
        ? item.category
        : 'type' in item && item.type
          ? item.type
          : 'date' in item
            ? item.date
            : '',
    value: item.value,
    ...('type' in item && item.type ? { type: item.type } : {}),
  }));

const toLineData = (items: ChartDatum[]): LineDatum[] =>
  items.map((item) => ({
    date: 'date' in item ? item.date : 'category' in item ? item.category : '',
    value: item.value,
  }));

const BUILTIN_CHART_IDS = BUILTIN_HOST_CHARTS.map((item) => item.configId);
const HOST_CHART_NAME_KEYS: Record<number, string> = {
  3: 'analysis.statistics.chartNames.host.osType',
  4: 'analysis.statistics.chartNames.host.business',
  5: 'analysis.statistics.chartNames.host.cloudArea',
  6: 'analysis.statistics.chartNames.host.hostCountTrend',
};

const HostStatistics: React.FC = () => {
  const { t } = useTranslation();
  const [charts, setCharts] = useState<ChartItem[]>(() =>
    BUILTIN_HOST_CHARTS.map((config, index) => ({
      id: `host-chart-${config.configId}`,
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
  const [statDimsOptions, setStatDimsOptions] = useState<SelectOption[]>([]);
  const [timeRange, setTimeRange] = useState<Dayjs[]>(() => {
    const end = dayjs();
    const start = end.subtract(6, 'day');
    return [start, end];
  });
  const [modalVisible, setModalVisible] = useState(false);
  const [modalMode, setModalMode] = useState<ModalMode>(ModalMode.Add);
  const [editingChart, setEditingChart] = useState<ChartItem>();
  const [deleteConfirmVisible, setDeleteConfirmVisible] = useState(false);
  const [deletingChartId, setDeletingChartId] = useState<string>();

  useEffect(() => {
    let cancelled = false;
    const loadDimensions = async () => {
      try {
        const attrs = await searchObjectAttribute('host');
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
      } catch {
        if (!cancelled) {
          setStatDimsOptions([]);
        }
      }
    };
    void loadDimensions();
    return () => {
      cancelled = true;
    };
  }, []);

  useEffect(() => {
    let cancelled = false;
    const loadChartData = async () => {
      const next: Record<number, ChartDatum[]> = { 3: [], 4: [], 5: [], 6: [] };
      const [startDate, endDate] =
        timeRange.length === 2
          ? [timeRange[0].format('YYYY-MM-DD'), timeRange[1].format('YYYY-MM-DD')]
          : [undefined, undefined];

      const [statsResult, auditResult] = await Promise.allSettled([
        getHostStatistics(),
        listAuditLogs({
          audit_type: 'host',
          start_time: startDate,
          end_time: endDate,
          page: 1,
          page_size: 200,
        }),
      ]);

      if (statsResult.status === 'fulfilled' && statsResult.value?.data) {
        const { data } = statsResult.value;
        next[3] = (data.by_os_type || []).map((b) => ({ type: b.name, value: b.count }));
        next[4] = (data.by_business || []).map((b) => ({ category: b.name, value: b.count }));
        next[5] = (data.by_cloud_area || []).map((b) => ({ category: b.name, value: b.count }));
      }

      if (auditResult.status === 'fulfilled' && auditResult.value?.data?.info) {
        const countsByDate = new Map<string, number>();
        for (const item of auditResult.value.data.info) {
          const day = String(item.operation_time || '').slice(0, 10);
          if (day) {
            countsByDate.set(day, (countsByDate.get(day) ?? 0) + 1);
          }
        }
        next[6] = Array.from(countsByDate.entries())
          .sort(([a], [b]) => a.localeCompare(b))
          .map(([date, value]) => ({ date, value }));
      }

      if (!cancelled) {
        setChartDatas(next);
      }
    };
    void loadChartData();
    return () => {
      cancelled = true;
    };
  }, [charts, timeRange]);

  const getChartDisplayName = useCallback(
    (chart: Pick<ChartItem, 'configId' | 'name'>) => {
      const nameKey = HOST_CHART_NAME_KEYS[chart.configId];
      return nameKey ? t(nameKey) : chart.name;
    },
    [t],
  );

  const builtInOptions = useMemo(() => {
    return BUILTIN_HOST_CHARTS.map((config, index) => {
      const chart: ChartItem = {
        id: `host-chart-${config.configId}`,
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

  const handleTimeRangeChange = (dates: Dayjs[] | null) => {
    if (dates && dates.length === 2) {
      setTimeRange(dates);
    }
  };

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
        id: `host-chart-${configId}`,
        configId,
        type: formData.chartType as ChartType,
        name: formData.name,
        source: BUILTIN_CHART_IDS.includes(configId) ? ChartSourceType.Builtin : formData.source,
        xAxisCount: formData.xAxisCount,
        order: charts.length + 1,
        width: parseInt(formData.width, 10),
        stacked: false,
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
      case ChartType.Line:
        return <LineChart data={toLineData(data)} />;
      default:
        return <div>{t('analysis.statistics.chart.unknownType')}</div>;
    }
  };

  return (
    <div className="host-statistics">
      <div className="section-header">
        <h3>{t('analysis.statistics.host.title')}</h3>
        <Tooltip title={t('analysis.statistics.modal.addHostChart')}>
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
              showFilters={chart.type === ChartType.Line}
              filters={
                chart.type === ChartType.Line ? (
                  <ChartFilters
                    type="dateRange"
                    value={timeRange}
                    onChange={handleTimeRangeChange}
                  />
                ) : undefined
              }
            >
              {renderChart(chart)}
            </ChartContainer>
          </Col>
        ))}
      </Row>

      <EditorModal
        visible={modalVisible}
        mode={modalMode}
        type="host"
        editData={
          editingChart
            ? {
                ...editingChart,
                name: getChartDisplayName(editingChart),
              }
            : undefined
        }
        builtInOptions={builtInOptions}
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

export default HostStatistics;
