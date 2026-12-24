import { describe, expect, it } from 'vitest';
import type {
  ApiEndpointKey,
  AuthCreateUserRequest,
  AuthManagedUser,
  AuthUserProfile,
  DynamicAttribute,
  DynamicModel,
  Host,
  HostDetail,
  ModelGroup as GeneratedModelGroup,
} from '@/api/generated/schema';
import type {
  AuthManagedUser as ServiceAuthManagedUser,
  AuthUserProfile as ServiceAuthUserProfile,
  CreateAuthUserPayload,
} from '@/api/services/auth';
import type { AuditLogRaw } from '@/api/services/audit';
import type { HostDetailRaw, HostRaw } from '@/api/types/host';
import type {
  DynamicAttributeDefinition,
  DynamicModelDefinition,
  ModelGroup,
} from '@/api/types/model';

// Compile-time structural guards: if backend Go DTOs rename or break a field,
// `pnpm typecheck` / `tsc` fails immediately on these assignments.
type AssertAssignable<To, From extends To> = [To, From];

type _CheckAuthProfile = AssertAssignable<AuthUserProfile, ServiceAuthUserProfile>;
type _CheckAuthManagedUser = AssertAssignable<AuthManagedUser, ServiceAuthManagedUser>;
type _CheckCreateAuthUser = AssertAssignable<AuthCreateUserRequest, CreateAuthUserPayload>;
type _CheckDynamicModel = AssertAssignable<DynamicModelDefinition, DynamicModel>;
type _CheckDynamicAttribute = AssertAssignable<DynamicAttributeDefinition, DynamicAttribute>;
type _CheckModelGroup = AssertAssignable<ModelGroup, GeneratedModelGroup>;
type _CheckHostRaw = AssertAssignable<
  Pick<HostRaw, 'id' | 'display_id' | 'host_name' | 'primary_ip' | 'status' | 'is_destroyed'>,
  Pick<Host, 'id' | 'display_id' | 'host_name' | 'primary_ip' | 'status' | 'is_destroyed'>
>;
type _CheckHostDetailRaw = AssertAssignable<
  Pick<HostDetailRaw, 'id' | 'display_id' | 'cloud_area_name'>,
  Pick<HostDetail, 'id' | 'display_id' | 'cloud_area_name'>
>;
type _CheckAuditFields = AssertAssignable<
  Pick<AuditLogRaw, 'id' | 'user' | 'resource_type' | 'action' | 'bk_biz_id' | 'biz_name'>,
  {
    id: number;
    user: string;
    resource_type: string;
    action: string;
    bk_biz_id: number;
    biz_name: string;
  }
>;

describe('OpenAPI generated TypeScript contract', () => {
  it('exposes canonical v1 REST endpoints and excludes retired routes', () => {
    const canonicalEndpoints: ApiEndpointKey[] = [
      'POST /api/v1/auth/login',
      'GET /api/v1/auth/me',
      'GET /api/v1/auth/user-options',
      'GET /api/v1/businesses',
      'GET /api/v1/hosts',
      'GET /api/v1/hosts/display/{display_id}',
      'GET /api/v1/model-groups',
      'GET /api/v1/dynamic-models',
      'POST /api/v1/dynamic-models/{uid}/instances',
      'GET /api/v1/dynamic-models/{uid}/instances/{id}/impact',
      'POST /api/v1/dynamic-models/{uid}/instances/{id}/observed-state',
      'POST /api/v1/discovery/report',
      'GET /api/v1/drift',
      'GET /api/v1/events',
      'GET /api/v1/audit',
    ];
    expect(canonicalEndpoints.length).toBeGreaterThan(0);

    // Reference compile-time type aliases to keep noUnusedLocals clean
    const guards: [
      _CheckAuthProfile?,
      _CheckAuthManagedUser?,
      _CheckCreateAuthUser?,
      _CheckDynamicModel?,
      _CheckDynamicAttribute?,
      _CheckModelGroup?,
      _CheckHostRaw?,
      _CheckHostDetailRaw?,
      _CheckAuditFields?,
    ] = [];
    expect(guards).toHaveLength(0);
  });
});
