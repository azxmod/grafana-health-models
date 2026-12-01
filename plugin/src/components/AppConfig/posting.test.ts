import { muteUntil } from './posting';

describe('muteUntil', () => {
  it('says until when, or until it recovers', () => {
    expect(muteUntil({ card: 'k', by: 'admin', at: '' })).toBe('until it recovers');
    expect(muteUntil({ card: 'k', by: 'admin', at: '', until: '2026-10-22T14:00:00Z' })).toMatch(/^until \S/);
  });
});
