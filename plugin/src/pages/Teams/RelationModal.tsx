import React, { useMemo, useState } from 'react';
import { SkeletonText } from '../../components/Skeleton';
import { css } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { Alert, Button, Combobox, Input, Modal, RadioButtonGroup, Text, useStyles2 } from '@grafana/ui';

import { parseTeamsChannel } from '../../components/AppConfig/teamsChannel';
import { coveredBy, filterRows, pick, topmost } from '../../components/entityTree/picks';
import { EntityTreePane } from '../../components/entityTree/EntityTreePane';
import { EntityTreeRow } from '../../components/entityTree/EntityTreeRow';
import { SelectedPane } from '../../components/entityTree/SelectedPane';
import { FOLLOW_FILTERS, FollowFilter, Subscription, SubscriptionKind } from '../../models';
import { hasChildren, TreeRow, visibleRows } from '../../components/entityTree/tree';

export interface Choice {
  value: string;
  label: string;
  description?: string;
  /** Why it can't be chosen. */
  disabled?: boolean;
}

interface Props {
  /** What the picker at the top chooses: the team (on a model's page) or the model (on a team's drawer). */
  pickLabel: 'Team' | 'Model';
  /** The model the entities belong to, for the tree's labels. */
  modelName: string;
  /** The relation as saved; none: a new one (the picker chooses its team or model). */
  saved?: { key: string; name: string; subscription: Subscription };
  /** The picker's options and its choice (a new relation only). */
  choices: Choice[];
  target: string;
  onTarget: (key: string) => void;
  /** The model's entities as a tree; none: still reading. */
  rows?: TreeRow[];
  /** Whether the user may make the team act on entities (the model's owner team's admins and Grafana Admins), and why not. */
  canAct: boolean;
  actReason?: string;
  busy: boolean;
  error?: string;
  onApply: (key: string, value: Subscription) => void;
  onClose: () => void;
}

/** One field of the form: a narrow label with its control right after it, centered on one line. */
function Row({ label, error, children }: { label: string; error?: string; children: React.ReactNode }) {
  const s = useStyles2(getStyles);
  return (
    <div className={s.field} role="group" aria-label={label}>
      <span className={s.label}>{label}</span>
      <div>
        {children}
        {error && <div className={s.error}>{error}</div>}
      </div>
    </div>
  );
}

/** Every entity of the tree is covered by the picks. */
const isAll = (rows: TreeRow[], picked: string[]) => {
  const covered = coveredBy(rows, picked);
  return rows.length > 0 && rows.every((r) => covered.has(r.id) || picked.includes(r.id));
};

/**
 * The one modal that adds and edits the relation between a team and a model, from either side (a model's Teams box,
 * a team's Models box): the picker (Team or Model; fixed when editing), Part (Acts on: gets the entities' cards instead of
 * the owner; Follows: a read-only copy; Acts on is disabled with its reason when the user may not set it, and fixed when
 * editing), Entities (All, or Choose: the two-pane tree as in Select targets, a pick covers everything below it), Which
 * cards (Follows only) and Channel (the team's own, or another for this model). Acts on saves the entities exactly (a
 * pick and everything below it, so an entity added later goes to the owner); Follows saves All entities as such, so
 * entities added later are followed too.
 */
