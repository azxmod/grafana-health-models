import React from 'react';
import { fireEvent, render, screen } from '@testing-library/react';

import { SortHead } from './SortHead';

describe('SortHead', () => {
  it('is a button that asks to sort by its column, with an arrow while it is the sort', () => {
    const onSort = jest.fn();
    const { rerender } = render(<SortHead col="state" label="State" sorting={{ onSort }} />);
    fireEvent.click(screen.getByRole('button', { name: 'State' }));
    expect(onSort).toHaveBeenCalledWith('state');
    expect(screen.getByRole('button', { name: 'State' })).toHaveAttribute('aria-pressed', 'false');

    rerender(<SortHead col="state" label="State" sorting={{ onSort, sort: { key: 'state', desc: true } }} />);
    expect(screen.getByRole('button', { name: 'State' })).toHaveAttribute('aria-pressed', 'true');
    expect(screen.getByRole('button', { name: 'State' })).toHaveAttribute('title', 'Sorted downward');
  });

  it('is plain text without sorting, or for a column that is not sortable', () => {
    const { rerender } = render(<SortHead col="strip" label="Last 24 h" />);
    expect(screen.queryByRole('button')).not.toBeInTheDocument();
    expect(screen.getByText('Last 24 h')).toBeInTheDocument();
    rerender(<SortHead col="strip" label="Last 24 h" sorting={{ onSort: jest.fn() }} sortable={false} />);
    expect(screen.queryByRole('button')).not.toBeInTheDocument();
  });

  it('sorts by the key it is given, not its column', () => {
    const onSort = jest.fn();
    render(<SortHead col="model" sortKey="window" label="Window" sorting={{ onSort }} />);
    fireEvent.click(screen.getByRole('button', { name: 'Window' }));
    expect(onSort).toHaveBeenCalledWith('window');
  });
});
