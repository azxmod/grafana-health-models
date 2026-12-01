import React, { useRef, useState } from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { Alert, Button, CodeEditor, ConfirmModal, Drawer, Stack, Text, useStyles2 } from '@grafana/ui';

import { conflictOf, errorMessage } from '../../../backend';
import { DiscardConfirm } from '../../../components/DiscardConfirm';
import { DrawerTitle } from '../../../components/DrawerTitle';
import { Section } from '../../../components/Section';
import {
  isExists,
  listCustomModels,
  ListedModel,
  putModelYaml,
  readModelYaml,
  validationErrors,
  yamlName,
} from '../../../customModels';
import { lastChangeText } from '../../../models';

/** What the drawer starts from: a new model (maybe with a text), or a stored one to edit. */
export type DefinitionStart = { kind: 'new' } | { kind: 'edit'; name: string; rev: number; yaml: string };

interface Props {
  start: DefinitionStart;
  onClose: () => void;
  /** The model was stored under `name`. */
  onSaved: (name: string, replaced: boolean) => void;
}

const EXAMPLE = `apiVersion: healthmodels.azxmod.github.io/v1
kind: HealthModel
name: my-model
entities:
  - name: my-model
`;

/**
 * Add model and Edit definition: the model's YAML in an editor, Upload file to fill it from a file, Save. The name is
 * the text's `name:`. The parser's errors, each with its line and path, show under the editor and nothing is stored.
 * A name that a file of the models folder defines is refused (423); a name stored through the API asks before it
 * replaces that model, and says who saved it and when. A click outside never closes the drawer; the close button, Esc
 * and Cancel do, and once the text differs from where it started they ask first.
 */
