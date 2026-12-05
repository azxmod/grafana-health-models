import React from 'react';
import { fireEvent, render, screen } from '@testing-library/react';

import { CustomTab } from './CustomTab';
import { CustomStatus } from './customStatus';

const ok: CustomStatus = {
  dir: '/etc/grafana/custom-models',
};

const props = { interval: '1m', onInterval: () => {} };

describe('CustomTab', () => {
  test('shows the folder and the interval, and no status line when all is fine', () => {
    render(<CustomTab status={ok} {...props} />);

    expect(screen.getByText('/etc/grafana/custom-models')).toBeInTheDocument();
    expect(screen.getByRole('textbox', { name: 'Evaluate signals every' })).toHaveValue('1m');
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    // No table of models, no list of pointers
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
    expect(screen.queryByText('Elsewhere')).not.toBeInTheDocument();
  });

  test('lists the models with their source, from the folder or the API', () => {
    render(
      <CustomTab
        status={{
          dir: '',
          models: [
            { name: 'shop', file: 'shop.yaml', source: 'folder' },
            { name: 'orders', file: 'api/orders', source: 'api' },
          ],
        }}
        {...props}
      />
    );

    expect(screen.getByText('shop (folder: shop.yaml); orders (API)')).toBeInTheDocument();
  });

  test('reports the typed interval and shows why it is invalid', () => {
    const onInterval = jest.fn();
    render(<CustomTab status={ok} interval="5s" onInterval={onInterval} />);

    expect(screen.getByText(/A duration from 10s to 1h/)).toBeInTheDocument();
    fireEvent.change(screen.getByRole('textbox', { name: 'Evaluate signals every' }), { target: { value: '2m' } });
    expect(onInterval).toHaveBeenCalledWith('2m');
  });
});
