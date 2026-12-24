import js from '@eslint/js';
import globals from 'globals';
import reactHooks from 'eslint-plugin-react-hooks';
import reactRefresh from 'eslint-plugin-react-refresh';
import tseslint from 'typescript-eslint';

export default tseslint.config(
  { ignores: ['dist', 'playwright-report', 'test-results'] },
  {
    extends: [js.configs.recommended, ...tseslint.configs.recommended],
    files: ['**/*.{ts,tsx}'],
    languageOptions: {
      ecmaVersion: 2020,
      globals: globals.browser,
    },
    plugins: {
      'react-hooks': reactHooks,
      'react-refresh': reactRefresh,
    },
    rules: {
      ...reactHooks.configs.recommended.rules,
      'react-refresh/only-export-components': ['warn', { allowConstantExport: true }],
      '@typescript-eslint/no-explicit-any': 'warn',
      '@typescript-eslint/ban-ts-comment': 'error',
      '@typescript-eslint/no-unused-vars': [
        'error',
        { argsIgnorePattern: '^_', varsIgnorePattern: '^_' },
      ],
      'no-console': ['error', { allow: ['warn', 'error'] }],
      'no-restricted-imports': [
        'error',
        {
          patterns: [
            {
              group: ['@/mock', '@/mock/*', '**/mock/*'],
              message:
                'Mock data modules are retired. Wire components to typed APIs in src/api/services/.',
            },
          ],
        },
      ],
    },
  },
  {
    files: ['src/pages/**/*.{ts,tsx}', 'src/components/**/*.{ts,tsx}'],
    ignores: ['**/*.test.{ts,tsx}', '**/*.spec.{ts,tsx}'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          paths: [
            {
              name: 'axios',
              message:
                'Do not call axios directly from UI components or pages. Add a typed function in src/api/services/ instead.',
            },
            {
              name: '@/api/axiosInstance',
              message:
                'Do not import axiosInstance directly from UI components or pages. Use src/api/services/ instead.',
            },
          ],
          patterns: [
            {
              group: ['@/mock', '@/mock/*', '**/mock/*'],
              message:
                'Mock data modules are retired. Wire components to typed APIs in src/api/services/.',
            },
          ],
        },
      ],
      'no-restricted-syntax': [
        'error',
        {
          selector:
            'Literal[value=/\\x2fapi\\x2fv2\\b|\\x2f(?:api\\x2f)?v1\\x2fmodels(?:\\x2f|$)/]',
          message:
            'Legacy /api/v1/models (A-set) and /api/v2 endpoints are retired. Use /v1/dynamic-models/* or /v1/model-groups.',
        },
        {
          selector:
            'TemplateElement[value.raw=/\\x2fapi\\x2fv2\\b|\\x2f(?:api\\x2f)?v1\\x2fmodels(?:\\x2f|$)/]',
          message:
            'Legacy /api/v1/models (A-set) and /api/v2 endpoints are retired. Use /v1/dynamic-models/* or /v1/model-groups.',
        },
      ],
    },
  },
  {
    files: ['src/api/**/*.{ts,tsx}'],
    ignores: ['**/*.test.{ts,tsx}', '**/*.spec.{ts,tsx}'],
    rules: {
      'no-restricted-syntax': [
        'error',
        {
          selector:
            'Literal[value=/\\x2fapi\\x2fv2\\b|\\x2f(?:api\\x2f)?v1\\x2fmodels(?:\\x2f|$)/]',
          message:
            'Legacy /api/v1/models (A-set) and /api/v2 endpoints are retired. Use /v1/dynamic-models/* or /v1/model-groups.',
        },
        {
          selector:
            'TemplateElement[value.raw=/\\x2fapi\\x2fv2\\b|\\x2f(?:api\\x2f)?v1\\x2fmodels(?:\\x2f|$)/]',
          message:
            'Legacy /api/v1/models (A-set) and /api/v2 endpoints are retired. Use /v1/dynamic-models/* or /v1/model-groups.',
        },
      ],
    },
  },
  {
    files: [
      'e2e/**/*.{ts,tsx}',
      'src/pages/Analysis/Statistics/Host/index.tsx',
      'src/pages/Analysis/Statistics/Instance/index.tsx',
      'src/pages/Analysis/Statistics/builtinCharts.ts',
      'src/pages/Resource/Host/DeleteHistory/index.tsx',
      'src/pages/Resource/Host/components/OperationDetails/index.tsx',
      'src/components/Business/FormComponents/ObjUser.tsx',
      'src/components/Business/FormComponents/Foreignkey.tsx',
      'src/components/Business/FormComponents/ServiceTemplate.tsx',
      'src/api/generated/**/*.{ts,tsx}',
      'src/api/services/auth.ts',
      'src/api/services/audit.ts',
      'src/api/services/model.ts',
      'src/api/services/modelRelation.ts',
      'src/api/services/p3Graph.ts',
      'src/pages/Analysis/Drift/**/*.{ts,tsx}',
      'src/pages/Analysis/Events/**/*.{ts,tsx}',
      'src/pages/Resource/Model/components/ImpactAnalysisPanel/**/*.{ts,tsx}',
    ],
    rules: {
      '@typescript-eslint/no-explicit-any': 'error',
    },
  },
);
