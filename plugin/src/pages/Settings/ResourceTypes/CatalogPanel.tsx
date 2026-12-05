import React, { useMemo, useState } from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { config } from '@grafana/runtime';
import { Alert, Button, ConfirmModal, IconButton, Input, LinkButton, Stack, Text, useStyles2 } from '@grafana/ui';

import { useSave } from '../../../components/useSave';
import { tableEmpty, tableHead } from '../../../components/listTable';
import { LastChange } from '../../../components/LastChange';
import { useSavedNote } from '../../../components/SavedNote';
import { Catalog, CATALOGS, downloadUrl, resetCatalog, saveCatalog } from '../../../resourceTypes';
import { IconSelect } from './Icons';
import {
  addRow,
  deleteRow,
  edit,
  EditRow,
  isDirty,
  markOf,
  matching,
  revert,
  rowProblems,
  setHidden,
  toEditRows,
  toSave,
} from './rows';
import { UploadYaml } from './UploadYaml';

/**
 * One catalog's tab: the table (type, name, icon, the row's mark and action), Add a type, Save, the downloads, Upload
 * YAML, Reset to shipped (providers). Edits stay on the page until Save.
 */
export function CatalogPanel({
  catalog,
  icons,
  search,
  onSearch,
  onSaved,
}: {
  catalog: Catalog;
  icons: string[];
  /** The types' search, in the page's filter row (its Clear filters empties it). */
  search: string;
  onSearch: (text: string) => void;
  onSaved: (c: Catalog) => void;
}) {
  const s = useStyles2(getStyles);
  const tab = catalog.name;
  const label = CATALOGS.find((c) => c.name === tab)!.label;
  const isCustom = tab === 'custom';
  const saved = useMemo(() => toEditRows(catalog), [catalog]);
  const [rows, setRows] = useState<EditRow[]>(saved);
  // The row just added, whose Type takes the focus
  const [focusId, setFocusId] = useState<string>();
  const save = useSave<Catalog>(onSaved);
  const busy = save.busy;
  const note = useSavedNote();
  const [result, setResult] = useState<{ text: string }>();
  const [confirmReset, setConfirmReset] = useState(false);
  // A new reply (after a save, an upload or a reset) replaces what is on the page
  const [seen, setSeen] = useState(saved);
  if (seen !== saved) {
    setSeen(saved);
    setRows(saved);
  }

  const problems = useMemo(() => rowProblems(rows, tab), [rows, tab]);
  const dirty = isDirty(rows, saved);
  const valid = problems.every((p) => p === '');
  const visible = matching(rows, search);
  const hasChanges = catalog.changes.length > 0;
  const act = async (fn: () => Promise<Catalog>, done: string) => {
    const r = await save.run(async () => onSaved(await fn()));
    if (r.ok) {
      setResult(undefined);
      note.show(done);
    } else {
      setResult({ text: r.error });
    }
  };
  const url = (changes: boolean) => config.appSubUrl + downloadUrl(tab, changes);

  return (
    <div data-testid={`catalog-${tab}`}>
      <Stack direction="column" gap={2}>
        <div className={s.toolbar}>
          <Stack gap={1} alignItems="center" wrap="wrap">
            <Button
              variant="secondary"
              icon="plus"
              onClick={() => {
                const next = addRow(rows);
                onSearch('');
                setFocusId(next[0].id);
                setRows(next);
              }}
            >
              Add a type
            </Button>
          </Stack>
          <Stack gap={4} alignItems="center" wrap="wrap" justifyContent="flex-end">
            <Stack gap={1} alignItems="center" wrap="wrap" justifyContent="flex-end">
              {note.status(dirty)}
              <Button
                aria-label={`Save the ${label} catalog`}
                disabled={busy || !dirty || !valid}
                onClick={() =>
                  act(() => saveCatalog(tab, toSave(rows), { rev: catalog.rev, base: catalog.changes }), 'Saved')
                }
              >
                Save
              </Button>
              <LinkButton variant="secondary" icon="download-alt" href={url(false)}>
                Download YAML
              </LinkButton>
              {!isCustom && (
                <LinkButton variant="secondary" icon="download-alt" href={url(true)}>
                  Download my changes
                </LinkButton>
              )}
              <UploadYaml
                name={tab}
                label={label}
                disabled={busy}
                rev={catalog.rev}
                onUploaded={(c) => {
                  onSaved(c);
                  setResult(undefined);
                  note.show('Saved');
                }}
                onStale={(c) => onSaved(c)}
              />
            </Stack>
            {!isCustom && (
              <Button
                variant="destructive"
                fill="outline"
                disabled={busy || !hasChanges}
                onClick={() => setConfirmReset(true)}
              >
                Reset to shipped
              </Button>
            )}
          </Stack>
        </div>
        {result && (
          <Alert severity="error" title="Not saved" onRemove={() => setResult(undefined)}>
            {result.text.split('\n').map((l) => (
              <div key={l}>{l}</div>
            ))}
          </Alert>
        )}
        {visible.length > 0 && (
          <table className={s.table}>
            <thead>
              <tr>
                <th>Type</th>
                <th>Name</th>
                <th>Icon</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {visible.map((i) => {
                const r = rows[i];
                const mark = markOf(r, tab);
                const hidden = r.state === 'hidden';
                const canHide = !isCustom && !!r.shipped && !hidden;
                return (
                  <tr key={r.id} className={hidden ? s.hidden : undefined}>
                    <td>
                      {r.shipped ? (
                        r.type
                      ) : (
                        <Input
                          width={36}
                          value={r.type}
                          aria-label={`Type of row ${i + 1}`}
                          autoFocus={r.id === focusId}
                          placeholder={isCustom ? 'shop/queue-worker' : 'Publisher.Service/type'}
                          onChange={(e) => setRows(edit(rows, i, { type: e.currentTarget.value }))}
                        />
                      )}
                      {problems[i] && <div className={s.error}>{problems[i]}</div>}
                    </td>
                    <td>
                      {hidden ? (
                        r.name
                      ) : (
                        <Input
                          width={28}
                          value={r.name}
                          aria-label={`Name of ${r.type || `row ${i + 1}`}`}
                          onChange={(e) => setRows(edit(rows, i, { name: e.currentTarget.value }))}
                        />
                      )}
                    </td>
                    <td>
                      {hidden ? (
                        r.icon ? (
                          <span>{r.icon}</span>
                        ) : null
                      ) : (
                        <IconSelect
                          value={r.icon}
                          icons={icons}
                          label={`Icon of ${r.type || `row ${i + 1}`}`}
                          onChange={(icon) => setRows(edit(rows, i, { icon }))}
                        />
                      )}
                    </td>
                    <td className={s.mark}>
                      <Stack gap={1} alignItems="center" wrap="nowrap">
                        {mark.label && <span className={s.markLabel}>{mark.label} ·</span>}
                        {mark.action && (
                          <Button
                            size="sm"
                            variant="secondary"
                            fill="text"
                            aria-label={`${mark.action} ${r.type || `row ${i + 1}`}`}
                            onClick={() =>
                              setRows(
                                mark.action === 'Revert'
                                  ? revert(rows, i)
                                  : mark.action === 'Unhide'
                                    ? setHidden(rows, i, false)
                                    : deleteRow(rows, i)
                              )
                            }
                          >
                            {mark.action}
                          </Button>
                        )}
                        {canHide && (
                          <IconButton
                            name="eye-slash"
                            tooltip="Hide: the card gets the fallback name and the cube"
                            aria-label={`Hide ${r.type}`}
                            onClick={() => setRows(setHidden(rows, i, true))}
                          />
                        )}
                      </Stack>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        )}
        {visible.length === 0 && (
          <div className={s.empty}>
            <Text color="secondary">{rows.length ? 'No type matches.' : 'No types yet.'}</Text>
          </div>
        )}
        <LastChange change={catalog.lastChange} />
      </Stack>
      <ConfirmModal
        isOpen={confirmReset}
        title={`Reset the ${label} catalog`}
        body="This drops all your changes to the shipped rows."
        confirmText="Reset to shipped"
        onConfirm={() => {
          setConfirmReset(false);
          void act(() => resetCatalog(tab, catalog.rev), 'Reset');
        }}
        onDismiss={() => setConfirmReset(false)}
      />
    </div>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  toolbar: css({
    display: 'flex',
    flexWrap: 'wrap',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: theme.spacing(2),
    marginTop: theme.spacing(2),
  }),
  // The shared table look (listTable.ts) on a native table: the header row, the cells' padding and height, the lines
  table: css({
    width: '100%',
    borderCollapse: 'collapse',
    'th, td': {
      padding: `${theme.spacing(0.5)} var(--table-x, ${theme.spacing(2)})`,
      textAlign: 'left',
      verticalAlign: 'middle',
    },
    th: {
      ...tableHead(theme),
      height: 32,
      padding: `0 var(--table-x, ${theme.spacing(2)})`,
      borderBottom: `1px solid ${theme.colors.border.weak}`,
    },
    td: { height: 44, borderBottom: `1px solid ${theme.colors.border.weak}` },
    'tbody tr:last-of-type td': { borderBottom: 'none' },
    'tbody tr:hover': { background: theme.colors.action.hover },
  }),
  empty: css(tableEmpty(theme)),
  hidden: css({ color: theme.colors.text.disabled }),
  error: css({ color: theme.colors.error.text, fontSize: theme.typography.bodySmall.fontSize }),
  mark: css({ whiteSpace: 'nowrap' }),
  markLabel: css({ color: theme.colors.text.secondary }),
});
