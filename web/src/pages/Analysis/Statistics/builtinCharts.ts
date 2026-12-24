import { ChartType } from '@/pages/Analysis/Types';

export interface BuiltinChartDefinition {
  configId: number;
  name: string;
  chartType: ChartType;
  width: number;
  xAxisCount: number;
  stacked?: boolean;
}

export const BUILTIN_HOST_CHARTS: BuiltinChartDefinition[] = [
  {
    configId: 3,
    name: '按操作系统类型统计',
    chartType: ChartType.Pie,
    width: 50,
    xAxisCount: 10,
  },
  {
    configId: 4,
    name: '按业务统计',
    chartType: ChartType.Bar,
    width: 50,
    xAxisCount: 10,
  },
  {
    configId: 5,
    name: '按管控区域统计',
    chartType: ChartType.Bar,
    width: 100,
    xAxisCount: 20,
  },
  {
    configId: 6,
    name: '主机数量变化趋势',
    chartType: ChartType.Line,
    width: 100,
    xAxisCount: 20,
  },
];

export const BUILTIN_INSTANCE_CHARTS: BuiltinChartDefinition[] = [
  {
    configId: 7,
    name: '实例数量统计',
    chartType: ChartType.Bar,
    width: 50,
    xAxisCount: 10,
  },
  {
    configId: 8,
    name: '实例变更统计',
    chartType: ChartType.Bar,
    width: 50,
    xAxisCount: 10,
    stacked: true,
  },
];
