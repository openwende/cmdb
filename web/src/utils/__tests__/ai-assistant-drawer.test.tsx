import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';

const api = vi.hoisted(() => ({
  streamAIChat: vi.fn(),
  listAIConversations: vi.fn(),
  getAIConversationMessages: vi.fn(),
  deleteAIConversation: vi.fn(),
  getKnowledgeSection: vi.fn(),
}));

vi.mock('@/api/services/aiChat', async () => {
  const actual =
    await vi.importActual<typeof import('@/api/services/aiChat')>('@/api/services/aiChat');
  return { ...actual, ...api };
});

vi.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: (key: string, options?: { defaultValue?: string }) =>
      key.startsWith('aiAssistant.tools.unknown') && options?.defaultValue
        ? options.defaultValue
        : key,
  }),
}));

import AIAssistantDrawer from '@/components/AIAssistant/AIAssistantDrawer';
import AIAssistantEntry from '@/components/Layout/Header/Function/aiAssistant';
import { useAIAssistantSceneStore } from '@/store/AIAssistantSceneStore';

// jsdom 缺这几个浏览器 API：AntD 响应式、Bubble.List 自动滚动、ThoughtChain 标题溢出检测
beforeAll(() => {
  Element.prototype.scrollTo = vi.fn() as unknown as Element['scrollTo'];
  vi.stubGlobal(
    'ResizeObserver',
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    },
  );
  Object.defineProperty(window, 'matchMedia', {
    writable: true,
    value: (query: string) => ({
      matches: false,
      media: query,
      onchange: null,
      addListener: vi.fn(),
      removeListener: vi.fn(),
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      dispatchEvent: vi.fn(),
    }),
  });
});

const renderDrawer = () =>
  render(
    <MemoryRouter>
      <AIAssistantDrawer />
    </MemoryRouter>,
  );

describe('AI assistant drawer', () => {
  beforeEach(() => {
    useAIAssistantSceneStore.getState().reset();
    api.listAIConversations.mockResolvedValue({
      items: [
        {
          conversation_id: 'conv-a',
          title: '10.20.1.11 为什么同时在两个模块？',
          created_at: '2026-10-12T09:16:55Z',
          updated_at: '2026-10-12T09:17:13Z',
        },
      ],
    });
  });

  it('shows the welcome state and sends an example question', async () => {
    api.streamAIChat.mockResolvedValue(undefined);
    useAIAssistantSceneStore.setState({ open: true });
    const user = userEvent.setup();
    renderDrawer();

    expect(await screen.findByText('aiAssistant.welcome.title')).toBeInTheDocument();
    const prompt = screen.getByText('aiAssistant.welcome.prompts.hostModules');
    expect(screen.getByText('aiAssistant.welcome.prompts.faultVsReclaim')).toBeInTheDocument();
    expect(screen.getByText('aiAssistant.welcome.prompts.recentReclaim')).toBeInTheDocument();

    await user.click(prompt);
    await waitFor(() =>
      expect(api.streamAIChat).toHaveBeenCalledWith(
        expect.objectContaining({ message: 'aiAssistant.welcome.prompts.hostModules' }),
      ),
    );
  });

  it('renders tool steps, answer, stopped tag and stats without reasoning', async () => {
    useAIAssistantSceneStore.setState({
      open: true,
      activeConversationId: 'conv-a',
      messages: [
        { key: 'u1', role: 'user', content: '问题' },
        {
          key: 'a1',
          role: 'assistant',
          content: '### 结论\n见 [record_id=613]',
          reasoning: '先查主机',
          status: 'done',
          steps: [
            {
              id: 'c1',
              name: 'get_host',
              input: { ip: '10.20.1.11' },
              output: '{"host_id":43}',
              status: 'success',
              startedAt: 0,
              elapsedMs: 123,
            },
            { id: 'c2', name: 'unknown_tool', status: 'pending', startedAt: 0 },
          ],
          stats: { toolCalls: 2, elapsedMs: 17361, inputTokens: 100, outputTokens: 20 },
        },
        { key: 'u2', role: 'user', content: '追问' },
        { key: 'a2', role: 'assistant', content: '一半', status: 'stopped' },
      ],
    });
    renderDrawer();

    expect(await screen.findByText('aiAssistant.tools.get_host')).toBeInTheDocument();
    // 思考过程不显示
    expect(screen.queryByText('先查主机')).not.toBeInTheDocument();
    expect(screen.getByText('unknown_tool')).toBeInTheDocument();
    expect(screen.getByText('aiAssistant.steps.interrupted')).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: '结论' })).toBeInTheDocument();
    expect(screen.getByText('aiAssistant.citation.record')).toBeInTheDocument();
    expect(screen.getByText('aiAssistant.message.stopped')).toBeInTheDocument();
    expect(screen.getByText('aiAssistant.message.stats')).toBeInTheDocument();
  });

  it('shows the current phase and elapsed time while streaming', async () => {
    const fixedNow = 1_700_000_012_000;
    vi.spyOn(Date, 'now').mockReturnValue(fixedNow);
    useAIAssistantSceneStore.setState({
      open: true,
      activeConversationId: 'conv-a',
      messages: [
        { key: 'u1', role: 'user', content: '问题' },
        {
          key: 'a1',
          role: 'assistant',
          content: '',
          status: 'streaming',
          startedAt: fixedNow - 12_000,
          phase: 'tool',
          steps: [{ id: 'c1', name: 'get_host', status: 'pending', startedAt: 0 }],
        },
      ],
    });
    renderDrawer();

    const status = await screen.findByRole('status');
    expect(status).toHaveTextContent('aiAssistant.status.tool');
    expect(status).toHaveTextContent('12 s');
  });

  it('scrolls the list to the bottom after sending even when scrolled up', async () => {
    api.streamAIChat.mockResolvedValue(undefined);
    useAIAssistantSceneStore.setState({
      open: true,
      activeConversationId: 'conv-a',
      messages: [
        { key: 'u1', role: 'user', content: '问题' },
        { key: 'a1', role: 'assistant', content: '回答', status: 'done' },
      ],
    });
    const user = userEvent.setup();
    renderDrawer();
    await screen.findByText('回答');

    // 模拟用户往上滚过：离底部 600px，Bubble.List 记为"不在底部"
    const list = document.querySelector<HTMLElement>('.ai-chat__list')!;
    Object.defineProperty(list, 'scrollHeight', { configurable: true, value: 1000 });
    Object.defineProperty(list, 'clientHeight', { configurable: true, value: 300 });
    list.scrollTop = 100;
    fireEvent.scroll(list);
    const scrollTo = vi.mocked(Element.prototype.scrollTo);
    scrollTo.mockClear();

    await user.type(screen.getByRole('textbox'), '追问{Enter}');
    await waitFor(() => expect(api.streamAIChat).toHaveBeenCalled());

    const listCalls = scrollTo.mock.calls.filter((_, i) => scrollTo.mock.contexts[i] === list);
    expect(listCalls).toContainEqual([{ top: 1000, behavior: 'instant' }]);
  });

  it('lists history conversations', async () => {
    useAIAssistantSceneStore.setState({ open: true, view: 'history' });
    renderDrawer();
    expect(await screen.findByText('10.20.1.11 为什么同时在两个模块？')).toBeInTheDocument();
    expect(api.listAIConversations).toHaveBeenCalled();
  });
});

