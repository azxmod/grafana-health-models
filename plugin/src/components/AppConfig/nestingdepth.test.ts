import { nestingDepthError } from './connections';

describe('nestingDepthError', () => {
  test.each(['', ' ', '1', '4', '10'])('accepts %j', (v) => {
    expect(nestingDepthError(v)).toBe('');
  });
  test.each(['0', '11', '2.5', 'x', '-1'])('refuses %j', (v) => {
    expect(nestingDepthError(v)).not.toBe('');
  });
});
