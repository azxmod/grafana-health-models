import React from 'react';
import { render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';

import { NoDatabaseBanner } from './NoDatabaseBanner';
import { getStateStatus } from '../settings';

jest.mock('../settings', () => ({ APP_ID: 'azxmod-healthmodels-app', getStateStatus: jest.fn() }));

describe('NoDatabaseBanner', () => {
  it('says why and links to the Database settings', async () => {
    (getStateStatus as jest.Mock).mockResolvedValue({ holding: false, noDatabase: 'none is set up' });
    render(
      <MemoryRouter>
        <NoDatabaseBanner />
      </MemoryRouter>
    );
    expect(await screen.findByTestId('no-database-banner')).toHaveTextContent('No database: none is set up');
    expect(screen.getByRole('link', { name: 'Open the Database settings' })).toHaveAttribute(
      'href',
      '/plugins/azxmod-healthmodels-app?page=configuration&tab=database'
    );
  });

  it('shows nothing while there is a database', async () => {
    (getStateStatus as jest.Mock).mockResolvedValue({ holding: true });
    render(
      <MemoryRouter>
        <NoDatabaseBanner />
      </MemoryRouter>
    );
    await Promise.resolve();
    expect(screen.queryByTestId('no-database-banner')).toBeNull();
  });
});
