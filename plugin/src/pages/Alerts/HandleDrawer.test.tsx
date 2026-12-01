import React from 'react';
import { MemoryRouter } from 'react-router-dom';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';

import { FiringAlert } from '../HealthModels/firing';
import { HandleState } from './handleResource';
import { HandleDrawer } from './HandleDrawer';

const readHandle = jest.fn();
const muteAlert = jest.fn();
const unmuteAlert = jest.fn();
const resolveAlert = jest.fn();

jest.mock('./handleResource', () => ({
  ...jest.requireActual('./handleResource'),
  readHandle: (card: string) => readHandle(card),
  muteAlert: (card: string, duration: string, reason?: string) => muteAlert(card, duration, reason),
  unmuteAlert: (card: string, seen?: string) => unmuteAlert(card, seen),
  resolveAlert: (card: string, reason?: string) => resolveAlert(card, reason),
}));
const readTimeline = jest.fn();
jest.mock('./timelineResource', () => ({
  ...jest.requireActual('./timelineResource'),
  readTimeline: (of: unknown) => readTimeline(of),
}));
jest.mock('../../teams', () => ({
  ...jest.requireActual('../../teams'),
  listTeams: () =>
    Promise.resolve([
      { id: '2', name: 'Application team' },
      { id: '1', name: 'Platform team' },
    ]),
}));

const state = (over: Partial<HandleState> = {}): HandleState => ({
  modelId: 'custom/online-shop',
  model: 'online-shop',
  entity: 'checkout',
  commitment: 'Checkout',
  severity: 'Sev1',
  state: 'Unhealthy',
  fired: Date.UTC(2026, 10, 20, 12, 55),
  teams: [
    { team: '2', card: 'k2', canMute: true },
    { team: '1', follow: true, card: 'k1', canMute: true },
  ],
  canResolve: true,
  canMute: true,
  ...over,
});

const alert: FiringAlert = {
  dsUid: 'ds',
  modelId: 'custom/testdata-states',
  modelName: 'testdata-states',
  entity: 'Always unhealthy',
  entityName: 'unhealthy',
  severity: 'Sev1',
  fired: Date.UTC(2026, 10, 20, 12, 44),
};

const open = (props: Partial<React.ComponentProps<typeof HandleDrawer>> = {}) =>
  render(
    <MemoryRouter>
      <HandleDrawer card="k2" option="mute" onClose={jest.fn()} onChanged={jest.fn()} {...props} />
    </MemoryRouter>
  );

beforeEach(() => {
  jest.resetAllMocks();
  readTimeline.mockResolvedValue({ events: [], alert: {}, recordedFrom: 0 });
});

