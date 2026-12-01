import React from 'react';
import { of } from 'rxjs';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { PluginType } from '@grafana/data';
import { locationService } from '@grafana/runtime';
import AppConfig, { AppConfigProps, tabFromUrl } from './AppConfig';

const mockFetch = jest.fn(() => of({}));
const mockGet = jest.fn((url: string): Promise<unknown> => new Promise(() => {}));

// Requests never answer unless a test says so: the page shows the plugin settings it was given
jest.mock('@grafana/runtime', () => ({
  ...jest.requireActual('@grafana/runtime'),
  getDataSourceSrv: () => ({ getList: () => [] }),
  getBackendSrv: () => ({ get: (url: string) => mockGet(url), fetch: mockFetch }),
}));

const openTab = (name: RegExp) => fireEvent.click(screen.getByRole('tab', { name }));

const props = (jsonData?: object, secureJsonFields?: Record<string, boolean>) =>
  ({
    plugin: {
      meta: {
        id: 'azxmod-healthmodels-app',
        name: 'AzX Health Models',
        type: PluginType.app,
        enabled: true,
        jsonData,
        secureJsonFields,
      },
    },
    query: {},
  }) as unknown as AppConfigProps;

const sentJson = () => {
  const call = mockFetch.mock.calls[0] as unknown as [{ data: { jsonData: Record<string, unknown> } }];
  return call[0].data.jsonData;
};

