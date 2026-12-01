import React from 'react';
import { render, screen } from '@testing-library/react';

import { LastChange } from './LastChange';

const change = { by: 'admin', at: '2026-11-01T19:58:00Z', what: 'notifications off' };

describe('LastChange', () => {
  test('says the change under any box that does not name its fields', () => {
    render(<LastChange change={change} />);
    expect(screen.getByText(/Last change: notifications off by admin/)).toBeInTheDocument();
  });

  test('says it only where the change names a field of the box', () => {
    const { rerender } = render(<LastChange change={change} about={/notifications|alerts source/} />);
    expect(screen.getByText(/Last change/)).toBeInTheDocument();
    rerender(<LastChange change={change} about={/subscriptions/} />);
    expect(screen.queryByText(/Last change/)).not.toBeInTheDocument();
  });
});
