import React from 'react';
import { render } from '@testing-library/react';
import { iconFor, ICON_PATHS } from '../icons';
import { STATE_GLYPHS } from '../data';
import { InlineIcon } from './InlineIcon';

describe('InlineIcon', () => {
  it("draws the icon's path in the first render, with nothing to load", () => {
    const { container } = render(<InlineIcon name="heart-rate" size="lg" style={{ color: 'red' }} />);
    const svg = container.querySelector('svg')!;
    expect(svg.getAttribute('width')).toBe('18');
    expect(svg.getAttribute('viewBox')).toBe('0 0 24 24');
    expect(svg.getAttribute('fill')).toBe('currentColor');
    expect(svg.querySelector('path')!.getAttribute('d')).toBe(ICON_PATHS['heart-rate']);
  });

  it('has a path for every icon a card can show', () => {
    const names = [
      ...['Resource', 'UserFlow', 'SystemComponent', 'Database', 'SQLDatabase', 'Other', undefined].flatMap((n) => [
        iconFor(n, false),
        iconFor(n, true),
      ]),
      ...Object.values(STATE_GLYPHS).filter((g) => g != null),
      'bell',
      'exclamation-triangle',
    ] as Array<keyof typeof ICON_PATHS>;
    for (const n of names) {
      expect(ICON_PATHS[n]).toMatch(/^M[\d.,\-A-Za-z]+$/);
    }
  });
});
