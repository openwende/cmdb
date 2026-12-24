import React, { useEffect, useState, useCallback, useMemo } from 'react';
import { Select, Spin } from 'antd';
import { useTranslation } from 'react-i18next';
import { listUserDirectory, type AuthUserOption } from '@/api/services/auth';
import { FormComponentProps, SelectOption } from './index';
import './styles.css';

const formatUserOption = (user: AuthUserOption): SelectOption => ({
  label:
    user.display_name && user.display_name !== user.username
      ? `${user.display_name} (${user.username})`
      : user.username,
  value: user.username,
});

const ObjUser: React.FC<FormComponentProps> = ({
  value,
  onChange,
  placeholder,
  disabled = false,
}) => {
  const [users, setUsers] = useState<AuthUserOption[]>([]);
  const [keyword, setKeyword] = useState('');
  const [isLoading, setIsLoading] = useState(false);
  const { t } = useTranslation();

  useEffect(() => {
    let cancelled = false;
    const loadUsers = async () => {
      setIsLoading(true);
      try {
        const resp = await listUserDirectory();
        if (!cancelled) {
          setUsers(resp?.items ?? []);
        }
      } catch {
        if (!cancelled) {
          setUsers([]);
        }
      } finally {
        if (!cancelled) {
          setIsLoading(false);
        }
      }
    };
    void loadUsers();
    return () => {
      cancelled = true;
    };
  }, []);

  const handleSearch = useCallback((searchValue: string) => {
    setKeyword(searchValue.trim().toLowerCase());
  }, []);

  const searchOptions = useMemo(() => {
    const filtered = keyword
      ? users.filter(
          (user) =>
            user.username.toLowerCase().includes(keyword) ||
            user.display_name.toLowerCase().includes(keyword),
        )
      : users;
    return filtered.map(formatUserOption);
  }, [users, keyword]);

  return (
    <Select
      mode="multiple"
      value={value}
      onChange={onChange}
      placeholder={placeholder}
      showSearch
      filterOption={false}
      onSearch={handleSearch}
      options={searchOptions}
      disabled={disabled}
      style={{ width: '100%' }}
      notFoundContent={
        isLoading ? <Spin size="small" /> : t('common.components.formComponents.noMatchPersonnel')
      }
    />
  );
};

export default ObjUser;
