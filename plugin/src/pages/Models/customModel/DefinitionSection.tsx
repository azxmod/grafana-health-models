import React, { useCallback, useEffect, useState } from 'react';
import { OrgRole } from '@grafana/data';
import { config } from '@grafana/runtime';
import { Alert, Button, ConfirmModal, Stack, Text } from '@grafana/ui';

import { conflictOf, errorMessage } from '../../../backend';
import { BoxFooter } from '../../../components/BoxFooter';
import { LastChange } from '../../../components/LastChange';
import { Section } from '../../../components/Section';
import { useSavedNote } from '../../../components/SavedNote';
import { customNameOf, deleteCustomModel, listCustomModels, ListedModel, readModelYaml } from '../../../customModels';
import { DefinitionStart, ModelDefinitionDrawer } from './ModelDefinitionDrawer';

/** How long after a save the model's source has rescanned (the source reads again every 10 s). */
export const RESCAN_MS = 11000;

/** Saves `text` as a file in the browser. */
function saveAs(text: string, filename: string) {
  const url = URL.createObjectURL(new Blob([text], { type: 'application/yaml' }));
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  a.click();
  URL.revokeObjectURL(url);
}

/** Whether the viewer may add and change custom models: Grafana Admins. */
export const canManageModels = () => config.bootData.user.orgRole === OrgRole.Admin;

interface Props {
  /** The model's ID (custom/<name>). */
  id: string;
  /** The model changed: read it again (now, and once more after the source's rescan). */
  onChanged: () => void;
  /** The model is gone: leave its page. */
  onDeleted: () => void;
}

/**
 * The model page's Settings box Definition (Grafana Admins, custom models only). A model made through the API shows its
 * last change and Edit, Download YAML and Delete; a model of the models folder says which file defines it and offers
 * Download YAML only. Edit opens the same drawer as Add model, filled with the stored text, and saves with the
 * revision read. Delete asks first.
 */
export function DefinitionSection({ id, onChanged, onDeleted }: Props) {
  const name = customNameOf(id);
  const admin = canManageModels();
  const [listed, setListed] = useState<ListedModel[]>();
  const [drawer, setDrawer] = useState<DefinitionStart>();
  const [confirm, setConfirm] = useState(false);
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);
  const saved = useSavedNote();

  const read = useCallback(() => {
    listCustomModels().then(setListed, () => setListed([]));
  }, []);
  useEffect(() => {
    if (name && admin) {
      read();
    }
  }, [name, admin, read]);

  if (!name || !admin || !listed) {
    return null;
  }
  // A file of the folder wins a name: its model is the one that is served
  const api = listed.find((m) => m.name === name && m.source === 'api');
  const folder = listed.find((m) => m.name === name && m.source === 'folder');
  // Both: the file wins the name, and what Download gives is the file; the stored copy is only left to delete
  if (!api && !folder) {
    return null;
  }

  const edit = async () => {
    setError(undefined);
    try {
      // The list first: the revision may only be older than the text, which a save then refuses
      const fresh = (await listCustomModels()).find((m) => m.name === name && m.source === 'api');
      if (fresh?.rev === undefined) {
        setError('The model is no longer stored here.');
        return;
      }
      setDrawer({ kind: 'edit', name, rev: fresh.rev, yaml: await readModelYaml(name) });
    } catch (e) {
      setError(errorMessage(e));
    }
  };
  const remove = async () => {
    setConfirm(false);
    setBusy(true);
    setError(undefined);
    try {
      await deleteCustomModel(name, api?.rev);
      onDeleted();
    } catch (e) {
      const c = conflictOf(e);
      setError(c ? `${errorMessage(e)} Reload the page to see the current model.` : errorMessage(e));
      read();
    } finally {
      setBusy(false);
    }
  };
  // Grafana opens a link to its own address in the page, so the file is read and saved from here
  const downloadFile = async () => {
    setError(undefined);
    try {
      saveAs(await readModelYaml(name), `${name}.yaml`);
    } catch (e) {
      setError(errorMessage(e));
    }
  };
  const download = (
    <Button variant="secondary" icon="download-alt" onClick={downloadFile}>
      Download YAML
    </Button>
  );

  const deleteButton = (label: string) => (
    <Button variant="destructive" fill="outline" icon="trash-alt" onClick={() => setConfirm(true)} disabled={busy}>
      {label}
    </Button>
  );

  return (
    <Section title="Definition" description={!folder && api ? 'The model as it is stored in the plugin.' : undefined}>
      {error && (
        <Alert severity="error" title="Definition" onRemove={() => setError(undefined)}>
          {error}
        </Alert>
      )}
      {folder ? (
        <Stack alignItems="center" justifyContent="space-between" gap={2} wrap="wrap">
          <Text color="secondary">
            Defined in the file {folder.file} in the models folder.
            {api && ' A copy stored in the plugin is not used.'}
          </Text>
          <Stack gap={1}>
            {download}
            {api && deleteButton('Delete the stored copy')}
          </Stack>
        </Stack>
      ) : (
        api && (
          <BoxFooter change={<LastChange change={api.lastChange} />}>
            {saved.note}
            <Stack gap={1}>
              <Button variant="secondary" icon="pen" onClick={edit} disabled={busy}>
                Edit
              </Button>
              {download}
              {deleteButton('Delete')}
            </Stack>
          </BoxFooter>
        )
      )}
      {drawer && (
        <ModelDefinitionDrawer
          start={drawer}
          onClose={() => setDrawer(undefined)}
          onSaved={() => {
            setDrawer(undefined);
            saved.show('Saved; it shows within a few seconds');
            read();
            onChanged();
          }}
        />
      )}
      <ConfirmModal
        isOpen={confirm}
        title="Delete the model?"
        body={`${name} is removed from the plugin. Its owner, settings and open cards stay in the plugin's records, and come back if a model of that name is saved again.`}
        confirmText="Delete"
        onConfirm={remove}
        onDismiss={() => setConfirm(false)}
      />
    </Section>
  );
}
