import React, { useEffect, useMemo, useState } from 'react';
import { SkeletonText } from '../Skeleton';
import { css } from '@emotion/css';
import { GrafanaTheme2, IconName, SelectableValue } from '@grafana/data';
import { Button, Checkbox, Icon, IconButton, Modal, Text, useStyles2 } from '@grafana/ui';

import { TreeRow } from '../entityTree/tree';
import { EntityRow } from './entities';
import { coveredBy, filterRows, pick, topmost } from '../entityTree/picks';
import { TargetForm } from './maintenanceResource';
import { EntityTreePane } from '../entityTree/EntityTreePane';
import { EntityTreeRow } from '../entityTree/EntityTreeRow';
import { Pick, SelectedPane } from '../entityTree/SelectedPane';

/** A model's entities as the form read them: the rows, or why they couldn't be read; none: still reading. */
export type EntityRows = EntityRow[] | { error: string } | undefined;

interface Props {
  isOpen: boolean;
  /** The models to choose from; none: still reading. */
  models?: Array<SelectableValue<string>>;
  /** The window's targets: what the modal opens with. */
  targets: TargetForm[];
  nameOf: (modelId: string) => string;
  /** The entities and the trees of the models read so far, by lower-case model ID. */
  entities: Record<string, EntityRows>;
  trees: Record<string, TreeRow[]>;
  /** A model was opened (or has picks): read its entities. */
  onNeed: (modelId: string) => void;
  onApply: (targets: TargetForm[]) => void;
  onClose: () => void;
}

const key = (id: string) => id.toLowerCase();

/**
 * One modal, "Select targets", for the targets of a window: a search box and every model as a top node (its icon, name,
 * a checkbox and a chevron) with its entities as an indented tree under it, read when the model is opened. Ticking a model
 * is all its entities; ticking entities instead narrows it (the model is then partly ticked); a pick covers everything
 * below it, shown as included, and picking a parent folds the picks below it into it. A model that is ticked has its
 * entities included (untick it to narrow). Apply gives the targets back: a model ticked is a target with no entities (the Model), a model with
 * picks one with its entities.
 */