describe('Components/AppConfig', () => {
  // The selected tab is in the URL: every test starts on Teams
  beforeEach(() => {
    locationService.replace('/plugins/azxmod-healthmodels-app?page=configuration');
    mockGet.mockImplementation(() => new Promise(() => {}));
    mockFetch.mockClear();
  });

  test('has the tabs by task, Custom models only with a folder', async () => {
    render(<AppConfig {...props({})} />);
    expect((await screen.findAllByRole('tab')).map((t) => t.textContent)).toEqual([
      'Teams',
      'Email',
      'Slack',
      'Directory',
      'Images',
      'Database',
      'Advanced',
    ]);
    openTab(/Images/);
    expect(locationService.getSearchObject().tab).toBe('images');
    openTab(/Teams/);
    expect(locationService.getSearchObject().tab).toBeUndefined();
  });

  test('adds the Custom models tab when the backend has a models folder', async () => {
    mockGet.mockImplementation((url: string) =>
      url.endsWith('custom/status') ? Promise.resolve({ dir: '/etc/models' }) : new Promise(() => {})
    );
    render(<AppConfig {...props({})} />);
    expect(await screen.findByRole('tab', { name: 'Custom models' })).toBeInTheDocument();
  });

  test('Save settings is secondary and enabled only once something changed', async () => {
    render(<AppConfig {...props({ rendering: { enabled: true } })} />);
    openTab(/Images/);
    const save = screen.getByRole('button', { name: 'Save settings' });
    expect(save).toBeDisabled();
    fireEvent.click(screen.getByRole('switch', { name: 'Draw images' }));
    expect(screen.getByTestId('pen')).toBeInTheDocument(); // the tab is marked unsaved
    expect(save).toBeEnabled();
    fireEvent.click(save);
    await waitFor(() => expect(mockFetch).toHaveBeenCalled());
    expect(sentJson().rendering).toEqual({ enabled: false, imageTheme: 'dark' });
  });

  test('the Theme radio shows the saved theme and Save sends it', async () => {
    render(<AppConfig {...props({ rendering: { enabled: true, imageTheme: 'light' } })} />);
    openTab(/Images/);
    expect(screen.getByRole('radio', { name: 'Light' })).toBeChecked();
    fireEvent.click(screen.getByRole('radio', { name: 'Both' }));
    fireEvent.click(screen.getByRole('button', { name: 'Save settings' }));
    await waitFor(() => expect(mockFetch).toHaveBeenCalled());
    expect((sentJson().rendering as { imageTheme: string }).imageTheme).toBe('both');
  });

  test('Linked images need the image storage, and Save sends the choice', async () => {
    const { unmount } = render(<AppConfig {...props({})} />);
    const teams = within(screen.getByRole('radiogroup', { name: 'Teams images' }));
    expect(teams.getByRole('radio', { name: 'Embedded' })).toBeChecked();
    expect(teams.getByRole('radio', { name: 'Linked' })).toBeDisabled();
    unmount();

    render(<AppConfig {...props({ imagesAccount: 'acct', teamsImages: 'linked' })} />);
    expect(
      within(screen.getByRole('radiogroup', { name: 'Teams images' })).getByRole('radio', { name: 'Linked' })
    ).toBeChecked();
    openTab(/Email/);
    fireEvent.click(
      within(screen.getByRole('radiogroup', { name: 'Email images' })).getByRole('radio', { name: 'Linked' })
    );
    fireEvent.click(screen.getByRole('button', { name: 'Save settings' }));
    await waitFor(() => expect(mockFetch).toHaveBeenCalled());
    expect(sentJson()).toMatchObject({ teamsImages: 'linked', emailImages: 'linked' });
  });

  test('the flapping cooldown is on the Advanced tab and Save sends it', async () => {
    render(<AppConfig {...props({})} />);
    openTab(/Advanced/);
    fireEvent.change(screen.getByRole('textbox', { name: 'Reopen within' }), { target: { value: '5' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save settings' }));
    await waitFor(() => expect(mockFetch).toHaveBeenCalled());
    expect(sentJson().reopenWithin).toBe('5');
  });

  test('says nothing about the bot signing in while no bot is set', async () => {
    mockGet.mockImplementation((url: string) =>
      url.endsWith('connections') ? Promise.resolve({ secrets: {}, bot: { ok: true } }) : new Promise(() => {})
    );
    render(<AppConfig {...props({})} />);
    await waitFor(() => expect(mockGet).toHaveBeenCalled());
    expect(screen.queryByText('Signed in')).not.toBeInTheDocument();
  });

  test('shows the bot sign-in by the title of its box once a bot is set', async () => {
    mockGet.mockImplementation((url: string) =>
      url.endsWith('connections')
        ? Promise.resolve({ secrets: { teamsBotAppSecret: true }, bot: { ok: true } })
        : new Promise(() => {})
    );
    render(<AppConfig {...props({ teamsBotAppId: 'a', teamsBotTenantId: 't' }, { teamsBotAppSecret: true })} />);
    expect(await screen.findByText('Signed in')).toBeInTheDocument();
  });

  test('shows the database with its reason, once', async () => {
    render(<AppConfig {...props({})} />);
    openTab(/Database/);
    expect(screen.getByRole('textbox', { name: 'Database file' })).toBeInTheDocument();
    expect(screen.getByRole('textbox', { name: 'History kept' })).toBeInTheDocument();
  });

  test('a provisioned page shows read-only rows with the environment variable, and no Save', async () => {
    render(<AppConfig {...props({ managed: true, historyRetention: '' })} />);

    expect(
      await screen.findByText('Set by provisioning: change these in the environment and restart Grafana.')
    ).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Save settings' })).not.toBeInTheDocument();
    expect(screen.getByText('GRAFANA_TEAMS_BOT_APP_ID')).toBeInTheDocument();
    expect(screen.queryByRole('textbox')).not.toBeInTheDocument();
    openTab(/Database/);
    expect(screen.getAllByText('Default (400d)')).toHaveLength(2);
    openTab(/Images/);
    expect(screen.queryByRole('switch', { name: 'Draw images' })).not.toBeInTheDocument();
    expect(screen.getByText('GRAFANA_RENDERING_ENABLED')).toBeInTheDocument();
  });
});

describe('tabFromUrl', () => {
  test('reads the tab parameter, Teams for none or an unknown one', () => {
    expect(tabFromUrl({ tab: 'images' })).toBe('images');
    expect(tabFromUrl({ page: 'configuration' })).toBe('teams');
    expect(tabFromUrl({ tab: 'rendering' })).toBe('teams');
  });
});
