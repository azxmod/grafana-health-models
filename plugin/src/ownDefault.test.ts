import { parseFavorites, toggleFavorite } from './ownDefault';

describe('favorites', () => {
  it('reads a stored list, anything else is none', () => {
    expect(parseFavorites('["custom/a","custom/b"]')).toEqual(['custom/a', 'custom/b']);
    expect(parseFavorites('')).toEqual([]);
    expect(parseFavorites('custom/a')).toEqual([]);
    expect(parseFavorites('{"a":1}')).toEqual([]);
    expect(parseFavorites('[1,"x"]')).toEqual(['x']);
  });

  it('a toggle adds a model, and removes it again without regard to case', () => {
    expect(toggleFavorite(['custom/a'], 'custom/b')).toEqual(['custom/a', 'custom/b']);
    expect(toggleFavorite(['custom/a', 'custom/b'], 'Custom/A')).toEqual(['custom/b']);
  });
});
