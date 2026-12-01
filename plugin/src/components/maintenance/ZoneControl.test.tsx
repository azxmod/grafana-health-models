import { offsetText } from './ZoneControl';

describe('offsetText', () => {
  it('gives the offset from UTC at that time, in winter and summer time', () => {
    expect(offsetText('Europe/Madrid', Date.parse('2026-11-19T12:00:00Z'))).toBe('UTC+01:00');
    expect(offsetText('Europe/Madrid', Date.parse('2026-07-19T12:00:00Z'))).toBe('UTC+02:00');
    expect(offsetText('Asia/Tokyo', Date.parse('2026-11-19T12:00:00Z'))).toBe('UTC+09:00');
    expect(offsetText('America/New_York', Date.parse('2026-11-19T12:00:00Z'))).toBe('UTC-05:00');
    expect(offsetText('UTC', Date.parse('2026-11-19T12:00:00Z'))).toBe('UTC+00:00');
  });

  it('is empty for a zone the browser does not know', () => {
    expect(offsetText('Mars/Olympus')).toBe('');
  });
});
