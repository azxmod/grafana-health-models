import React from 'react';
import { fireEvent, render, screen, within } from '@testing-library/react';

import { MaintenanceForm } from './MaintenanceForm';

jest.mock('@grafana/runtime', () => ({
  ...jest.requireActual('@grafana/runtime'),
  config: { bootData: { user: { orgRole: 'Viewer' } } },
  getBackendSrv: () => ({}),
  getDataSourceSrv: () => ({ getList: () => [{ uid: 'ds' }] }),
}));
jest.mock('../AppConfig/status', () => ({
  readModelStatus: () =>
    Promise.resolve({
      models: [
        { id: 'm', name: 'shop', type: 'Custom', error: '' },
        { id: 'n', name: 'online-shop', type: 'Custom', error: '' },
      ],
    }),
  readModelName: () => Promise.resolve('shop'),
}));
jest.mock('../../backend', () => ({
  ...jest.requireActual('../../backend'),
  queryDatasource: () =>
    Promise.resolve([
      {
        fields: [
          { name: 'text', values: ['Shop', 'Checkout'] },
          { name: 'value', values: ['shop', 'checkout'] },
          { name: 'icon', values: ['', 'cube'] },
          { name: 'parent', values: ['', 'Shop'] },
          { name: 'root', values: [true, false] },
        ],
      },
    ]),
}));
const props = { dsUid: 'ds', onSaved: jest.fn(), onCancel: jest.fn() };

describe('MaintenanceForm', () => {
  it('starts with one target as a card: the model it was opened for, the Model badge and no editor', async () => {
    render(<MaintenanceForm {...props} initialModel="m" />);
    const card = await screen.findByTestId('maintenance-target');
    expect(card).toHaveTextContent('Model');
    expect(screen.getAllByTestId('maintenance-target')).toHaveLength(1);
    expect(screen.getByRole('button', { name: 'Select targets' })).toBeInTheDocument();
  });

  it('shows the entity it was opened for on the second row of the card, with the Entities badge and no Clear', async () => {
    render(<MaintenanceForm {...props} initialModel="m" initialEntity="checkout" />);
    const card = await screen.findByTestId('maintenance-target');
    expect(card).toHaveTextContent('Entities');
    expect(await screen.findByText('Checkout')).toBeInTheDocument();
    expect(within(card).queryByRole('button', { name: /^Clear/ })).not.toBeInTheDocument();
    expect(within(card).queryByRole('checkbox')).not.toBeInTheDocument();
  });

  it('starts without a target when it was not opened for a model, and removes a card at once', async () => {
    const { unmount } = render(<MaintenanceForm {...props} />);
    expect(await screen.findByText(/No target yet/)).toBeInTheDocument();
    expect(screen.queryByTestId('maintenance-target')).not.toBeInTheDocument();
    unmount();
    render(<MaintenanceForm {...props} initialModel="m" />);
    await screen.findByTestId('maintenance-target');
    fireEvent.click(screen.getByRole('button', { name: /^Remove/ }));
    expect(screen.queryByTestId('maintenance-target')).not.toBeInTheDocument();
  });

  it('puts the details first, then the schedule, the targets last, in boxes with their titles', async () => {
    render(<MaintenanceForm {...props} initialModel="m" />);
    await screen.findByTestId('maintenance-target');
    const order = [
      screen.getByRole('heading', { name: 'Details' }),
      screen.getByText('Name'),
      screen.getByText('Reason (shown on the cards)'),
      screen.getByRole('heading', { name: 'Schedule' }),
      screen.getByText('Repeats'),
      screen.getByRole('heading', { name: 'Targets' }),
    ];
    order.slice(1).forEach((el, i) => {
      expect(order[i].compareDocumentPosition(el) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    });
  });

  it('marks the name, the reason as required in their hints, and says what is missing when Schedule is pressed', async () => {
    render(<MaintenanceForm {...props} />);
    await screen.findByText(/No target yet/);
    expect(screen.getByPlaceholderText('Database upgrade *')).toBeInTheDocument();
    expect(screen.getByPlaceholderText('Why the work is needed *')).toBeInTheDocument();
    expect(screen.queryByText('Name is required')).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Schedule' }));
    expect(await screen.findByText('Name is required')).toBeInTheDocument();
    expect(screen.getByText('Reason is required')).toBeInTheDocument();
    expect(screen.getByText('Select at least one target: a model or entities of it.')).toBeInTheDocument();
    expect(props.onSaved).not.toHaveBeenCalled();
  });

  it('shows the counters at the right of the Name and Reason labels', async () => {
    render(<MaintenanceForm {...props} initialModel="m" />);
    await screen.findByTestId('maintenance-target');
    expect(screen.getByText('0/60')).toBeInTheDocument();
    fireEvent.change(screen.getByPlaceholderText('Why the work is needed *'), { target: { value: 'upgrade' } });
    expect(screen.getByText('7/200')).toBeInTheDocument();
  });
});