export function RelationModal({
  pickLabel,
  modelName,
  saved,
  choices,
  target,
  onTarget,
  rows = [],
  canAct,
  actReason,
  busy,
  error,
  onApply,
  onClose,
}: Props) {
  const s = useStyles2(getStyles);
  const sub = saved?.subscription;
  const [kind, setKind] = useState<SubscriptionKind>(sub?.kind ?? (canAct ? 'assigned' : 'following'));
  const [filter, setFilter] = useState<FollowFilter>(sub?.filter ?? 'all');
  const [channel, setChannel] = useState(sub?.channel ?? '');
  const [another, setAnother] = useState(!!sub?.channel);
  const [picked, setPicked] = useState<string[] | undefined>();
  // All entities, or the chosen ones; a saved relation of every entity starts as All
  const [choose, setChoose] = useState<boolean | undefined>(sub ? (sub.all ? false : undefined) : false);
  const [query, setQuery] = useState('');
  const [collapsed, setCollapsed] = useState<Set<string>>();

  // The picks start from what is saved once the tree is read
  const start = useMemo(() => {
    if (!sub) {
      return [];
    }
    if (sub.all) {
      return rows.filter((r) => r.depth === 0).map((r) => r.id);
    }
    return topmost(rows, sub.entities ?? []);
  }, [sub, rows]);
  const roots = useMemo(() => rows.filter((r) => r.depth === 0).map((r) => r.id), [rows]);
  const savedAll = sub ? !!sub.all || (rows.length > 0 && isAll(rows, start)) : true;
  const choosing = choose ?? !savedAll;
  const current = choosing ? (picked ?? start) : roots;
  const covered = coveredBy(rows, current);
  const all = isAll(rows, current);
  const shown = useMemo(() => filterRows(rows, query), [rows, query]);
  // Parents start collapsed, except the ones with a pick under them, so what is selected is in view
  const closed =
    collapsed ??
    new Set(
      rows
        .filter(
          (r, i) =>
            r.depth > 0 &&
            hasChildren(rows, i) &&
            !rows.some((x) => x.key.startsWith(r.key + '/') && start.includes(x.id))
        )
        .map((r) => r.key)
    );
  const flip = (key: string) =>
    setCollapsed(() => {
      const n = new Set(closed);
      n.has(key) ? n.delete(key) : n.add(key);
      return n;
    });
  const titleOf = (id: string) => rows.find((r) => r.id === id)?.label ?? id;
  const items = all ? [] : current.map((id) => ({ id, title: titleOf(id) }));

  const parsed = parseTeamsChannel(channel);
  const channelId = another ? (parsed.id ?? '') : '';
  const channelBad = another && channel.trim() !== '' && !!parsed.error;
  const key = saved?.key ?? target;
  const apply = () => {
    const entities = [...new Set([...current, ...covered])];
    const channelPart = channelId ? { channel: channelId } : {};
    if (kind === 'following') {
      onApply(key, { kind: 'following', all, entities: all ? [] : entities, filter, ...channelPart });
    } else {
      onApply(key, { kind: 'assigned', entities, ...channelPart });
    }
  };
  const ready = key !== '' && current.length > 0 && !channelBad && (!another || channelId !== '');

  return (
    <Modal
      title={saved ? `Edit ${saved.name}` : pickLabel === 'Team' ? 'Add a team' : 'Add a model'}
      isOpen
      onDismiss={onClose}
      className={s.modal}
    >
      <div className={s.rows}>
        {!saved && (
          <Row label={pickLabel}>
            <Combobox
              width={36}
              aria-label={pickLabel}
              placeholder={pickLabel === 'Team' ? 'Choose a Grafana team' : 'Choose a model'}
              options={choices}
              value={target || null}
              onChange={(v) => onTarget(choices.find((c) => c.value === v.value)?.disabled ? '' : v.value)}
            />
          </Row>
        )}
        <Row label="Role">
          <div className={s.stack}>
            <RadioButtonGroup
              aria-label="Role"
              value={kind}
              disabled={!!saved}
              disabledOptions={canAct ? [] : ['assigned']}
              options={[
                { value: 'assigned', label: 'Acts on', description: "Gets the entities' cards instead of the owner" },
                { value: 'following', label: 'Follows', description: 'Gets a read-only copy of the cards' },
              ]}
              onChange={setKind}
            />
            {!canAct && !saved && key !== '' && (
              <Text color="secondary" variant="bodySmall">
                {actReason ?? ''}
              </Text>
            )}
          </div>
        </Row>
        <Row label="Entities">
          <RadioButtonGroup
            aria-label="Entities"
            value={choosing ? 'choose' : 'all'}
            options={[
              { value: 'all', label: 'All' },
              { value: 'choose', label: 'Choose…' },
            ]}
            onChange={(v) => setChoose(v === 'choose')}
          />
        </Row>
        {kind === 'following' && (
          <Row label="Filter">
            <RadioButtonGroup aria-label="Filter" value={filter} options={FOLLOW_FILTERS} onChange={setFilter} />
          </Row>
        )}
        <Row label="Channel" error={channelBad ? parsed.error : undefined}>
          <div className={s.stack}>
            <RadioButtonGroup
              aria-label="Channel"
              value={another ? 'another' : 'own'}
              options={[
                { value: 'own', label: "Team's channel" },
                { value: 'another', label: 'Another' },
              ]}
              onChange={(v) => setAnother(v === 'another')}
            />
            {another && (
              <Input
                width={36}
                aria-label="Channel link or ID for this model"
                value={channel}
                placeholder="Paste a channel link or ID"
                invalid={channelBad}
                onChange={(e) => setChannel(e.currentTarget.value)}
              />
            )}
          </div>
        </Row>
      </div>
      {choosing && (
        <div className={s.panes}>
          <EntityTreePane
            search={{ value: query, onChange: setQuery, placeholder: 'Search entities', ariaLabel: 'Search entities' }}
            label={`Entities of ${modelName}`}
            maxHeight="45vh"
            spaced
            footer={
              kind === 'assigned' && (
                <Text color="secondary" variant="bodySmall">
                  Entities added later go to the owner.
                </Text>
              )
            }
          >
            {rows.length === 0 && (
              <li className={s.empty}>
                <SkeletonText lines={3} />
              </li>
            )}
            {visibleRows(shown, query.trim() ? new Set() : closed).map((r) => {
              const i = shown.indexOf(r);
              const included = covered.has(r.id) && !current.includes(r.id);
              return (
                <EntityTreeRow
                  key={r.key}
                  id={r.id}
                  label={r.label}
                  indent={r.depth * 16 + 8}
                  checked={current.includes(r.id) || included}
                  included={included}
                  ariaLabel={r.label}
                  onCheck={(on) => setPicked(on ? pick(rows, current, r.id) : current.filter((x) => x !== r.id))}
                  chevron={
                    hasChildren(shown, i) ? { open: !closed.has(r.key), onToggle: () => flip(r.key) } : undefined
                  }
                />
              );
            })}
          </EntityTreePane>
          <SelectedPane
            list={current.length ? [{ id: 'm', modelId: 'm', label: modelName, items }] : []}
            count={all ? 1 : items.length}
            onSet={(_, p) => setPicked(p?.entities ?? [])}
          />
        </div>
      )}
      {error && (
        <Alert severity="error" title="Not saved">
          {error}
        </Alert>
      )}
      <Modal.ButtonRow>
        <Button variant="secondary" disabled={busy} onClick={onClose}>
          Cancel
        </Button>
        <Button variant="secondary" disabled={busy || !ready} onClick={apply}>
          Save
        </Button>
      </Modal.ButtonRow>
    </Modal>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  modal: css({ width: 760, maxWidth: '95vw' }),
  rows: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1.5), marginBottom: theme.spacing(2) }),
  field: css({
    display: 'grid',
    gridTemplateColumns: '120px minmax(0, 1fr)',
    alignItems: 'center',
    columnGap: theme.spacing(2),
  }),
  label: css({ fontWeight: theme.typography.fontWeightMedium }),
  error: css({ color: theme.colors.error.text, fontSize: theme.typography.bodySmall.fontSize }),
  stack: css({ display: 'flex', flexDirection: 'column', alignItems: 'flex-start', gap: theme.spacing(1) }),
  panes: css({ display: 'flex', gap: theme.spacing(2), alignItems: 'stretch' }),
  empty: css({ padding: theme.spacing(1), color: theme.colors.text.secondary }),
});