describe('AI assistant layout', () => {
  beforeEach(() => {
    useAIAssistantSceneStore.getState().reset();
    api.listAIConversations.mockResolvedValue({ items: [] });
  });

  it('starts the drawer below the header so the entry button stays clickable', async () => {
    useAIAssistantSceneStore.setState({ open: true });
    renderDrawer();
    await screen.findByText('aiAssistant.welcome.title');
    const root = document.querySelector<HTMLElement>('.ai-assistant-drawer');
    expect(root?.style.top).toBe('var(--header-height)');
  });

  it('keeps the title on one line with the full text as a tooltip in both views', async () => {
    const user = userEvent.setup();
    useAIAssistantSceneStore.setState({ open: true });
    renderDrawer();
    await screen.findByText('aiAssistant.welcome.title');

    const title = () => document.querySelector('.ant-drawer-title .ai-assistant-drawer__title');
    expect(title()).toHaveTextContent('aiAssistant.title');
    expect(title()).toHaveAttribute('title', 'aiAssistant.title');

    // 历史视图多一个"返回对话"按钮，标题同样单行截断、带完整提示
    await user.click(screen.getByRole('button', { name: /aiAssistant.history.title/ }));
    expect(
      await screen.findByRole('button', { name: /aiAssistant.backToChat/ }),
    ).toBeInTheDocument();
    expect(title()).toHaveAttribute('title', 'aiAssistant.title');
  });

  it('shows only the icon on narrow screens and toggles the drawer', async () => {
    const user = userEvent.setup();
    window.innerWidth = 1024;
    const { unmount } = render(<AIAssistantEntry />);
    const button = screen.getByRole('button', { name: 'aiAssistant.entry' });
    expect(button).not.toHaveTextContent('aiAssistant.entry');
    await user.click(button);
    expect(useAIAssistantSceneStore.getState().open).toBe(true);
    await user.click(button);
    expect(useAIAssistantSceneStore.getState().open).toBe(false);
    unmount();

    // 1440 以下只显示图标（不分语言），1280 也不带文字，给英文主菜单让出空间
    window.innerWidth = 1280;
    const { unmount: unmount1280 } = render(<AIAssistantEntry />);
    expect(screen.getByRole('button', { name: 'aiAssistant.entry' })).not.toHaveTextContent(
      'aiAssistant.entry',
    );
    unmount1280();

    window.innerWidth = 1440;
    render(<AIAssistantEntry />);
    expect(screen.getByRole('button', { name: 'aiAssistant.entry' })).toHaveTextContent(
      'aiAssistant.entry',
    );
    window.innerWidth = 1024;
  });
});
