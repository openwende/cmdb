import axios from '../axiosInstance';
import {
  CreateModelAttributePayload,
  CreateModelGroupPayload,
  CreateModelInstancePayload,
  CreateModelPayload,
  DynamicAttributeDefinition,
  DynamicModelDefinition,
  ModelAttribute,
  ModelDefinition,
  ModelDetailResponse,
  ModelGroup,
  ModelInstance,
} from '../types/model';

interface ApiEnvelope<T> {
  code: number;
  data: T;
  message?: string;
}

const URLS = {
  dynamicModels: '/v1/dynamic-models',
  modelGroups: '/v1/model-groups',
};

const toModelDefinition = (raw: DynamicModelDefinition): ModelDefinition => ({
  id: String(raw.id),
  name: raw.uid,
  display_name: raw.name,
  classification: raw.classification || 'resource',
  group_id: raw.group_id ?? null,
  group_name: raw.group_name,
  group_display_name: raw.group_display_name,
  icon: raw.icon || '',
  is_builtin: Boolean(raw.is_builtin),
  is_mainline: Boolean(raw.is_mainline),
  mainline_scope: raw.mainline_scope || 'none',
  mainline_level: raw.mainline_level ?? null,
  is_topology_builtin: Boolean(raw.is_topology_builtin),
  mainline_parent_uid: raw.mainline_parent_uid ?? null,
  description: raw.description || '',
  created_at: raw.created_at,
  updated_at: raw.updated_at,
});

const toModelAttribute = (raw: DynamicAttributeDefinition): ModelAttribute => {
  const options: Record<string, unknown> =
    raw.validators && typeof raw.validators === 'object' ? { ...raw.validators } : {};
  if (raw.default_value) {
    options.default = raw.default_value;
  }
  if (raw.placeholder) {
    options.placeholder = raw.placeholder;
  }
  if (raw.unit) {
    options.unit = raw.unit;
  }

  return {
    id: String(raw.id),
    model_id: raw.model_uid,
    name: raw.field_uid,
    display_name: raw.field_name,
    field_type: raw.field_type,
    is_required: Boolean(raw.is_required),
    is_unique: Boolean(raw.is_unique),
    is_editable: !raw.is_read_only,
    is_system: Boolean(raw.is_system),
    sort_order: raw.sort_order ?? 0,
    options,
    created_at: raw.created_at,
    updated_at: raw.updated_at,
  };
};

export const listDynamicModels = async (): Promise<DynamicModelDefinition[]> => {
  const response: ApiEnvelope<DynamicModelDefinition[]> = await axios.get(URLS.dynamicModels);
  return response.data || [];
};

export const listModels = async (): Promise<ModelDefinition[]> => {
  const items = await listDynamicModels();
  return items.map(toModelDefinition);
};

export const listModelGroups = async (): Promise<ModelGroup[]> => {
  const response: ApiEnvelope<ModelGroup[]> = await axios.get(URLS.modelGroups);
  return response.data || [];
};

export const createModelGroup = async (data: CreateModelGroupPayload): Promise<ModelGroup> => {
  const response: ApiEnvelope<ModelGroup> = await axios.post(URLS.modelGroups, data);
  return response.data;
};

export const getModelDetail = async (uid: string): Promise<ModelDetailResponse> => {
  const encodedUID = encodeURIComponent(uid);
  const [modelResp, attrsResp] = await Promise.all([
    axios.get<unknown, ApiEnvelope<DynamicModelDefinition>>(`${URLS.dynamicModels}/${encodedUID}`),
    axios.get<unknown, ApiEnvelope<DynamicAttributeDefinition[]>>(
      `${URLS.dynamicModels}/${encodedUID}/attributes`,
    ),
  ]);

  return {
    model: toModelDefinition(modelResp.data),
    attributes: (attrsResp.data || []).map(toModelAttribute),
  };
};

export const createModel = async (data: CreateModelPayload): Promise<ModelDefinition> => {
  const response: ApiEnvelope<DynamicModelDefinition> = await axios.post(URLS.dynamicModels, {
    uid: data.name,
    name: data.display_name,
    classification: data.classification,
    group_id: data.group_id,
    icon: data.icon || '',
    description: data.description || '',
    is_mainline: data.is_mainline,
    mainline_scope: data.mainline_scope,
    mainline_level: data.mainline_level,
    mainline_parent_uid: data.mainline_parent_model || undefined,
  });
  return toModelDefinition(response.data);
};

export const createModelAttribute = async (
  uid: string,
  data: CreateModelAttributePayload,
): Promise<ModelAttribute> => {
  const options = data.options || {};
  const validators =
    options.enum_values && options.enum_values.length > 0
      ? { enum_values: options.enum_values }
      : undefined;

  const response: ApiEnvelope<DynamicAttributeDefinition> = await axios.post(
    `${URLS.dynamicModels}/${encodeURIComponent(uid)}/attributes`,
    {
      field_uid: data.name,
      field_name: data.display_name,
      field_type: data.field_type,
      category: 'config',
      is_required: data.is_required,
      is_unique: data.is_unique,
      is_read_only: data.is_editable === false,
      sort_order: data.sort_order ?? 0,
      default_value:
        options.default !== undefined && options.default !== null ? String(options.default) : '',
      placeholder: options.placeholder || '',
      validators,
    },
  );
  return toModelAttribute(response.data);
};

export const createModelInstance = async (
  uid: string,
  data: CreateModelInstancePayload,
): Promise<ModelInstance> => {
  const response: ApiEnvelope<{ resource_id: number; message?: string }> = await axios.post(
    `${URLS.dynamicModels}/${encodeURIComponent(uid)}/instances`,
    {
      data: data.properties,
      business_id: data.business_id,
      mainline_parent_ref_id: data.mainline_parent_ref_id,
    },
  );

  return {
    id: String(response.data?.resource_id ?? ''),
    model_id: uid,
    tenant_id: '',
    business_id: data.business_id ?? null,
    properties: data.properties,
    model_name: uid,
  };
};
