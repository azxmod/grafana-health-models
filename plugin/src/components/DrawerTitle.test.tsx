import React from 'react';
import { render, screen } from '@testing-library/react';

import { DrawerTitle } from './DrawerTitle';

describe('DrawerTitle', () => {
  it('shows an icon, the title as a heading and what follows it', () => {
    render(
      <DrawerTitle icon="users-alt" title="Platform team">
        <span>No channel</span>
      </DrawerTitle>
    );
    expect(screen.getByRole('heading', { name: 'Platform team' })).toBeInTheDocument();
    expect(screen.getByText('No channel')).toBeInTheDocument();
  });

  it('takes an icon that is already drawn', () => {
    render(<DrawerTitle icon={<svg data-testid="drawn" />} title="Entity" />);
    expect(screen.getByTestId('drawn')).toBeInTheDocument();
  });
});
