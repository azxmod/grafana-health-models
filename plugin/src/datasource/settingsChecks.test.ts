import { grafanaUrlError } from './settingsChecks';

describe('grafanaUrlError', () => {
  it.each(['', ' ', 'http://localhost:3000/', ' https://grafana.example/g/ '])('accepts %p', (v) => {
    expect(grafanaUrlError(v)).toBe('');
  });

  it.each(['localhost:3000', 'ftp://h/', 'http://u:p@h/', 'http://u@h/', 'http://h/?a=1', 'http://h/#x', 'http://h/?'])(
    'refuses %p',
    (v) => {
      expect(grafanaUrlError(v)).not.toBe('');
    }
  );
});
