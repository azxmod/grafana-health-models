import React from 'react';
import { render, screen } from '@testing-library/react';
import { ModeLabel } from './ModeLabel';

describe('ModeLabel', () => {
  it.each([
    ['owner', 'Owner'],
    ['assigned', 'Acts on'],
    ['following', 'Follows'],
  ] as const)('says the %s mode as a word', (mode, word) => {
    render(<ModeLabel mode={mode} />);
    expect(screen.getByTestId('mode-label')).toHaveTextContent(word);
  });
});
