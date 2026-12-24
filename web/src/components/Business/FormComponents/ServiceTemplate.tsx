import React, { useState, useEffect } from 'react';
import { Select } from 'antd';
import { listServiceTemplates, type ServiceTemplateRecord } from '@/api/services/business';
import { useBusinessStore } from '@/store/BusinessStore';
import { FormComponentProps } from './index';
import './styles.css';

const { Option } = Select;

const ServiceTemplate: React.FC<FormComponentProps> = ({
  value,
  onChange,
  placeholder,
  disabled = false,
}) => {
  const currentBusinessId = useBusinessStore((state) => state.currentBusiness?.id);
  const [templates, setTemplates] = useState<ServiceTemplateRecord[]>([]);

  useEffect(() => {
    if (!currentBusinessId) {
      setTemplates([]);
      return;
    }

    let cancelled = false;
    const fetchTemplates = async () => {
      try {
        const resp = await listServiceTemplates(currentBusinessId);
        if (!cancelled) {
          setTemplates(Array.isArray(resp?.data) ? resp.data : []);
        }
      } catch {
        if (!cancelled) {
          setTemplates([]);
        }
      }
    };
    void fetchTemplates();
    return () => {
      cancelled = true;
    };
  }, [currentBusinessId]);

  return (
    <Select
      mode="multiple"
      value={Array.isArray(value) ? value : []}
      onChange={onChange}
      placeholder={placeholder}
      disabled={disabled}
      allowClear
      showSearch
      optionFilterProp="children"
      style={{ width: '100%' }}
    >
      {templates.map((template) => (
        <Option key={template.id} value={template.id}>
          {template.name}
        </Option>
      ))}
    </Select>
  );
};

export default ServiceTemplate;
