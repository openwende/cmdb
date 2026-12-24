import axios from '../axiosInstance';
import type {
  AuthCreateUserRequest,
  AuthListUsersResponse,
  AuthLoginRequest,
  AuthLoginResponse,
  AuthManagedUser,
  AuthResetPasswordRequest,
  AuthUpdateUserRequest,
  AuthUserOption,
  AuthUserOptionsResponse,
  AuthUserProfile,
  ResetPasswordResponse,
} from '../generated/schema';

export type {
  AuthListUsersResponse,
  AuthLoginRequest,
  AuthLoginResponse,
  AuthManagedUser,
  AuthUserOption,
  AuthUserOptionsResponse,
  AuthUserProfile,
};

export type CreateAuthUserPayload = AuthCreateUserRequest;
export type UpdateAuthUserPayload = AuthUpdateUserRequest;

export const login = async (payload: AuthLoginRequest): Promise<AuthLoginResponse> => {
  return axios.post('/v1/auth/login', payload);
};

export const getCurrentUser = async (): Promise<AuthUserProfile> => {
  return axios.get('/v1/auth/me');
};

export const listAuthUsers = async (): Promise<AuthListUsersResponse> => {
  return axios.get('/v1/auth/users');
};

export const listUserDirectory = async (): Promise<AuthUserOptionsResponse> => {
  return axios.get('/v1/auth/user-options');
};

export const createAuthUser = async (payload: CreateAuthUserPayload): Promise<AuthManagedUser> => {
  return axios.post('/v1/auth/users', payload);
};

export const updateAuthUser = async (
  userID: string,
  payload: UpdateAuthUserPayload,
): Promise<AuthManagedUser> => {
  return axios.put(`/v1/auth/users/${userID}`, payload);
};

export const resetAuthUserPassword = async (
  userID: string,
  payload: AuthResetPasswordRequest,
): Promise<ResetPasswordResponse> => {
  return axios.put(`/v1/auth/users/${userID}/password`, payload);
};
