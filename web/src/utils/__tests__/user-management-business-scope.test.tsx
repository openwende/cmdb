import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';

import UserManagementPage from '@/pages/Admin/Users';

beforeAll(() => {
  Object.defineProperty(window, 'matchMedia', {
    writable: true,
    value: (query: string) => ({
      matches: false,
      media: query,
      onchange: null,
      addListener: () => {},
      removeListener: () => {},
      addEventListener: () => {},
      removeEventListener: () => {},
      dispatchEvent: () => false,
    }),
  });
});

const mockListAuthUsers = vi.fn();
const mockCreateAuthUser = vi.fn();
const mockUpdateAuthUser = vi.fn();
const mockResetAuthUserPassword = vi.fn();
const mockGetBusinessList = vi.fn();

vi.mock('@/api/services/auth', () => ({
  listAuthUsers: (...args: unknown[]) => mockListAuthUsers(...args),
  createAuthUser: (...args: unknown[]) => mockCreateAuthUser(...args),
  updateAuthUser: (...args: unknown[]) => mockUpdateAuthUser(...args),
  resetAuthUserPassword: (...args: unknown[]) => mockResetAuthUserPassword(...args),
}));

vi.mock('@/api/services/resource', () => ({
  getBusinessList: (...args: unknown[]) => mockGetBusinessList(...args),
}));

const i18n = vi.hoisted(() => {
  const copy: Record<string, string> = {
    'auth.userManagement.title': '用户管理',
    'auth.userManagement.subtitle': '维护账号与业务范围',
    'auth.userManagement.actions.create': '新增用户',
    'auth.userManagement.actions.edit': '编辑用户',
    'auth.userManagement.actions.resetPassword': '重置密码',
    'auth.userManagement.columns.username': '用户名',
    'auth.userManagement.columns.displayName': '显示名称',
    'auth.userManagement.columns.role': '角色',
    'auth.userManagement.columns.businessScope': '授权业务',
    'auth.userManagement.columns.status': '状态',
    'auth.userManagement.columns.lastLoginAt': '最后登录时间',
    'auth.userManagement.columns.updatedAt': '更新时间',
    'auth.userManagement.columns.actions': '操作',
    'auth.userManagement.fields.username': '用户名',
    'auth.userManagement.fields.displayName': '显示名称',
    'auth.userManagement.fields.password': '密码',
    'auth.userManagement.fields.role': '角色',
    'auth.userManagement.fields.status': '状态',
    'auth.userManagement.fields.businessScope': '授权业务',
    'auth.userManagement.roles.admin': '管理员',
    'auth.userManagement.roles.editor': '编辑者',
    'auth.userManagement.roles.viewer': '只读用户',
    'auth.userManagement.status.active': '启用',
    'auth.userManagement.status.disabled': '停用',
    'auth.userManagement.scope.allBusinesses': '全部业务',
    'auth.userManagement.scope.unassigned': '未分配',
    'auth.userManagement.scope.adminHint': '管理员默认拥有全部业务权限',
    'auth.userManagement.scope.help': '非管理员按业务隔离',
    'common.cancel': '取消',
    'common.submit': '提交',
    'common.message.updateSuccess': '更新成功',
    'resource.model.actions.refresh': '刷新',
  };
  return { t: (key: string) => copy[key] || key };
});

vi.mock('react-i18next', () => ({
  useTranslation: () => i18n,
}));

describe('UserManagementPage business scope assignment', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockGetBusinessList.mockResolvedValue({
      code: 0,
      data: {
        items: [
          { id: 101, name: '支付业务', language: 'zh', timezone: 'UTC', sres: [] },
          { id: 102, name: '风控业务', language: 'zh', timezone: 'UTC', sres: [] },
        ],
        total: 2,
      },
    });
    mockListAuthUsers.mockResolvedValue({
      items: [
        {
          id: 'u-admin',
          username: 'admin',
          display_name: '管理员',
          role: 'admin',
          status: 'active',
          business_ids: [],
          created_at: '2026-12-24T00:00:00Z',
          updated_at: '2026-12-24T00:00:00Z',
        },
        {
          id: 'u-editor',
          username: 'editor_pay',
          display_name: '支付运维',
          role: 'editor',
          status: 'active',
          business_ids: [101],
          created_at: '2026-12-24T00:00:00Z',
          updated_at: '2026-12-24T00:00:00Z',
        },
        {
          id: 'u-viewer',
          username: 'viewer_none',
          display_name: '未分配只读',
          role: 'viewer',
          status: 'active',
          business_ids: [],
          created_at: '2026-12-24T00:00:00Z',
          updated_at: '2026-12-24T00:00:00Z',
        },
      ],
      total: 3,
    });
    mockUpdateAuthUser.mockResolvedValue({});
  });

  it('renders authorized business tags for admin, scoped editor, and unassigned viewer', async () => {
    render(<UserManagementPage />);

    await waitFor(() => {
      expect(screen.getByText('支付运维')).toBeInTheDocument();
    });

    expect(screen.getByText('全部业务')).toBeInTheDocument();
    expect(screen.getByText('支付业务')).toBeInTheDocument();
    expect(screen.getByText('未分配')).toBeInTheDocument();
  });

  it('preserves business_ids when submitting edited non-admin user', async () => {
    render(<UserManagementPage />);

    await waitFor(() => {
      expect(screen.getByText('支付运维')).toBeInTheDocument();
    });

    const editButtons = screen.getAllByText('编辑用户');
    fireEvent.click(editButtons[1]);

    await waitFor(() => {
      expect(screen.getByText('非管理员按业务隔离')).toBeInTheDocument();
    });

    fireEvent.click(screen.getAllByText('提 交')[0]);

    await waitFor(() => {
      expect(mockUpdateAuthUser).toHaveBeenCalledWith('u-editor', {
        display_name: '支付运维',
        status: 'active',
        role: 'editor',
        business_ids: [101],
      });
    });
  });
});