export function TargetsModal({ isOpen, models, targets, nameOf, entities, trees, onNeed, onApply, onClose }: Props) {
  const s = useStyles2(getStyles);
  const [draft, setDraft] = useState<Record<string, Pick>>({});
  const [query, setQuery] = useState('');
  const [expanded, setExpanded] = useState<Set<string>>(new Set());
  const [was, setWas] = useState(false);
  // Each opening starts from the window's targets, the models that are targets open, an empty search
  if (isOpen !== was) {
    setWas(isOpen);
    if (isOpen) {
      setDraft(
        Object.fromEntries(
          targets.filter((t) => t.modelId).map((t) => [key(t.modelId!), { modelId: t.modelId!, entities: t.entities }])
        )
      );
      setQuery('');
      // the models that are targets are open, the others closed
      setExpanded(new Set(targets.filter((t) => t.modelId).map((t) => key(t.modelId!))));
    }
  }
  useEffect(() => {
    if (isOpen) {
      expanded.forEach((id) => {
        const m = (models ?? []).find((x) => key(String(x.value)) === id);
        onNeed(m ? String(m.value) : id);
      });
    }
  }, [isOpen, expanded, models, onNeed]);

  const searching = query.trim() !== '';
  const q = query.trim().toLowerCase();
  const list = useMemo(
    () => [...(models ?? [])].sort((a, b) => String(a.label).localeCompare(String(b.label))),
    [models]
  );
  const flip = (id: string) =>
    setExpanded((e) => {
      const n = new Set(e);
      n.has(id) ? n.delete(id) : n.add(id);
      return n;
    });
  const set = (id: string, p: Pick | undefined) =>
    setDraft((d) => {
      const n = { ...d };
      if (p) {
        n[id] = p;
      } else {
        delete n[id];
      }
      return n;
    });

  const apply = () => {
    // the targets as they were stay in their order; new ones follow, by name
    const kept = targets
      .filter((t) => t.modelId && draft[key(t.modelId)])
      .map((t) => {
        const p = draft[key(t.modelId!)];
        return { ...t, entities: p.entities };
      });
    const have = new Set(kept.map((t) => key(t.modelId!)));
    const added = list
      .filter((m) => draft[key(String(m.value))] && !have.has(key(String(m.value))))
      .map((m) => {
        const p = draft[key(String(m.value))];
        return { modelId: String(m.value), entities: p.entities } as TargetForm;
      });
    onApply([...kept, ...added]);
  };

  // The right pane: what is selected, by model (models by name), each pick called by its title
  const selectedList = list
    .filter((m) => draft[key(String(m.value))])
    .map((m) => {
      const id = key(String(m.value));
      const p = draft[id];
      const tree = trees[id] ?? [];
      const rows = entities[id];
      const titleOf = (e: string) =>
        tree.find((r) => r.id === e)?.label ??
        (Array.isArray(rows) ? rows.find((r) => r.name === e)?.title : undefined) ??
        e;
      return {
        id,
        modelId: p.modelId,
        label: String(m.label),
        items: topmost(tree, p.entities).map((e) => ({ id: e, title: titleOf(e) })),
      };
    });
  const count = selectedList.reduce((n, p) => n + Math.max(p.items.length, 1), 0);

  return (
    <Modal title="Select targets" isOpen={isOpen} onDismiss={onClose} className={s.modal}>
      <div className={s.panes}>
        <EntityTreePane
          search={{
            value: query,
            onChange: setQuery,
            placeholder: 'Search the models and entities',
            ariaLabel: 'Search targets',
            autoFocus: true,
          }}
          label="Select targets"
          maxHeight="55vh"
        >
          {!models && (
            <li className={s.empty}>
              <SkeletonText lines={3} />
            </li>
          )}
          {list.map((m) => {
            const modelId = String(m.value);
            const id = key(modelId);
            const p = draft[id];
            const rows = entities[id];
            const info = Array.isArray(rows) ? rows : [];
            const root = new Set(info.filter((r) => r.root).map((r) => r.name));
            const tree: TreeRow[] =
              (trees[id]?.length ?? 0) > 0
                ? trees[id]
                : info
                    .filter((r) => !r.root)
                    .map((r) => ({ id: r.name, label: r.title, depth: 0, key: `root/${r.name}` }));
            const offset = tree.some((r) => root.has(r.id) && r.depth === 0) ? 1 : 0;
            const meta = new Map(info.map((r) => [r.name, r]));
            const matchesName = String(m.label).toLowerCase().includes(q);
            const matched = filterRows(tree, query).filter((r) => !root.has(r.id));
            // a search shows the models that match by name, and those with a matching entity (opened)
            if (searching && !matchesName && matched.length === 0 && Array.isArray(rows)) {
              return null;
            }
            if (searching && !matchesName && !Array.isArray(rows)) {
              return null;
            }
            const open = expanded.has(id) || (searching && matched.length > 0 && !matchesName);
            const isModel = !!p && p.entities.length === 0;
            const picked = p ? topmost(tree, p.entities) : [];
            const covered = coveredBy(tree, picked);
            const rootIcon = (info.find((r) => r.root)?.icon || undefined) as IconName | undefined;
            return (
              <React.Fragment key={id}>
                <li
                  role="treeitem"
                  aria-selected={isModel || picked.length > 0}
                  aria-expanded={open}
                  className={`${s.row} ${s.model}`}
                >
                  <IconButton
                    name={open ? 'angle-down' : 'angle-right'}
                    aria-label={`${open ? 'Collapse' : 'Expand'} ${m.label}`}
                    onClick={() => flip(id)}
                  />
                  <Checkbox
                    value={isModel}
                    indeterminate={!isModel && picked.length > 0}
                    aria-label={String(m.label)}
                    onChange={(e) => set(id, e.currentTarget.checked ? { modelId, entities: [] } : undefined)}
                  />
                  {rootIcon && <Icon name={rootIcon} size="sm" />}
                  <strong>{m.label}</strong>
                  {m.description && <Text color="secondary">{m.description}</Text>}
                </li>
                {open && !Array.isArray(rows) && (
                  <li className={s.empty} style={{ paddingLeft: 40 }}>
                    {rows ? rows.error : <SkeletonText lines={2} />}
                  </li>
                )}
                {open &&
                  Array.isArray(rows) &&
                  matched.map((r) => {
                    const included = isModel || (covered.has(r.id) && !picked.includes(r.id));
                    const icon = (meta.get(r.id)?.icon || undefined) as IconName | undefined;
                    return (
                      <EntityTreeRow
                        key={`${id}/${r.key}`}
                        id={r.id}
                        label={r.label}
                        indent={(Math.max(r.depth - offset, 0) + 1) * 16 + 8}
                        checked={picked.includes(r.id) || included}
                        included={included}
                        ariaLabel={`${m.label}: ${r.label}`}
                        onCheck={(on) => {
                          const now = on ? pick(tree, picked, r.id) : picked.filter((x) => x !== r.id);
                          set(id, now.length > 0 ? { modelId, entities: now } : undefined);
                        }}
                        icon={icon}
                      />
                    );
                  })}
              </React.Fragment>
            );
          })}
        </EntityTreePane>
        <SelectedPane list={selectedList} count={count} onSet={set} />
      </div>
      <Modal.ButtonRow>
        <Button variant="secondary" fill="outline" onClick={onClose}>
          Cancel
        </Button>
        <Button onClick={apply}>Apply</Button>
      </Modal.ButtonRow>
    </Modal>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  modal: css({ width: 900, maxWidth: '95vw' }),
  panes: css({ display: 'flex', gap: theme.spacing(2), alignItems: 'stretch' }),
  row: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(0.75),
    minHeight: 30,
    '&:hover': { background: theme.colors.action.hover },
  }),
  model: css({ marginTop: theme.spacing(0.5) }),
  empty: css({ padding: theme.spacing(1), color: theme.colors.text.secondary }),
});
