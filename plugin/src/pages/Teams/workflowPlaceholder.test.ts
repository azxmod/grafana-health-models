import { workflowPlaceholder } from './teamSave';

describe('workflowPlaceholder', () => {
  it('shows the host and first path segment of the link that is set, then dots', () => {
    expect(
      workflowPlaceholder({ workflowSet: true, workflowHint: 'prod-12.westeurope.logic.azure.com/workflows' }, false)
    ).toBe('prod-12.westeurope.logic.azure.com/workflows/…••••••');
  });

  it('says only that one is set for a link saved before the hint', () => {
    expect(workflowPlaceholder({ workflowSet: true }, false)).toBe('Set (enter a new one to replace it)');
  });

  it('is the empty box when none is set or it is being removed', () => {
    expect(workflowPlaceholder(undefined, false)).toBe('https://…');
    expect(workflowPlaceholder({ workflowSet: true, workflowHint: 'h.test/a' }, true)).toBe('https://…');
  });
});
