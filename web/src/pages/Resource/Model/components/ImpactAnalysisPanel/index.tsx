import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  Alert,
  Button,
  Descriptions,
  Empty,
  Segmented,
  Select,
  Space,
  Spin,
  Table,
  Tag,
  message,
} from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { ReloadOutlined } from '@ant-design/icons';
import { useTranslation } from 'react-i18next';
import {
  analyzeInstanceImpact,
  type ImpactAnalysisNode,
  type ImpactAnalysisResult,
  type ImpactDirection,
} from '@/api/services/p3Graph';
import './style.css';

interface ImpactAnalysisPanelProps {
  modelUID: string;
  resourceID: string | number;
  modelDisplayNameMap?: Map<string, string>;
}

interface PositionedNode {
  node: ImpactAnalysisNode;
  x: number;
  y: number;
}

const NODE_WIDTH = 176;
const NODE_HEIGHT = 64;
const COL_GAP = 240;
const ROW_GAP = 92;
const PAD_X = 28;
const PAD_Y = 28;

const driftTagColor = (status: string): string => {
  switch (status) {
    case 'drifted':
      return 'error';
    case 'in_sync':
      return 'success';
    default:
      return 'default';
  }
};

const ImpactAnalysisPanel: React.FC<ImpactAnalysisPanelProps> = ({
  modelUID,
  resourceID,
  modelDisplayNameMap,
}) => {
  const { t } = useTranslation();
  const [direction, setDirection] = useState<ImpactDirection>('downstream');
  const [maxDepth, setMaxDepth] = useState<number>(5);
  const [loading, setLoading] = useState<boolean>(false);
  const [result, setResult] = useState<ImpactAnalysisResult | null>(null);
  const [selectedNodeID, setSelectedNodeID] = useState<number | null>(null);

  const loadImpact = useCallback(async () => {
    try {
      setLoading(true);
      const resp = await analyzeInstanceImpact(modelUID, resourceID, {
        direction,
        max_depth: maxDepth,
      });
      setResult(resp.data);
      setSelectedNodeID(resp.data.root.resource_id);
    } catch (error) {
      console.error(error);
      message.error(t('resource.model.impact.loadFailed'));
      setResult(null);
    } finally {
      setLoading(false);
    }
  }, [direction, maxDepth, modelUID, resourceID, t]);

  useEffect(() => {
    void loadImpact();
  }, [loadImpact]);

  const layout = useMemo(() => {
    if (!result) {
      return {
        width: 640,
        height: 180,
        positions: new Map<number, PositionedNode>(),
        allNodes: [] as ImpactAnalysisNode[],
      };
    }

    const allNodes: ImpactAnalysisNode[] = [result.root, ...(result.impacted_nodes || [])];
    const byDepth = new Map<number, ImpactAnalysisNode[]>();
    for (const n of allNodes) {
      const list = byDepth.get(n.depth) ?? [];
      list.push(n);
      byDepth.set(n.depth, list);
    }

    const depths = Array.from(byDepth.keys()).sort((a, b) => a - b);
    let maxRows = 1;
    depths.forEach((d) => {
      const len = byDepth.get(d)?.length ?? 0;
      if (len > maxRows) maxRows = len;
    });

    const positions = new Map<number, PositionedNode>();
    const totalHeight = Math.max(180, PAD_Y * 2 + (maxRows - 1) * ROW_GAP + NODE_HEIGHT);

    depths.forEach((depth, colIdx) => {
      const colNodes = byDepth.get(depth) ?? [];
      const colSpan = (colNodes.length - 1) * ROW_GAP + NODE_HEIGHT;
      const startY = Math.max(PAD_Y, (totalHeight - colSpan) / 2);
      colNodes.forEach((node, rowIdx) => {
        positions.set(node.resource_id, {
          node,
          x: PAD_X + colIdx * COL_GAP,
          y: startY + rowIdx * ROW_GAP,
        });
      });
    });

    const width = Math.max(640, PAD_X * 2 + Math.max(depths.length - 1, 0) * COL_GAP + NODE_WIDTH);
    return { width, height: totalHeight, positions, allNodes };
  }, [result]);

  const selectedNode = useMemo(() => {
    if (!result) return null;
    return layout.allNodes.find((n) => n.resource_id === selectedNodeID) ?? result.root;
  }, [layout.allNodes, result, selectedNodeID]);

  const columns: ColumnsType<ImpactAnalysisNode> = [
    {
      title: t('resource.model.columns.depth'),
      dataIndex: 'depth',
      width: 80,
      render: (d: number) => <Tag color="blue">L{d}</Tag>,
    },
    {
      title: t('resource.model.columns.instanceName'),
      dataIndex: 'name',
      width: 200,
      render: (name: string, record) => (
        <Button
          type="link"
          size="small"
          className="impact-panel__node-link"
          onClick={() => setSelectedNodeID(record.resource_id)}
        >
          {name} (#{record.resource_id})
        </Button>
      ),
    },
    {
      title: t('resource.model.columns.modelName'),
      dataIndex: 'model_uid',
      width: 140,
      render: (uid: string) => modelDisplayNameMap?.get(uid) || uid,
    },
    {
      title: t('resource.model.impact.associationChain'),
      dataIndex: 'association_chain',
      render: (chain?: string[]) =>
        chain && chain.length > 0 ? (
          <Space size={4} wrap>
            {chain.map((edge, idx) => (
              <Tag key={`${edge}-${idx}`}>{edge}</Tag>
            ))}
          </Space>
        ) : (
          '--'
        ),
    },
    {
      title: t('resource.model.impact.driftStatus'),
      dataIndex: 'drift_status',
      width: 120,
      render: (status: string) => (
        <Tag color={driftTagColor(status)}>
          {t(`analysis.drift.status.${status}`, { defaultValue: status })}
        </Tag>
      ),
    },
  ];

  const modelCount = result ? Object.keys(result.summary.by_model || {}).length : 0;

  return (
    <div className="impact-panel">
      <div className="impact-panel__toolbar">
        <Space wrap>
          <Segmented
            value={direction}
            onChange={(val) => setDirection(val as ImpactDirection)}
            options={[
              { value: 'downstream', label: t('resource.model.impact.directions.downstream') },
              { value: 'upstream', label: t('resource.model.impact.directions.upstream') },
              { value: 'both', label: t('resource.model.impact.directions.both') },
            ]}
          />
          <Select
            value={maxDepth}
            onChange={(val) => setMaxDepth(val)}
            style={{ width: 132 }}
            options={[1, 2, 3, 5, 8, 10].map((d) => ({
              value: d,
              label: t('resource.model.impact.maxDepthOption', { depth: d }),
            }))}
          />
        </Space>
        <Button icon={<ReloadOutlined />} onClick={() => void loadImpact()} loading={loading}>
          {t('resource.model.actions.refresh')}
        </Button>
      </div>

      {loading && !result ? (
        <div className="impact-panel__loading">
          <Spin />
        </div>
      ) : !result ? (
        <Empty description={t('resource.model.impact.empty')} />
      ) : (
        <Space direction="vertical" size="middle" style={{ width: '100%' }}>
          <div className="impact-panel__kpis">
            <div className="impact-panel__kpi">
              <div className="impact-panel__kpi-label">
                {t('resource.model.impact.kpis.totalImpacted')}
              </div>
              <div className="impact-panel__kpi-value">{result.summary.total_impacted}</div>
            </div>
            <div className="impact-panel__kpi">
              <div className="impact-panel__kpi-label">
                {t('resource.model.impact.kpis.maxDepth')}
              </div>
              <div className="impact-panel__kpi-value">{result.summary.max_depth_reached}</div>
            </div>
            <div className="impact-panel__kpi">
              <div className="impact-panel__kpi-label">
                {t('resource.model.impact.kpis.driftedCount')}
              </div>
              <div
                className={`impact-panel__kpi-value ${
                  result.summary.drifted_count > 0 ? 'impact-panel__kpi-value--danger' : ''
                }`}
              >
                {result.summary.drifted_count}
              </div>
            </div>
            <div className="impact-panel__kpi">
              <div className="impact-panel__kpi-label">
                {t('resource.model.impact.kpis.modelCount')}
              </div>
              <div className="impact-panel__kpi-value">{modelCount}</div>
            </div>
          </div>

          <div className="impact-panel__canvas-wrap">
            <svg
              className="impact-panel__svg"
              width={layout.width}
              height={layout.height}
              viewBox={`0 0 ${layout.width} ${layout.height}`}
              role="img"
              aria-label={t('resource.model.impact.graphAriaLabel')}
            >
              <defs>
                <marker
                  id="impact-arrow"
                  viewBox="0 0 10 10"
                  refX="9"
                  refY="5"
                  markerWidth="6"
                  markerHeight="6"
                  orient="auto-start-reverse"
                >
                  <path d="M 0 1 L 10 5 L 0 9 z" fill="#8c8c8c" />
                </marker>
              </defs>

              {(result.edges || []).map((edge) => {
                const src = layout.positions.get(edge.source_id);
                const tgt = layout.positions.get(edge.target_id);
                if (!src || !tgt) return null;

                const x1 = src.x + NODE_WIDTH / 2;
                const y1 = src.y + NODE_HEIGHT / 2;
                const x2 = tgt.x + NODE_WIDTH / 2;
                const y2 = tgt.y + NODE_HEIGHT / 2;
                const midX = (x1 + x2) / 2;
                const midY = (y1 + y2) / 2 - 8;

                return (
                  <g key={edge.id} className="impact-panel__edge">
                    <line
                      x1={x1}
                      y1={y1}
                      x2={x2}
                      y2={y2}
                      stroke="#94a3b8"
                      strokeWidth={1.5}
                      markerEnd="url(#impact-arrow)"
                    />
                    <text
                      x={midX}
                      y={midY}
                      textAnchor="middle"
                      className="impact-panel__edge-label"
                    >
                      {edge.association_name || edge.association_uid}
                    </text>
                  </g>
                );
              })}

              {layout.allNodes.map((node) => {
                const pos = layout.positions.get(node.resource_id);
                if (!pos) return null;
                const isSelected = selectedNode?.resource_id === node.resource_id;
                const isDrifted = node.drift_status === 'drifted';

                return (
                  <g
                    key={node.resource_id}
                    transform={`translate(${pos.x}, ${pos.y})`}
                    className={`impact-panel__node ${
                      node.is_root ? 'impact-panel__node--root' : ''
                    } ${isDrifted ? 'impact-panel__node--drifted' : ''} ${
                      isSelected ? 'impact-panel__node--selected' : ''
                    }`}
                    onClick={() => setSelectedNodeID(node.resource_id)}
                  >
                    <rect
                      width={NODE_WIDTH}
                      height={NODE_HEIGHT}
                      rx={8}
                      ry={8}
                      className="impact-panel__node-rect"
                    />
                    <text x={12} y={24} className="impact-panel__node-title">
                      {node.name.length > 18 ? `${node.name.slice(0, 17)}…` : node.name}
                    </text>
                    <text x={12} y={44} className="impact-panel__node-meta">
                      {modelDisplayNameMap?.get(node.model_uid) || node.model_uid} · L{node.depth}
                    </text>
                    {isDrifted ? (
                      <circle cx={NODE_WIDTH - 14} cy={16} r={5} fill="#ff4d4f" />
                    ) : null}
                  </g>
                );
              })}
            </svg>
          </div>

          {selectedNode ? (
            <Descriptions bordered size="small" column={3}>
              <Descriptions.Item label={t('resource.model.columns.instanceName')}>
                {selectedNode.name} (#{selectedNode.resource_id})
              </Descriptions.Item>
              <Descriptions.Item label={t('resource.model.columns.modelName')}>
                {modelDisplayNameMap?.get(selectedNode.model_uid) || selectedNode.model_uid}
              </Descriptions.Item>
              <Descriptions.Item label={t('resource.model.impact.driftStatus')}>
                <Tag color={driftTagColor(selectedNode.drift_status)}>
                  {t(`analysis.drift.status.${selectedNode.drift_status}`, {
                    defaultValue: selectedNode.drift_status,
                  })}
                </Tag>
              </Descriptions.Item>
              <Descriptions.Item label="External Key">
                {selectedNode.external_key || '--'}
              </Descriptions.Item>
              <Descriptions.Item label={t('resource.model.columns.path')} span={2}>
                {(selectedNode.path || []).join(' → ')}
              </Descriptions.Item>
            </Descriptions>
          ) : null}

          {result.impacted_nodes.length === 0 ? (
            <Alert type="info" showIcon message={t('resource.model.impact.noImpactedNodes')} />
          ) : (
            <Table<ImpactAnalysisNode>
              rowKey="resource_id"
              size="small"
              pagination={false}
              dataSource={result.impacted_nodes}
              columns={columns}
            />
          )}
        </Space>
      )}
    </div>
  );
};

export default ImpactAnalysisPanel;
