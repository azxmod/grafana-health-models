import React from 'react';
import { fireEvent, render, screen } from '@testing-library/react';

import { filterIcons, IconsTab } from './Icons';

describe('filterIcons', () => {
  const names = ['cloud', 'cloud-upload', 'database', 'k6'];
  it('matches a part of the name, ignoring case and spaces around', () => {
    expect(filterIcons(names, ' CLOUD ')).toEqual(['cloud', 'cloud-upload']);
    expect(filterIcons(names, 'base')).toEqual(['database']);
  });
  it('shows all for an empty search', () => {
    expect(filterIcons(names, '')).toEqual(names);
  });
});

describe('IconsTab', () => {
  const icons = ['cloud', 'cloud-upload', 'database'];
  it('lists every icon, filters by the search and copies the name on a click', () => {
    const writeText = jest.fn().mockResolvedValue(undefined);
    Object.assign(navigator, { clipboard: { writeText } });
    render(<IconsTab icons={icons} />);
    expect(screen.getAllByTitle(/^Copy /)).toHaveLength(3);
    fireEvent.change(screen.getByLabelText('Search icons'), { target: { value: 'data' } });
    expect(screen.getAllByTitle(/^Copy /)).toHaveLength(1);
    fireEvent.click(screen.getByTitle('Copy database'));
    expect(writeText).toHaveBeenCalledWith('database');
    // Clear filters empties the search
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.getAllByTitle(/^Copy /)).toHaveLength(3);
  });
  it('says so when the name can not be copied, and clears it on a new search', async () => {
    Object.assign(navigator, { clipboard: { writeText: jest.fn().mockRejectedValue(new Error('denied')) } });
    document.execCommand = jest.fn().mockReturnValue(false);
    render(<IconsTab icons={icons} />);
    fireEvent.click(screen.getByTitle('Copy cloud'));
    expect(await screen.findByText(/Couldn.t copy cloud/)).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText('Search icons'), { target: { value: 'd' } });
    expect(screen.queryByText(/Couldn.t copy/)).not.toBeInTheDocument();
  });
  it('says when nothing matches', () => {
    render(<IconsTab icons={icons} />);
    fireEvent.change(screen.getByLabelText('Search icons'), { target: { value: 'zzz' } });
    expect(screen.getByText('No icon matches.')).toBeInTheDocument();
  });
});