describe('HandleDrawer', () => {
  test('mutes the alert for a while, with a reason, and says what happened', async () => {
    readHandle.mockResolvedValue(state());
    muteAlert.mockResolvedValue({ message: 'No new card for this alert while it is muted.' });
    const onChanged = jest.fn();
    open({ onChanged });
    expect(await screen.findByRole('heading', { name: 'Checkout' })).toBeInTheDocument();
    // No team to pick: the mute is the alert's
    expect(screen.queryByText('Team', { selector: 'label' })).not.toBeInTheDocument();
    expect(screen.getByText(/Stops notifications for this alert for a while/)).toBeInTheDocument();
    fireEvent.change(screen.getByPlaceholderText('Deploying a fix'), { target: { value: 'deploying' } });
    fireEvent.click(screen.getByRole('button', { name: 'Mute' }));
    expect(await screen.findByText('No new card for this alert while it is muted.')).toBeInTheDocument();
    expect(muteAlert).toHaveBeenCalledWith('k2', '1h', 'deploying');
    expect(onChanged).toHaveBeenCalled();
  });

  test('resolves for everyone with a reason when opened by the Resolve link', async () => {
    readHandle.mockResolvedValue(state());
    resolveAlert.mockResolvedValue({ message: 'The card is closed for every team that got it.' });
    open({ option: 'resolve' });
    expect(await screen.findByText('Closes the card for every team that got it.')).toBeInTheDocument();
    fireEvent.change(screen.getByPlaceholderText('Resolved manually'), { target: { value: 'fixed' } });
    fireEvent.click(screen.getByRole('button', { name: 'Resolve' }));
    expect(await screen.findByText('The card is closed for every team that got it.')).toBeInTheDocument();
    expect(resolveAlert).toHaveBeenCalledWith('k2', 'fixed');
  });

  test('a muted alert shows who muted it until when, and Unmute replaces Mute', async () => {
    readHandle.mockResolvedValue(
      state({ mute: { until: '2026-11-20T14:38:52Z', by: 'admin', at: '2026-11-20T13:38:52Z' } })
    );
    unmuteAlert.mockResolvedValue({ message: 'New cards are posted again.' });
    open();
    expect(await screen.findByText(/Muted until .*by admin/)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Mute' })).not.toBeInTheDocument();
    expect(screen.queryByPlaceholderText('Deploying a fix')).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Unmute' }));
    await waitFor(() => expect(unmuteAlert).toHaveBeenCalledWith('k2', '2026-11-20T13:38:52Z'));
    expect(await screen.findByText('New cards are posted again.')).toBeInTheDocument();
  });

  test('a partly muted alert says for how many teams, and offers Mute for the rest and Unmute', async () => {
    readHandle.mockResolvedValue(state({ mutedTeams: 1 }));
    muteAlert.mockResolvedValue({ message: 'Muted.' });
    open();
    expect(await screen.findByText(/Muted for 1 of 2 teams/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Unmute' })).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Mute the rest' }));
    await waitFor(() => expect(muteAlert).toHaveBeenCalledWith('k2', '1h', ''));
  });

  test('the Reason says where it is shown: a mute on the card, a resolve on the card and in its thread', async () => {
    readHandle.mockResolvedValue(state());
    open();
    expect(await screen.findByText('Optional, shown on the card')).toBeInTheDocument();
    fireEvent.click(screen.getByTestId('data-testid radio-button-option resolve'));
    expect(await screen.findByText('Optional, shown on the card and in its thread')).toBeInTheDocument();
  });

  test('an option the user may not use is disabled, and its tooltip says who can', async () => {
    readHandle.mockResolvedValue(state({ canMute: false, canResolve: false }));
    open();
    await screen.findByRole('heading', { name: 'Checkout' });
    expect(screen.getByTestId('data-testid radio-button-option mute')).toBeDisabled();
    expect(screen.getByTestId('data-testid radio-button-option resolve')).toBeDisabled();
    const hover = async (option: string, text: RegExp) => {
      const label = screen.getByTestId(`data-testid radio-button-option ${option}`) as HTMLElement;
      fireEvent.pointerEnter(label);
      fireEvent.mouseEnter(label);
      fireEvent.mouseOver(label);
      expect(await screen.findByText(text)).toBeInTheDocument();
      fireEvent.mouseLeave(label);
    };
    await hover('mute', /Members of a team that got the card can mute/);
    await hover('resolve', /Admins of a team that got the card, and Grafana Admins, can resolve/);
    expect(screen.getByRole('button', { name: 'Mute' })).toBeDisabled();
  });

  test('an alert without a card has the facts and says nothing about a card', async () => {
    open({
      card: undefined,
      alert,
    });
    expect(await screen.findByRole('heading', { name: 'Always unhealthy' })).toBeInTheDocument();
    expect(screen.queryByText(/No card/)).not.toBeInTheDocument();
    expect(readHandle).not.toHaveBeenCalled();
    expect(screen.queryByText('Handle')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Mute' })).not.toBeInTheDocument();
  });

  test('the line under the title has the commitment and the model; the title has the severity and the status', async () => {
    readHandle.mockResolvedValue(state());
    open({ modelHref: () => '/a/x/models/m', dashboardHref: () => '/d/x' });
    expect(await screen.findByRole('heading', { name: 'Checkout' })).toBeInTheDocument();
    expect(screen.getByText('Sev1')).toBeInTheDocument();
    expect(screen.getByText('Firing')).toBeInTheDocument();
    expect(screen.queryByText('Commitment')).not.toBeInTheDocument(); // the title names the entity: nothing to add
    expect(screen.getByRole('link', { name: 'online-shop' })).toHaveAttribute('href', '/a/x/models/m');
    expect(screen.getByRole('link', { name: 'Open in dashboard' })).toHaveAttribute('href', '/d/x');
    expect(screen.queryByText('Severity')).not.toBeInTheDocument();
    expect(screen.queryByText('Fired')).not.toBeInTheDocument();
    expect(await screen.findByText('No events were recorded for this alert.')).toBeInTheDocument();
  });

  test('every path into the drawer has the model buttons, and the action button is in the Handle box', async () => {
    readHandle.mockResolvedValue(state());
    open(); // no links given, as the Diagnostics tab opens it
    expect(await screen.findByRole('heading', { name: 'Checkout' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'online-shop' })).toHaveAttribute(
      'href',
      expect.stringMatching(/\/models\/custom(%2F|\/)online-shop/)
    );
    expect(screen.getByRole('link', { name: /Open in dashboard/ })).toHaveAttribute(
      'href',
      expect.stringMatching(/var-model=custom(%2F|\/)online-shop/)
    );
    expect(screen.queryByRole('button', { name: 'Cancel' })).not.toBeInTheDocument();
    expect(screen.getByText('for')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Mute' })).toBeInTheDocument();
  });

  test('the status badge says muted, acknowledged or resolved', async () => {
    readHandle.mockResolvedValue(
      state({ mute: { until: '2026-11-20T14:38:52Z', by: 'admin', at: '2026-11-20T13:38:52Z' } })
    );
    const muted = open();
    expect(await screen.findByText('Muted')).toBeInTheDocument();
    muted.unmount();
    readHandle.mockResolvedValue(state({ acknowledged: true }));
    const acked = open();
    expect(await screen.findByText('Ack')).toBeInTheDocument();
    acked.unmount();
    readHandle.mockRejectedValue({ status: 404, message: 'gone' });
    open();
    expect(await screen.findByText('Recovered')).toBeInTheDocument();
    expect(screen.queryByText('Firing')).not.toBeInTheDocument();
    expect(screen.queryByText(/This alert has recovered/)).not.toBeInTheDocument();
  });

  test('the timeline lists the events with their images, and a click enlarges an image', async () => {
    readHandle.mockResolvedValue(state());
    readTimeline.mockResolvedValue({
      recordedFrom: 1,
      alert: {},
      events: [
        {
          at: Date.UTC(2026, 10, 20, 12, 55),
          kind: 'fired',
          actor: 'Azure',
          image: 'a'.repeat(64),
          detail: { commitment: 'Checkout', state: 'Unhealthy', severity: 'Sev1' },
        },
        {
          at: Date.UTC(2026, 10, 20, 12, 56),
          kind: 'posted',
          actor: 'plugin',
          team: '2',
          teamName: 'Application team',
          detail: { channel: 'teams', route: 'following' },
        },
        { at: Date.UTC(2026, 10, 20, 13, 0), kind: 'resolved', actor: 'bea', detail: { reason: 'fixed' } },
      ],
    });
    open();
    expect(await screen.findByText('Unhealthy · Sev1')).toBeInTheDocument();
    expect(screen.getByText('Application team (following) · Teams')).toBeInTheDocument();
    expect(screen.getByText('by bea: fixed')).toBeInTheDocument();
    expect(screen.getByText('Resolved manually')).toBeInTheDocument();
    expect(screen.getByText(/– now$/)).toBeInTheDocument(); // the alert is open: the span runs to now
    expect(readTimeline).toHaveBeenCalledWith({ card: 'k2' });
    fireEvent.click(screen.getByRole('button', { name: /Enlarge the image/ }));
    expect(await screen.findByText('The tree at this moment')).toBeInTheDocument();
    expect(screen.getAllByAltText('The tree at this moment').length).toBe(2);
  });

  test('a closed card has a Handle box that says how it ended, no controls, and its facts come from the events', async () => {
    readHandle.mockRejectedValue({ status: 404, message: 'gone' });
    readTimeline.mockResolvedValue({
      recordedFrom: 1,
      alert: { commitment: 'Checkout', model: 'online-shop', severity: 'Sev1', fired: Date.UTC(2026, 10, 20, 12, 55) },
      events: [
        { at: Date.UTC(2026, 10, 20, 12, 55), kind: 'fired', actor: 'Azure', detail: { state: 'Unhealthy' } },
        { at: Date.UTC(2026, 10, 20, 13, 0), kind: 'resolved', actor: 'bea', detail: { reason: 'deploy rolled back' } },
      ],
    });
    open();
    expect(await screen.findByText('by bea: deploy rolled back')).toBeInTheDocument();
    expect(screen.getByText('Resolved manually by bea: deploy rolled back')).toBeInTheDocument(); // the Handle box says how it ended
    expect(screen.queryByText("Can't read this alert's card")).not.toBeInTheDocument();
    expect(screen.getByText('Handle')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Mute' })).not.toBeInTheDocument();
    expect(screen.getByText('Sev1')).toBeInTheDocument();
    expect(screen.getByText('online-shop')).toBeInTheDocument();
    expect(screen.queryByText(/– now$/)).not.toBeInTheDocument();
  });

  test('a recovered alert says when it recovered', async () => {
    readHandle.mockRejectedValue({ status: 404, message: 'gone' });
    readTimeline.mockResolvedValue({
      recordedFrom: 1,
      alert: { commitment: 'Checkout', model: 'online-shop', severity: 'Sev1' },
      events: [{ at: Date.UTC(2026, 10, 20, 12, 39), kind: 'recovered', actor: 'Azure' }],
    });
    open();
    expect(await screen.findByText(/^Recovered at \d\d:\d\d$/)).toBeInTheDocument();
  });

  test('a past alert reads its timeline by model, entity and fired time', async () => {
    open({ card: undefined, alert, readOnly: true });
    await screen.findByText('No events were recorded for this alert.');
    expect(readTimeline).toHaveBeenCalledWith({ model: alert.modelId, entity: alert.entityName, fired: alert.fired });
  });

  test('an alert from before the recording says from when the events are recorded', async () => {
    readTimeline.mockResolvedValue({ events: [], alert: { fired: 1000 }, recordedFrom: 5_000_000_000 });
    open({ card: undefined, alert, readOnly: true });
    expect(await screen.findByText(/^Events are recorded from /)).toBeInTheDocument();
    expect(screen.queryByText(/yet/)).not.toBeInTheDocument();
  });

  test('a past alert shows the facts only', async () => {
    open({ card: undefined, alert, readOnly: true });
    expect(await screen.findByRole('heading', { name: 'Always unhealthy' })).toBeInTheDocument();
    expect(screen.queryByText(/No card/)).not.toBeInTheDocument();
    expect(screen.queryByText('Handle')).not.toBeInTheDocument();
  });

  test('an open "can\'t read" card shows its cause and the timeline, with nothing to handle', async () => {
    open({ readError: { title: "Can't read Azure", cause: "Grafana can't sign in to Azure" } });
    expect(await screen.findByRole('heading', { name: "Can't read Azure" })).toBeInTheDocument();
    expect(screen.getByText('Cause')).toBeInTheDocument();
    expect(screen.getByText("Grafana can't sign in to Azure")).toBeInTheDocument();
    expect(screen.getByText(/the card closes when the reads work again/)).toBeInTheDocument();
    expect(screen.queryByText('Handle')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Mute' })).not.toBeInTheDocument();
    expect(readHandle).not.toHaveBeenCalled();
    await waitFor(() => expect(readTimeline).toHaveBeenCalledWith({ card: 'k2' }));
  });

  test('a closed "can\'t read" card has the Cause box with the cause and how it ended, and no model button', async () => {
    readHandle.mockRejectedValue({ status: 404 });
    const fired = Date.UTC(2026, 10, 20, 12, 0);
    readTimeline.mockResolvedValue({
      events: [
        { at: fired, kind: 'fired', actor: 'Grafana', detail: { readError: "Grafana can't reach Azure" } },
        { at: fired + 120000, kind: 'recovered', actor: 'Grafana', detail: { readsAgain: true, openSeconds: 120 } },
      ],
      alert: { readError: true, commitment: "Can't read Azure", fired },
      recordedFrom: 0,
    });
    open();
    expect(await screen.findByText('Cause')).toBeInTheDocument();
    expect((await screen.findAllByText("Grafana can't reach Azure")).length).toBeGreaterThan(0);
    expect(screen.queryByText('Handle')).not.toBeInTheDocument();
    expect(screen.queryByText('Open in dashboard')).not.toBeInTheDocument();
    expect(screen.getByText('Reads again')).toBeInTheDocument();
  });
});
