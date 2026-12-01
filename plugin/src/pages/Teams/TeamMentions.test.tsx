import React from 'react';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';

import { TeamDetails } from '../../teams';
import { TeamMentions } from './TeamMentions';

// The real picker lists its options in a virtual list that has no height in jsdom: a button stands for it
jest.mock('@grafana/ui', () => ({
  ...jest.requireActual('@grafana/ui'),
  MultiCombobox: ({ disabled, onChange }: { disabled?: boolean; onChange: (v: Array<{ value: string }>) => void }) => (
    <button disabled={disabled} onClick={() => onChange([{ value: 'custom/example-shop-payments' }])}>
      Pick example-shop-payments
    </button>
  ),
}));

const saveTeam = jest.fn();
const readTags = jest.fn();

jest.mock('../../teams', () => ({
  ...jest.requireActual('../../teams'),
  saveTeam: (id: string, s: unknown) => saveTeam(id, s),
  readTags: (id: string) => readTags(id),
}));

const team = (over: Partial<TeamDetails> = {}, settings = {}): TeamDetails => ({
  rev: 3,
  id: '7',
  name: 'Payments team',
  settings: {
    channel: '19:a@thread.tacv2',
    teamsTeam: '0b1c2d3e-4f50-4162-8394-a5b6c7d8e9f0',
    mentions: [{ tag: 't1', name: 'oncall', rules: { Unhealthy: 'once' } }],
    ...settings,
  },
  owns: [],
  subscriptions: [],
  mutes: [],
  canEdit: true,
  canMute: true,
  member: true,
  admins: [],
  adminCount: 0,
  deliveries: {},
  ...over,
});

describe('TeamMentions', () => {
  beforeEach(() => {
    saveTeam.mockReset();
    readTags.mockReset();
    readTags.mockResolvedValue({ tags: [{ id: 't1', name: 'oncall' }] });
  });

  test('saves a changed rule with the mentions it read', async () => {
    saveTeam.mockImplementation(async () => team());
    render(<TeamMentions team={team()} onSaved={() => undefined} />);
    fireEvent.click((await screen.findAllByRole('radio', { name: 'Every change' }))[1]);
    fireEvent.click(screen.getByRole('button', { name: 'Save the mentions' }));
    await waitFor(() => expect(saveTeam).toHaveBeenCalled());
    const [id, body] = saveTeam.mock.calls[0];
    expect(id).toBe('7');
    expect(body.mentions).toEqual([{ tag: 't1', name: 'oncall', rules: { Unhealthy: 'once', Degraded: 'every' } }]);
    expect(body.expect.mentions).toEqual([{ tag: 't1', name: 'oncall', rules: { Unhealthy: 'once' } }]);
    expect(body.rev).toBe(3);
  });

  test('says why the tags cannot be listed, and offers no editing to someone who may not change the team', async () => {
    readTags.mockResolvedValue({ tags: [], problem: 'Paste the channel link' });
    const { rerender } = render(<TeamMentions team={team()} onSaved={() => undefined} />);
    expect(await screen.findByText(/Paste the channel link/)).toBeInTheDocument();
    rerender(<TeamMentions team={team({ canEdit: false })} onSaved={() => undefined} />);
    expect(screen.queryByRole('button', { name: 'Save the mentions' })).not.toBeInTheDocument();
  });

  test('a team on a Workflow link is told mentions need the bot', () => {
    render(<TeamMentions team={team({}, { workflowSet: true })} onSaved={() => undefined} />);
    expect(screen.getByText(/Workflow link/)).toBeInTheDocument();
    expect(readTags).not.toHaveBeenCalled();
  });

  test('limits a tag to the models picked and keeps the pattern a file gave', async () => {
    saveTeam.mockImplementation(async () => team());
    const models = [
      { value: 'custom/example-shop', label: 'example-shop' },
      { value: 'custom/example-shop-payments', label: 'example-shop-payments · in example-shop' },
    ];
    render(
      <TeamMentions
        team={team({}, { mentions: [{ tag: 't1', name: 'oncall', rules: { Unhealthy: 'once' }, match: 'hm-*' }] })}
        models={models}
        onSaved={() => undefined}
      />
    );
    expect(await screen.findByText(/models named hm-\*/)).toBeInTheDocument();
    fireEvent.click(within(screen.getByRole('group', { name: 'Models of oncall' })).getByRole('button'));
    fireEvent.click(screen.getByRole('button', { name: 'Save the mentions' }));
    await waitFor(() => expect(saveTeam).toHaveBeenCalled());
    expect(saveTeam.mock.calls[0][1].mentions).toEqual([
      {
        tag: 't1',
        name: 'oncall',
        rules: { Unhealthy: 'once' },
        match: 'hm-*',
        models: ['custom/example-shop-payments'],
      },
    ]);
  });

  test('mentions the settings file sets are read-only and marked', async () => {
    render(<TeamMentions team={team({ provisioned: ['mentions'] })} onSaved={() => undefined} />);
    expect(within(await screen.findByRole('group', { name: 'Models of oncall' })).getByRole('button')).toBeDisabled();
    expect(screen.getAllByRole('radio', { name: 'Every change' })[0]).toBeDisabled();
    expect(screen.queryByRole('button', { name: 'Save the mentions' })).not.toBeInTheDocument();
  });
});
