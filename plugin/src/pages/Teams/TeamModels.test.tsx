import React from 'react';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';

import { TeamDetails } from '../../teams';
import { TeamModels } from './TeamModels';

const readModel = jest.fn();
const saveModel = jest.fn();
const saveFollow = jest.fn();
const ownerAction = jest.fn();
const readTeam = jest.fn();

jest.mock('../../models', () => ({
  ...jest.requireActual('../../models'),
  readModel: (id: string) => readModel(id),
  saveModel: (id: string, s: unknown) => saveModel(id, s),
  ownerAction: (id: string, a: unknown) => ownerAction(id, a),
}));
jest.mock('../../teams', () => ({
  ...jest.requireActual('../../teams'),
  saveFollow: (...a: unknown[]) => saveFollow(...a),
  readTeam: (id: string) => readTeam(id),
}));
jest.mock('../../components/entityTree/read', () => ({ useEntities: () => undefined }));

const team = (over: Partial<TeamDetails> = {}): TeamDetails => ({
  rev: 1,
  id: '7',
  name: 'Platform team',
  settings: { channel: '19:a@thread.tacv2' },
  owns: ['shop'],
  subscriptions: [
    { modelId: 'orders', rev: 3, kind: 'assigned', entities: ['queue'] },
    { modelId: 'catalog', rev: 2, kind: 'following', entities: [], all: true, filter: 'unhealthy' },
  ],
  mutes: [],
  canEdit: true,
  canMute: true,
  member: true,
  admins: [],
  adminCount: 0,
  deliveries: {},
  ...over,
});

const models = [
  { value: 'shop', label: 'Shop' },
  { value: 'orders', label: 'Orders' },
  { value: 'catalog', label: 'Catalog' },
];

const modelDetails = (canEdit: boolean) => ({
  id: 'orders',
  rev: 9,
  settings: {},
  subscriptions: { '7': { kind: 'assigned', entities: ['queue'] } },
  canEdit,
  canSet: false,
});

const renderIt = (t: TeamDetails, onSaved = jest.fn()) => {
  render(<TeamModels team={t} models={models} dsUidOf={() => undefined} onSaved={onSaved} />);
  return onSaved;
};

const rowOf = (name: string) => screen.getByText(name, { selector: 'label, span, div' }).closest('[role="group"]')!;

describe('TeamModels', () => {
  beforeEach(() => jest.resetAllMocks());

  it('shows the parts in words, the owner row without buttons', async () => {
    readModel.mockResolvedValue(modelDetails(true));
    renderIt(team());
    expect(await screen.findByText('Acts on: queue')).toBeInTheDocument();
    expect(screen.getByText('Follows: All entities · Unhealthy only')).toBeInTheDocument();
    expect(within(rowOf('Shop') as HTMLElement).queryByRole('button')).not.toBeInTheDocument();
  });

  it('offers Edit and Remove on an Acts on row only to someone who may change the model', async () => {
    readModel.mockResolvedValue(modelDetails(false));
    renderIt(team());
    await screen.findByText('Acts on: queue');
    await waitFor(() => expect(readModel).toHaveBeenCalledWith('orders'));
    expect(screen.queryByRole('button', { name: 'Edit Orders' })).not.toBeInTheDocument();
    // Follows is the team's own: its admins change it
    expect(screen.getByRole('button', { name: 'Edit Catalog' })).toBeInTheDocument();
  });

  it('removes an Acts on row through the model, with the row as read, and reads the team again', async () => {
    readModel.mockResolvedValue(modelDetails(true));
    const after = team({ subscriptions: [] });
    saveModel.mockResolvedValue({});
    readTeam.mockResolvedValue(after);
    const onSaved = renderIt(team());
    fireEvent.click(await screen.findByRole('button', { name: 'Remove Orders' }));
    fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Remove' }));
    await waitFor(() => expect(onSaved).toHaveBeenCalledWith(after));
    expect(saveModel).toHaveBeenCalledWith('orders', {
      rev: 9,
      subscription: { team: '7', value: null, expect: { kind: 'assigned', entities: ['queue'] } },
    });
  });

  it('removes a Follows row through the team, with its revision', async () => {
    readModel.mockResolvedValue(modelDetails(true));
    const after = team({ subscriptions: [] });
    saveFollow.mockResolvedValue(after);
    const onSaved = renderIt(team());
    fireEvent.click(await screen.findByRole('button', { name: 'Remove Catalog' }));
    fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Remove' }));
    await waitFor(() => expect(onSaved).toHaveBeenCalledWith(after));
    expect(saveFollow).toHaveBeenCalledWith('7', 'catalog', null, {
      rev: 2,
      expect: expect.objectContaining({ kind: 'following', all: true, filter: 'unhealthy' }),
    });
  });

  describe('a model no source lists any more', () => {
    const gone = '/subscriptions/0/resourcegroups/rg/providers/microsoft.cloudhealth/healthmodels/hm-old-shop';
    const goneTeam = (over: Partial<TeamDetails> = {}) =>
      team({
        owns: [gone, 'shop'],
        subscriptions: [{ modelId: 'catalog', rev: 2, kind: 'following', entities: [], all: true }],
        missing: [gone],
        ...over,
      });

    it('is named by its ID last segment, marked Not found, listed after the found ones', async () => {
      readModel.mockResolvedValue({ ...modelDetails(true), id: gone, owner: '7', provisioned: [] });
      renderIt(goneTeam());
      expect(await screen.findByText('hm-old-shop')).toBeInTheDocument();
      expect(screen.getByText('Not found')).toBeInTheDocument();
      expect(screen.queryByText(gone)).not.toBeInTheDocument();
      const order = screen.getAllByTestId('relation-row').map((r) => r.textContent);
      expect(order[order.length - 1]).toContain('Not found');
    });

    it('says nothing while the team has no missing models (a source that has not answered)', async () => {
      readModel.mockResolvedValue(modelDetails(true));
      renderIt(goneTeam({ missing: undefined }));
      expect(screen.queryByText('Not found')).not.toBeInTheDocument();
    });

    it('is removed with the owner release, after a confirmation', async () => {
      readModel.mockResolvedValue({ ...modelDetails(true), id: gone, owner: '7', provisioned: [] });
      ownerAction.mockResolvedValue({});
      readTeam.mockResolvedValue(goneTeam({ owns: ['shop'], missing: [] }));
      const onSaved = renderIt(goneTeam());
      fireEvent.click(await screen.findByRole('button', { name: 'Remove hm-old-shop' }));
      fireEvent.click(screen.getAllByRole('button', { name: 'Remove' }).pop()!);
      await waitFor(() =>
        expect(ownerAction).toHaveBeenCalledWith(gone, { action: 'release', rev: 9, expectOwner: '7' })
      );
      await waitFor(() => expect(onSaved).toHaveBeenCalled());
    });

    it('has no Remove while the settings file sets the owner', async () => {
      readModel.mockResolvedValue({ ...modelDetails(true), id: gone, owner: '7', provisioned: ['owner'] });
      renderIt(goneTeam());
      await screen.findByText('hm-old-shop');
      await waitFor(() => expect(readModel).toHaveBeenCalled());
      expect(screen.queryByRole('button', { name: 'Remove hm-old-shop' })).not.toBeInTheDocument();
    });
  });
});
