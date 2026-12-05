import { imageThemeOf, renderingOn, settingBool, settingInt, customIntervalError } from './settings';

describe('imageThemeOf', () => {
  it('is dark unless rendering.imageTheme says light or both', () => {
    expect(imageThemeOf({})).toBe('dark');
    expect(imageThemeOf({ rendering: { imageTheme: '' } })).toBe('dark');
    expect(imageThemeOf({ rendering: { imageTheme: 'sepia' } })).toBe('dark');
    expect(imageThemeOf({ rendering: { imageTheme: ' Light ' } })).toBe('light');
    expect(imageThemeOf({ rendering: { imageTheme: 'both' } })).toBe('both');
  });
});

describe('renderingOn', () => {
  it('is on unless rendering.enabled says off', () => {
    expect(renderingOn({})).toBe(true);
    expect(renderingOn({ rendering: { enabled: false } })).toBe(false);
  });

  it('reads the text of an environment variable, empty for none', () => {
    expect(renderingOn({ rendering: { enabled: '' as unknown as boolean } })).toBe(true);
    expect(renderingOn({ rendering: { enabled: 'false' as unknown as boolean } })).toBe(false);
    expect(settingBool(' True ')).toBe(true);
    expect(settingBool('')).toBeUndefined();
    expect(settingInt('2')).toBe(2);
    expect(settingInt('')).toBeUndefined();
    expect(settingInt('x')).toBeUndefined();
    expect(settingInt(4)).toBe(4);
  });
});

describe('customIntervalError', () => {
  test('accepts 10s to 1h in one unit, rejects the rest', () => {
    for (const ok of ['10s', '30s', '1m', ' 5m ', '1h', '60m']) {
      expect(customIntervalError(ok)).toBe('');
    }
    for (const bad of ['', '9s', '2h', '61m', 'soon', 'PT1M', '1.5m', '1m30s', '-1m']) {
      expect(customIntervalError(bad)).not.toBe('');
    }
  });
});
