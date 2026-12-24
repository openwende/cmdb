import React, { useEffect, useState } from 'react';
import { Select } from 'antd';
import { listCloudAreas, type CloudAreaItem } from '@/api/services/resource';
import { FormComponentProps } from './index';
import './styles.css';

const { Option } = Select;

const Foreignkey: React.FC<FormComponentProps> = ({
  value,
  onChange,
  placeholder,
  disabled = false,
}) => {
  const [options, setOptions] = useState<CloudAreaItem[]>([]);

  useEffect(() => {
    let cancelled = false;
    const fetchCloudAreas = async () => {
      try {
        const resp = await listCloudAreas();
        if (!cancelled) {
          setOptions(resp?.data?.items ?? []);
        }
      } catch {
        if (!cancelled) {
          setOptions([]);
        }
      }
    };
    void fetchCloudAreas();
    return () => {
      cancelled = true;
    };
  }, []);

  return (
    <Select
      value={value}
      onChange={onChange}
      placeholder={placeholder}
      disabled={disabled}
      showSearch
      allowClear
      mode="multiple"
      optionFilterProp="children"
      style={{ width: '100%' }}
    >
      {options.map((option) => (
        <Option key={option.id} value={option.id}>
          {option.name}[{option.identifier}]
        </Option>
      ))}
    </Select>
  );
};

export default Foreignkey;