export function ModelDefinitionDrawer({ start, onClose, onSaved }: Props) {
  const s = useStyles2(getStyles);
  const editing = start.kind === 'edit' ? start : undefined;
  const initial = editing?.yaml ?? '';
  const [text, setText] = useState(initial);
  const [rev, setRev] = useState(editing?.rev);
  const [errors, setErrors] = useState<string[]>([]);
  const [message, setMessage] = useState<string>();
  const [stale, setStale] = useState<string>();
  const [replace, setReplace] = useState<{ model: ListedModel }>();
  const [asking, setAsking] = useState(false);
  const input = useRef<HTMLInputElement>(null);
  const [busy, setBusy] = useState(false);
  const dirty = text !== initial;

  const close = () => (dirty ? setAsking(true) : onClose());
  const clearAnswers = () => {
    setErrors([]);
    setMessage(undefined);
    setStale(undefined);
  };

  const save = async () => {
    clearAnswers();
    const name = yamlName(text);
    if (!name) {
      setMessage('The text has no name: at its top level. The name is the model’s name.');
      return;
    }
    if (editing) {
      if (name !== editing.name) {
        setMessage(`The name stays ${editing.name}: a model is renamed by saving a new one and deleting this one.`);
        return;
      }
      await send(name, rev, true);
      return;
    }
    let listed: ListedModel[];
    try {
      listed = await listCustomModels();
    } catch (e) {
      setMessage(errorMessage(e));
      return;
    }
    const same = listed.find((m) => m.name === name);
    if (same?.source === 'folder') {
      setMessage(
        `The model ${name} is defined by the file ${same.file} in the models folder, so it can't be added here.`
      );
      return;
    }
    if (same) {
      setReplace({ model: same });
      return;
    }
    await send(name, undefined, false);
  };

  // One save; what the answer says goes under the editor
  const send = async (name: string, readRev: number | undefined, replaced: boolean) => {
    setBusy(true);
    try {
      await putModelYaml(name, text, readRev);
      onSaved(name, replaced);
    } catch (e) {
      const conflict = conflictOf<{ rev: number }>(e);
      const lines = validationErrors(e);
      if (isExists(e)) {
        // Another person stored this name since the list was read: ask about replacing theirs
        const now = (await listCustomModels().catch(() => [])).find((m) => m.name === name && m.source === 'api');
        if (now) {
          setReplace({ model: now });
        } else {
          setMessage(errorMessage(e));
        }
      } else if (conflict) {
        setRev(conflict.rev);
        const who = conflict.lastChange
          ? `${conflict.lastChange.by} (${lastChangeText(conflict.lastChange)})`
          : 'Someone else';
        setStale(
          `${who} changed this model after you opened it. Save again to replace their version, or Reload to see it.`
        );
      } else if (lines.length) {
        setErrors(lines);
      } else {
        setMessage(errorMessage(e));
      }
    } finally {
      setBusy(false);
    }
  };
  const reload = async () => {
    if (!editing) {
      return;
    }
    clearAnswers();
    try {
      const listed = (await listCustomModels()).find((m) => m.name === editing.name && m.source === 'api');
      setText(await readModelYaml(editing.name));
      setRev(listed?.rev);
    } catch (e) {
      setMessage(errorMessage(e));
    }
  };
  const pick = async (f: File | undefined) => {
    if (f) {
      setText(await f.text());
      clearAnswers();
    }
  };

  return (
    <Drawer
      title={<DrawerTitle icon="file-alt" title={editing ? `Edit ${editing.name}` : 'Add model'} />}
      size="lg"
      closeOnMaskClick={false}
      onClose={close}
    >
      <Stack direction="column" gap={2}>
        <Section
          title="Definition"
          description={
            <>
              The model as YAML, in the{' '}
              <a
                href="https://github.com/azxmod/grafana-health-models/blob/main/docs/health-models/custom/reference.md"
                target="_blank"
                rel="noreferrer"
              >
                model file format
              </a>
              . Its name is the model&apos;s name.
            </>
          }
          actions={
            <>
              <input
                ref={input}
                type="file"
                accept=".yaml,.yml,application/yaml,text/yaml"
                hidden
                aria-label="YAML file of the model"
                data-testid="model-definition-file"
                onChange={(e) => {
                  void pick(e.currentTarget.files?.[0]);
                  e.currentTarget.value = '';
                }}
              />
              <Button variant="secondary" size="sm" icon="upload" onClick={() => input.current?.click()}>
                Upload file
              </Button>
              {!editing && !text && (
                <Button variant="secondary" size="sm" onClick={() => setText(EXAMPLE)}>
                  Start from a minimal model
                </Button>
              )}
            </>
          }
        >
          <div className={s.editor} data-testid="model-definition-editor">
            <CodeEditor
              value={text}
              language="yaml"
              height={440}
              showLineNumbers
              showMiniMap={false}
              onChange={(v) => setText(v)}
              onBlur={(v) => setText(v)}
            />
          </div>
          {stale && (
            <Alert severity="warning" title="The model changed" data-testid="model-definition-stale">
              <Stack direction="column" gap={1}>
                <span>{stale}</span>
                <div>
                  <Button variant="secondary" size="sm" onClick={reload}>
                    Reload
                  </Button>
                </div>
              </Stack>
            </Alert>
          )}
          {message && (
            <Alert severity="error" title="Not saved" data-testid="model-definition-error">
              {message}
            </Alert>
          )}
          {errors.length > 0 && (
            <Alert
              severity="error"
              title="The model doesn't validate; nothing was saved"
              data-testid="model-definition-errors"
            >
              <ul className={s.errors}>
                {errors.map((e) => (
                  <li key={e}>{e}</li>
                ))}
              </ul>
            </Alert>
          )}
          <Stack justifyContent="flex-end" gap={1}>
            <Text color="secondary" variant="bodySmall">
              {dirty ? 'Unsaved changes' : ''}
            </Text>
            <Button variant="secondary" onClick={close}>
              Cancel
            </Button>
            <Button variant="secondary" icon="save" onClick={save} disabled={busy || !text.trim()}>
              Save
            </Button>
          </Stack>
        </Section>
      </Stack>
      <ConfirmModal
        isOpen={!!replace}
        title="Replace the model?"
        body={
          replace
            ? `${replace.model.name} replaces the model saved${
                replace.model.lastChange
                  ? ` by ${replace.model.lastChange.by} at ${lastChangeText(replace.model.lastChange)?.replace(/^.*?, /, '')}`
                  : ''
              }. Its owner, settings and cards stay.`
            : ''
        }
        confirmText="Replace"
        onConfirm={() => {
          const m = replace?.model;
          setReplace(undefined);
          if (m) {
            void send(m.name, m.rev, true);
          }
        }}
        onDismiss={() => setReplace(undefined)}
      />
      <DiscardConfirm
        isOpen={asking}
        body="Discard what you entered?"
        onDiscard={() => {
          setAsking(false);
          onClose();
        }}
        onKeep={() => setAsking(false)}
      />
    </Drawer>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  editor: css({ border: `1px solid ${theme.colors.border.weak}`, borderRadius: theme.shape.radius.default }),
  errors: css({ margin: 0, paddingLeft: theme.spacing(2), fontFamily: theme.typography.fontFamilyMonospace }),
});
