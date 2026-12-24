import { beforeEach, describe, expect, it, vi } from 'vitest';
import axios from '@/api/axiosInstance';
import {
  createModel,
  createModelAttribute,
  createModelGroup,
  createModelInstance,
  getModelDetail,
  listModelGroups,
  listModels,
} from '@/api/services/model';

vi.mock('@/api/axiosInstance', () => ({
  default: {
    get: vi.fn(),
    post: vi.fn(),
  },
}));

describe('unified B-set model service', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('lists models from /v1/dynamic-models and adapts fields', async () => {
    vi.mocked(axios.get).mockResolvedValueOnce({
      code: 0,
      data: [
        {
          id: 7,
          uid: 'rack',
          name: '机架',
          classification: 'business',
          group_id: '33333333-3333-3333-3333-333333333333',
          group_name: 'custom_models',
          group_display_name: '自定义模型',
          icon: 'rack',
          is_builtin: false,
          is_mainline: true,
          mainline_scope: 'business',
          mainline_level: 3,
          is_topology_builtin: false,
          mainline_parent_uid: 'set',
          description: '机架模型',
        },
      ],
    });

    const models = await listModels();

    expect(axios.get).toHaveBeenCalledWith('/v1/dynamic-models');
    expect(models).toHaveLength(1);
    expect(models[0]).toMatchObject({
      id: '7',
      name: 'rack',
      display_name: '机架',
      classification: 'business',
      group_name: 'custom_models',
      is_mainline: true,
      mainline_level: 3,
      mainline_parent_uid: 'set',
    });
  });

  it('lists and creates model groups via /v1/model-groups', async () => {
    vi.mocked(axios.get).mockResolvedValueOnce({
      code: 0,
      data: [
        {
          id: 'g1',
          name: 'custom_models',
          display_name: '自定义模型',
          sort_order: 30,
          is_builtin: true,
        },
      ],
    });
    const groups = await listModelGroups();
    expect(axios.get).toHaveBeenCalledWith('/v1/model-groups');
    expect(groups).toHaveLength(1);

    vi.mocked(axios.post).mockResolvedValueOnce({
      code: 0,
      data: { id: 'g2', name: 'db', display_name: '数据库', sort_order: 40, is_builtin: false },
    });
    const created = await createModelGroup({
      name: 'db',
      display_name: '数据库',
      description: '',
      sort_order: 40,
    });
    expect(axios.post).toHaveBeenCalledWith('/v1/model-groups', {
      name: 'db',
      display_name: '数据库',
      description: '',
      sort_order: 40,
    });
    expect(created.name).toBe('db');
  });

  it('loads model detail and attributes from /v1/dynamic-models/:uid', async () => {
    vi.mocked(axios.get)
      .mockResolvedValueOnce({
        code: 0,
        data: { id: 1, uid: 'switch', name: '交换机', classification: 'resource' },
      })
      .mockResolvedValueOnce({
        code: 0,
        data: [
          {
            id: 11,
            model_uid: 'switch',
            field_uid: 'port_count',
            field_name: '端口数',
            field_type: 'int',
            is_required: true,
            is_unique: false,
            is_read_only: false,
            is_system: false,
            sort_order: 10,
            default_value: '48',
          },
        ],
      });

    const detail = await getModelDetail('switch');
    expect(axios.get).toHaveBeenNthCalledWith(1, '/v1/dynamic-models/switch');
    expect(axios.get).toHaveBeenNthCalledWith(2, '/v1/dynamic-models/switch/attributes');
    expect(detail.model.name).toBe('switch');
    expect(detail.attributes[0]).toMatchObject({
      name: 'port_count',
      display_name: '端口数',
      is_editable: true,
      sort_order: 10,
      options: { default: '48' },
    });
  });

  it('creates model, attribute, and mainline instance via B-set endpoints', async () => {
    vi.mocked(axios.post)
      .mockResolvedValueOnce({
        code: 0,
        data: { id: 9, uid: 'rack', name: '机架', is_mainline: true, mainline_parent_uid: 'set' },
      })
      .mockResolvedValueOnce({
        code: 0,
        data: {
          id: 21,
          model_uid: 'rack',
          field_uid: 'region',
          field_name: '区域',
          field_type: 'enum',
          is_required: true,
          is_unique: false,
          is_read_only: false,
          sort_order: 10,
          validators: { enum_values: ['ap', 'eu'] },
        },
      })
      .mockResolvedValueOnce({
        code: 0,
        data: { resource_id: 99, message: '操作成功' },
      });

    await createModel({
      name: 'rack',
      display_name: '机架',
      classification: 'business',
      is_mainline: true,
      mainline_scope: 'business',
      mainline_level: 3,
      mainline_parent_model: 'set',
    });
    expect(axios.post).toHaveBeenNthCalledWith(1, '/v1/dynamic-models', {
      uid: 'rack',
      name: '机架',
      classification: 'business',
      group_id: undefined,
      icon: '',
      description: '',
      is_mainline: true,
      mainline_scope: 'business',
      mainline_level: 3,
      mainline_parent_uid: 'set',
    });

    await createModelAttribute('rack', {
      name: 'region',
      display_name: '区域',
      field_type: 'enum',
      is_required: true,
      is_unique: false,
      is_editable: true,
      sort_order: 10,
      options: { enum_values: ['ap', 'eu'], default: 'ap', placeholder: '选区域' },
    });
    expect(axios.post).toHaveBeenNthCalledWith(2, '/v1/dynamic-models/rack/attributes', {
      field_uid: 'region',
      field_name: '区域',
      field_type: 'enum',
      category: 'config',
      is_required: true,
      is_unique: false,
      is_read_only: false,
      sort_order: 10,
      default_value: 'ap',
      placeholder: '选区域',
      validators: { enum_values: ['ap', 'eu'] },
    });

    const inst = await createModelInstance('rack', {
      business_id: 1001,
      mainline_parent_ref_id: '2',
      properties: { name: 'rack-a' },
    });
    expect(axios.post).toHaveBeenNthCalledWith(3, '/v1/dynamic-models/rack/instances', {
      data: { name: 'rack-a' },
      business_id: 1001,
      mainline_parent_ref_id: '2',
    });
    expect(inst.id).toBe('99');
  });
});
