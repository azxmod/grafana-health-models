import { ClickContext, clickAction, foldedAction } from './clickAction';
import { GraphMode, modeConfig } from './mode';

const ctx = (over: Partial<ClickContext> = {}): ClickContext => ({
  hostOpensNested: false,
  root: false,
  focusEntity: '',
  pickEntity: false,
  drawer: false,
  hasNestedLink: false,
  hasEntityLink: false,
  titleOf: (id) => ({ web: 'Website', up1: 'Portal entity' })[id],
  nestedLink: (c) => `/m/${c.nestedModel}`,
  entityLink: (c) => `/e/${c.id}`,
  ...over,
});

const own = { id: 'web', kind: 'own' };
const root = { id: 'root', kind: 'own' };
const nested = { id: 'web|db', kind: 'nested', modelId: 'm-db', name: 'db', nestedModel: undefined };
const above = { id: 'up1', kind: 'parent', modelId: 'm-up', name: 'portal' };
const group = { key: 'web', kind: 'nested' as const, openers: ['web'], members: ['web|db'], depth: 1 };

describe('clickAction on a shared card', () => {
  const shared = { id: 'south', kind: 'own', sharedWith: 'north' };
  it('goes to the card with the full copy where the host picks or the panel sets the Entity variable', () => {
    expect(clickAction(shared, modeConfig('modelPage'), ctx())).toEqual({ type: 'pick', id: 'north' });
    expect(clickAction(shared, modeConfig('dashboard'), ctx({ pickEntity: true }))).toEqual({
      type: 'entityVariable',
      id: 'north',
    });
  });
  it('is an ordinary card where nothing picks', () => {
    expect(clickAction(shared, modeConfig('dashboard'), ctx())).toEqual({ type: 'none' });
  });
});

describe('clickAction', () => {
  describe.each<[GraphMode]>([['dashboard'], ['drawer'], ['modelPage']])('mode %s', (m) => {
    const mode = modeConfig(m);
    it('does nothing for a card with no link, drawer or pick', () => {
      expect(clickAction(own, mode, ctx())).toEqual(m === 'modelPage' ? { type: 'pick', id: 'web' } : { type: 'none' });
    });
    it('goes to the entity link, or to the model it nests when the panel has a nested link', () => {
      if (m === 'modelPage') {
        return;
      }
      expect(clickAction(own, mode, ctx({ hasEntityLink: true, drawer: m === 'drawer' }))).toEqual(
        m === 'drawer' ? { type: 'drawer', id: 'web' } : { type: 'go', url: '/e/web' }
      );
      expect(
        clickAction({ ...own, nestedModel: 'm2' }, mode, ctx({ hasNestedLink: true, hasEntityLink: true }))
      ).toEqual({ type: 'go', url: '/m/m2' });
    });
  });

  describe('the model page (the host picks)', () => {
    const mode = modeConfig('modelPage');
    it('picks an entity, and the picked one again picks it again', () => {
      expect(clickAction(own, mode, ctx())).toEqual({ type: 'pick', id: 'web' });
      expect(clickAction(own, mode, ctx({ focusEntity: 'web' }))).toEqual({ type: 'pick', id: 'web' });
    });
    it('clears the pick on the root', () => {
      expect(clickAction(root, mode, ctx({ root: true }))).toEqual({ type: 'pick', id: undefined });
    });
    it('opens the model of a nested card, led to by the entity that nests it', () => {
      expect(clickAction(nested, mode, ctx({ hostOpensNested: true, group }))).toEqual({
        type: 'openNested',
        to: { modelId: 'm-db', entity: 'db', via: 'Website', fromEntity: 'web' },
      });
    });
    it('opens the model of a model above, whose card is the entity itself', () => {
      expect(clickAction(above, mode, ctx({ hostOpensNested: true }))).toEqual({
        type: 'openNested',
        to: { modelId: 'm-up', entity: 'portal', via: 'Portal entity', fromEntity: undefined },
      });
    });
    it('picks the card of another model when the host takes no navigation', () => {
      expect(clickAction(nested, mode, ctx({ hostOpensNested: false }))).toEqual({ type: 'pick', id: 'web|db' });
    });
    it('is never the root for a card of another model', () => {
      expect(clickAction(nested, mode, ctx({ root: true }))).toEqual({ type: 'pick', id: 'web|db' });
    });
  });

  describe('the dashboard and the drawer', () => {
    it('sets the Entity variable, the root back to All', () => {
      const mode = modeConfig('dashboard');
      expect(clickAction(own, mode, ctx({ pickEntity: true }))).toEqual({ type: 'entityVariable', id: 'web' });
      expect(clickAction(root, mode, ctx({ pickEntity: true, root: true }))).toEqual({
        type: 'entityVariable',
        id: undefined,
      });
      expect(clickAction(nested, mode, ctx({ pickEntity: true, root: true }))).toEqual({
        type: 'entityVariable',
        id: 'web|db',
      });
    });
    it('does not open a nested model on a click (only the model page does), it goes to the nested link', () => {
      for (const m of ['dashboard', 'drawer'] as const) {
        const mode = modeConfig(m);
        expect(clickAction(nested, mode, ctx({ hostOpensNested: true, hasNestedLink: true }))).toEqual({
          type: 'go',
          url: '/m/m-db',
        });
        expect(clickAction(nested, mode, ctx())).toEqual({ type: 'none' });
      }
    });
    it('does nothing on a card of another model with the drawer on and no link to it', () => {
      const mode = modeConfig('drawer');
      expect(clickAction(nested, mode, ctx({ drawer: true }))).toEqual({ type: 'none' });
    });
    it('has the drawer only in the drawer mode', () => {
      expect(clickAction(own, modeConfig('dashboard'), ctx({ drawer: true }))).toEqual({ type: 'none' });
      expect(clickAction(own, modeConfig('drawer'), ctx({ drawer: true }))).toEqual({ type: 'drawer', id: 'web' });
    });
  });
});

describe('foldedAction (the mark on a nesting entity drawn with the entity it nests)', () => {
  const folded = { id: 'use', title: 'Use', nestedModel: 'm-back', nestedEntity: 'pool' };
  it('opens the nested model on the nested entity where the host takes it, led by the nesting entity', () => {
    expect(foldedAction(folded, modeConfig('modelPage'), ctx({ hostOpensNested: true }))).toEqual({
      type: 'openNested',
      to: { modelId: 'm-back', entity: 'pool', via: 'Use', fromEntity: 'use' },
    });
  });
  it('follows the panel link to the nested model, else does nothing', () => {
    expect(foldedAction(folded, modeConfig('dashboard'), ctx({ hasNestedLink: true }))).toEqual({
      type: 'go',
      url: '/m/m-back',
    });
    expect(foldedAction(folded, modeConfig('dashboard'), ctx())).toEqual({ type: 'none' });
  });
  it('is picked like any card', () => {
    expect(clickAction({ id: 'use', kind: 'own' }, modeConfig('modelPage'), ctx())).toEqual({
      type: 'pick',
      id: 'use',
    });
  });
});
