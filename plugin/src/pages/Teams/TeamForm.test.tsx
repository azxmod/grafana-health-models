import React from 'react';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';

import { TeamDetails } from '../../teams';
import { TeamNotifications } from './TeamForm';

const sendTestCard = jest.fn();
const saveTeam = jest.fn();

jest.mock('../../teams', () => ({
  ...jest.requireActual('../../teams'),
  sendTestCard: (id: string, kind?: string) => sendTestCard(id, kind),
  saveTeam: (id: string, s: unknown) => saveTeam(id, s),
  listContactPoints: () => Promise.resolve(['Mail']),
}));

const team = (over: Partial<TeamDetails> = {}): TeamDetails => ({
  rev: 1,
  id: '7',
  name: 'Payments team',
  settings: { channel: '19:a@thread.tacv2' },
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

describe('TeamNotifications', () => {
  test('sends a test card and shows why it was not delivered, with the next step', async () => {
    const after = team({
      deliveries: {
        teams: {
          at: '2026-11-14T10:00:00Z',
          ok: false,
          error: "The channel wasn't found",
          next: 'Paste the link again',
        },
      },
    });
    sendTestCard.mockResolvedValue(after);
    const onSaved = jest.fn();
    render(<TeamNotifications models={[]} team={team()} onSaved={onSaved} />);
    fireEvent.click(screen.getByRole('button', { name: 'Send a test card' }));
    expect(await screen.findByText("The channel wasn't found. Paste the link again")).toBeInTheDocument();
    expect(sendTestCard).toHaveBeenCalledWith('7', undefined);
    expect(onSaved).toHaveBeenCalledWith(after);
  });

  test('offers no test card without a destination, or to someone who may not change the team', () => {
    const { rerender } = render(
      <TeamNotifications models={[]} team={team({ settings: {} })} onSaved={() => undefined} />
    );
    expect(screen.queryByRole('button', { name: 'Send a test card' })).not.toBeInTheDocument();
    rerender(<TeamNotifications models={[]} team={team({ canEdit: false })} onSaved={() => undefined} />);
    expect(screen.queryByRole('button', { name: 'Send a test card' })).not.toBeInTheDocument();
  });

  test('saves the email addresses it was given, each once, with what it read', async () => {
    saveTeam.mockImplementation(async () => team({ settings: { email: ['a@x.com', 'b@x.com'] } }));
    const onSaved = jest.fn();
    render(<TeamNotifications models={[]} team={team({ settings: {} })} onSaved={onSaved} />);
    fireEvent.change(screen.getByRole('textbox', { name: 'Email to' }), {
      target: { value: 'a@x.com, b@x.com; a@x.com' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Save the notification settings' }));
    await waitFor(() => expect(onSaved).toHaveBeenCalled());
    expect(saveTeam).toHaveBeenCalledWith(
      '7',
      expect.objectContaining({ email: ['a@x.com', 'b@x.com'], rev: 1, expect: { email: [] } })
    );
  });

  test('sends a test email to the saved addresses and shows why it was not delivered', async () => {
    const after = team({
      settings: { email: ['a@x.com'] },
      deliveries: {
        email: {
          at: '2026-11-14T10:00:00Z',
          ok: false,
          error: 'the email was refused',
          next: 'Check the SMTP settings',
        },
      },
    });
    sendTestCard.mockResolvedValue(after);
    render(
      <TeamNotifications models={[]} team={team({ settings: { email: ['a@x.com'] } })} onSaved={() => undefined} />
    );
    fireEvent.click(screen.getByRole('button', { name: 'Send a test email' }));
    expect(await screen.findByText('the email was refused. Check the SMTP settings')).toBeInTheDocument();
    expect(sendTestCard).toHaveBeenCalledWith('7', 'email');
  });

  test('emails the members unless the switch is turned off, and saves it with what it read', async () => {
    saveTeam.mockImplementation(async () => team({ settings: { emailMembers: false } }));
    render(<TeamNotifications models={[]} team={team({ settings: {} })} onSaved={() => undefined} />);
    const sw = screen.getByRole('switch', { name: 'Email the members' });
    expect(sw).toBeChecked();
    fireEvent.click(sw);
    fireEvent.click(screen.getByRole('button', { name: 'Save the notification settings' }));
    await waitFor(() =>
      expect(saveTeam).toHaveBeenCalledWith(
        '7',
        expect.objectContaining({ emailMembers: false, expect: { emailMembers: true } })
      )
    );
  });

  test('offers the test email only with saved addresses', () => {
    render(<TeamNotifications models={[]} team={team({ settings: {} })} onSaved={() => undefined} />);
    expect(screen.getByRole('button', { name: 'Send a test email' })).toHaveAttribute('aria-disabled', 'true');
  });
});

describe('TeamNotifications contact point', () => {
  test('says when the contact point is gone from Grafana, and not when it is there', async () => {
    const { rerender } = render(
      <TeamNotifications
        models={[]}
        team={team({ settings: { contactPoint: 'Old', contactPointMissing: true } })}
        onSaved={() => undefined}
      />
    );
    expect(await screen.findByText('The contact point is gone')).toBeInTheDocument();
    rerender(
      <TeamNotifications models={[]} team={team({ settings: { contactPoint: 'Mail' } })} onSaved={() => undefined} />
    );
    expect(screen.queryByText('The contact point is gone')).not.toBeInTheDocument();
  });
});
