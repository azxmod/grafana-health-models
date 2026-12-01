import React from 'react';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';

import { DiscardConfirm } from './DiscardConfirm';

describe('DiscardConfirm', () => {
  it('asks about what holds the changes, with its own words when given', async () => {
    const onDiscard = jest.fn();
    const onKeep = jest.fn();
    const { rerender } = render(<DiscardConfirm isOpen what="team" onDiscard={onDiscard} onKeep={onKeep} />);
    expect(screen.getByText('This team has changes that are not saved yet. Discard them?')).toBeInTheDocument();
    rerender(<DiscardConfirm isOpen body="Discard what you entered?" onDiscard={onDiscard} onKeep={onKeep} />);
    expect(screen.getByText('Discard what you entered?')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Keep editing' }));
    await waitFor(() => expect(onKeep).toHaveBeenCalled());
    fireEvent.click(screen.getByRole('button', { name: 'Discard' }));
    await waitFor(() => expect(onDiscard).toHaveBeenCalled());
  });
});
