import React from 'react';
import { render, screen } from '@testing-library/react';
import { SkeletonDetails, SkeletonRows, SkeletonText, SkeletonTimeline, SkeletonGraph } from './Skeleton';

describe('Skeleton', () => {
  it.each([
    ['rows', <SkeletonRows key="r" count={2} />],
    ['timeline', <SkeletonTimeline key="t" count={2} />],
    ['details', <SkeletonDetails key="d" rows={2} />],
    ['text', <SkeletonText key="x" lines={2} />],
    ['graph', <SkeletonGraph key="g" />],
  ])('%s is one busy region with a Loading label', (_, ui) => {
    render(ui);
    const region = screen.getByRole('status');
    expect(region).toHaveAttribute('aria-busy', 'true');
    expect(region).toHaveTextContent('Loading');
  });

  it('draws as many rows as asked and takes a test id', () => {
    const { container } = render(<SkeletonTimeline count={4} testId="rows" />);
    expect(screen.getByTestId('rows')).toBeInTheDocument();
    expect(container.querySelectorAll('[aria-hidden]').length).toBe(4 * 3);
  });
});
