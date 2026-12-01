import React from 'react';
import { fireEvent, render, screen } from '@testing-library/react';

import { DefaultModelsList, moved } from './DefaultModelsList';

const models = [
  { value: 'custom/a', label: 'Alpha shop' },
  { value: 'custom/b', label: 'Beta shop' },
  { value: 'custom/c', label: 'Gamma shop' },
];

describe('DefaultModelsList', () => {
  it('moves an entry up or down, and not past the ends', () => {
    expect(moved(['a', 'b', 'c'], 2, 1)).toEqual(['a', 'c', 'b']);
    expect(moved(['a', 'b', 'c'], 0, 1)).toEqual(['b', 'a', 'c']);
    expect(moved(['a', 'b', 'c'], 0, -1)).toEqual(['a', 'b', 'c']);
    expect(moved(['a', 'b', 'c'], 2, 3)).toEqual(['a', 'b', 'c']);
  });

  it('shows the names in order, and moves and removes with its buttons', () => {
    const onChange = jest.fn();
    render(<DefaultModelsList value={['custom/b', 'custom/a']} onChange={onChange} models={models} />);
    const rows = screen.getAllByTestId('default-model-row');
    expect(rows.map((r) => r.textContent)).toEqual(['Beta shop', 'Alpha shop']);
    fireEvent.click(screen.getAllByLabelText('Move down')[0]);
    expect(onChange).toHaveBeenLastCalledWith(['custom/a', 'custom/b']);
    fireEvent.click(screen.getByLabelText('Remove Alpha shop'));
    expect(onChange).toHaveBeenLastCalledWith(['custom/b']);
  });

  it('has no buttons when it is read-only', () => {
    render(<DefaultModelsList disabled value={['custom/a']} onChange={() => undefined} models={models} />);
    expect(screen.queryByLabelText('Move up')).toBeNull();
    expect(screen.queryByLabelText('Add a default model')).toBeNull();
  });
});
