import React from 'react';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';

import { WindowList } from './WindowList';
import { MaintenanceWindow } from '../../components/maintenance/maintenanceResource';

jest.mock('@grafana/runtime', () => ({
  ...jest.requireActual('@grafana/runtime'),
  getBackendSrv: () => ({}),
  getDataSourceSrv: () => ({ getList: () => [] }),
}));

const NOW = Date.parse('2026-10-25T12:00:00Z');
const active: MaintenanceWindow = {
  id: 'w1',
  name: 'Checkout work',
  targets: [
    { modelId: 'custom/online-shop', model: 'online-shop', entities: [{ name: 'checkout', title: 'Checkout' }] },
  ],
  start: '2026-10-25T11:00:00Z',
  end: '2026-10-25T13:00:00Z',
  reason: 'DB upgrade',
  by: 'editor',
  status: 'active',
};
const upcoming: MaintenanceWindow = {
  ...active,
  id: 'w2',
  status: 'upcoming',
  start: '2026-10-25T14:00:00Z',
  end: '2026-10-25T15:00:00Z',
};
const past: MaintenanceWindow = { ...active, id: 'w3', status: 'past' };
const shared: MaintenanceWindow = {
  ...upcoming,
  id: 'w4',
  name: 'Shared SQL upgrade',
  targets: [
    { modelId: 'a/example-shop', model: 'example-shop' },
    { modelId: 'custom/online-shop', model: 'online-shop' },
    { modelId: 'a/example-shop-payments', model: 'example-shop-payments' },
  ],
};

describe('WindowList on the Maintenance page', () => {
  it('lists a running window: its name, targets, time left and author, and ends (after asking) or edits it, not deletes', async () => {
    const onEnd = jest.fn();
    const onEdit = jest.fn();
    render(<WindowList windows={[active]} now={NOW} busy={false} onEnd={onEnd} onEdit={onEdit} onDelete={jest.fn()} />);
    expect(screen.getByText('Checkout work')).toBeInTheDocument();
    expect(screen.getByText('online-shop: Checkout')).toBeInTheDocument();
    expect(screen.getByText('1 h')).toBeInTheDocument();
    expect(screen.getByText('editor')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: /End now/ }));
    expect(onEnd).not.toHaveBeenCalled();
    expect(screen.getByText(/End “Checkout work”\? It covers online-shop\./)).toBeInTheDocument();
    fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'End now' }));
    await waitFor(() => expect(onEnd).toHaveBeenCalledWith(active));
    fireEvent.click(screen.getByRole('button', { name: 'Edit' }));
    expect(onEdit).toHaveBeenCalledWith(active);
    expect(screen.queryByRole('button', { name: 'Delete' })).not.toBeInTheDocument();
  });

  it('edits an upcoming window, and asks what a delete affects before deleting', async () => {
    const onEdit = jest.fn();
    const onDelete = jest.fn();
    render(<WindowList windows={[shared]} now={NOW} busy={false} onEdit={onEdit} onDelete={onDelete} />);
    expect(screen.queryByRole('button', { name: /End now/ })).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Edit' }));
    expect(onEdit).toHaveBeenCalledWith(shared);
    fireEvent.click(screen.getByRole('button', { name: 'Delete' }));
    expect(onDelete).not.toHaveBeenCalled();
    expect(
      screen.getByText(/Delete “Shared SQL upgrade”\? It covers example-shop, online-shop and example-shop-payments\./)
    ).toBeInTheDocument();
    fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Delete' }));
    await waitFor(() => expect(onDelete).toHaveBeenCalledWith(shared));
  });

  it('shows every model of a window in its targets line, never a count, and says "in 2 h" for an upcoming one', () => {
    render(<WindowList windows={[shared]} now={NOW} busy={false} />);
    expect(screen.getByTestId('window-targets')).toHaveTextContent('example-shop, online-shop, example-shop-payments');
    expect(screen.getByText('in 2 h')).toBeInTheDocument();
    expect(screen.getByTestId('window-bar')).toBeInTheDocument();
  });

  it('shows past windows without a bar or buttons', () => {
    render(<WindowList windows={[past]} now={NOW} busy={false} />);
    expect(screen.getByText('editor')).toBeInTheDocument();
    expect(screen.queryByRole('button')).not.toBeInTheDocument();
    expect(screen.queryByTestId('window-bar')).not.toBeInTheDocument();
  });

  it('marks running and upcoming windows with a bar', () => {
    render(<WindowList windows={[active, upcoming]} now={NOW} busy={false} />);
    expect(screen.getAllByTestId('window-bar')).toHaveLength(2);
  });

  it('shows placeholder rows while reading', () => {
    render(<WindowList windows={[]} now={NOW} busy={false} loading />);
    expect(screen.getByTestId('placeholder-rows')).toBeInTheDocument();
  });

  it('disables the buttons while a change is running', () => {
    render(<WindowList windows={[active]} now={NOW} busy onEnd={jest.fn()} />);
    expect(screen.getByRole('button', { name: /End now/ })).toBeDisabled();
  });
});

describe('WindowList in the model page', () => {
  it('is two lines per window and no header: the name and, under it, from - to and the time left', () => {
    render(<WindowList windows={[active, upcoming]} now={NOW} busy={false} compact modelId="custom/online-shop" />);
    expect(screen.queryByText('From')).not.toBeInTheDocument();
    expect(screen.queryByTestId('window-targets')).not.toBeInTheDocument();
    expect(screen.getByText(/1 h left/)).toBeInTheDocument();
    expect(screen.getByText(/in 2 h/)).toBeInTheDocument();
  });

  it('gives a window of one model Edit and End now, or Edit and Delete', () => {
    render(
      <WindowList
        windows={[active, upcoming]}
        now={NOW}
        busy={false}
        compact
        modelId="custom/online-shop"
        onEdit={jest.fn()}
        onEnd={jest.fn()}
        onDelete={jest.fn()}
        onRemove={jest.fn()}
      />
    );
    expect(screen.getAllByRole('button', { name: 'Edit' })).toHaveLength(2);
    expect(screen.getByRole('button', { name: /End now/ })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Delete' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /from this window/ })).not.toBeInTheDocument();
  });

  it('gives a window of several models Edit and Remove from this window, not End now or Delete', () => {
    const onRemove = jest.fn();
    render(
      <WindowList
        windows={[shared]}
        now={NOW}
        busy={false}
        compact
        modelId="custom/online-shop"
        modelName="online-shop"
        onEdit={jest.fn()}
        onEnd={jest.fn()}
        onDelete={jest.fn()}
        onRemove={onRemove}
      />
    );
    expect(screen.getByRole('button', { name: 'Edit' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /End now/ })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Delete' })).not.toBeInTheDocument();
    fireEvent.click(
      screen.getByRole('button', {
        name: /Remove online-shop from this window; it stays for example-shop, example-shop-payments/,
      })
    );
    expect(onRemove).toHaveBeenCalledWith(shared);
  });

  it('keeps Remove from this window in the full table of the drawer, and the Maintenance page (no modelId) has Delete', () => {
    const props = {
      windows: [shared],
      now: NOW,
      busy: false,
      onEdit: jest.fn(),
      onDelete: jest.fn(),
      onRemove: jest.fn(),
    };
    const { unmount } = render(<WindowList {...props} modelId="custom/online-shop" />);
    expect(screen.getByRole('button', { name: /from this window/ })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Delete' })).not.toBeInTheDocument();
    unmount();
    render(<WindowList {...props} />);
    expect(screen.getByRole('button', { name: 'Delete' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /from this window/ })).not.toBeInTheDocument();
  });
});
