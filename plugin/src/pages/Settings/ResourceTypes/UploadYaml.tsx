import React, { useRef, useState } from 'react';
import { Alert, Button, Stack } from '@grafana/ui';

import { errorMessage } from '../../../backend';
import { useSave } from '../../../components/useSave';
import { Catalog, CatalogName, previewUpload, UploadCounts, uploadCatalog } from '../../../resourceTypes';

/**
 * Upload YAML: a file picker, the preview (how many rows renamed, added, hidden, dropped as equal) and Replace my
 * changes. An invalid file lists its errors, row by row, and changes nothing.
 */
export function UploadYaml({
  name,
  label,
  disabled,
  rev,
  onUploaded,
  onStale,
}: {
  name: CatalogName;
  label: string;
  disabled?: boolean;
  /** The catalog's revision the page read: an upload replaces all your changes, so a newer one refuses it. */
  rev: number;
  onUploaded: (c: Catalog) => void;
  /** The catalog as another person left it, when the upload was refused for it. */
  onStale: (c: Catalog) => void;
}) {
  const input = useRef<HTMLInputElement>(null);
  const [file, setFile] = useState<{ name: string; text: string }>();
  const [counts, setCounts] = useState<UploadCounts>();
  const [errors, setErrors] = useState<string[]>();
  const { busy, run } = useSave<Catalog>(onStale);

  const clear = () => {
    setFile(undefined);
    setCounts(undefined);
    setErrors(undefined);
  };
  const pick = async (f: File | undefined) => {
    clear();
    if (!f) {
      return;
    }
    const text = await f.text();
    setFile({ name: f.name, text });
    try {
      setCounts((await previewUpload(name, text)).counts);
    } catch (e) {
      setErrors(errorMessage(e).split('\n'));
    }
  };
  const replace = async () => {
    if (!file) {
      return;
    }
    const done = await run(async () => onUploaded(await uploadCatalog(name, file.text, rev)));
    if (done.ok) {
      clear();
    } else {
      setErrors(done.error.split('\n'));
    }
  };

  return (
    <>
      <input
        ref={input}
        type="file"
        accept=".yaml,.yml,application/yaml,text/yaml"
        hidden
        aria-label={`YAML file for the ${label} catalog`}
        data-testid={`upload-${name}`}
        onChange={(e) => {
          void pick(e.currentTarget.files?.[0]);
          e.currentTarget.value = '';
        }}
      />
      <Button variant="secondary" icon="upload" disabled={disabled} onClick={() => input.current?.click()}>
        Upload YAML
      </Button>
      {errors && (
        <Alert severity="error" title={`${file?.name ?? 'The file'} can't be used; nothing changed`} onRemove={clear}>
          <ul>
            {errors.map((e) => (
              <li key={e}>{e}</li>
            ))}
          </ul>
        </Alert>
      )}
      {counts && file && (
        <Alert severity="info" title={`${file.name}: what it changes`} onRemove={clear}>
          <Stack direction="column" gap={1}>
            <span data-testid="upload-preview">
              {counts.renamed} renamed, {counts.added} added, {counts.hidden} hidden, {counts.equal} dropped as equal to
              the shipped rows. Replace my changes keeps these and drops the rest of your changes.
            </span>
            <div>
              <Button onClick={replace} disabled={busy}>
                Replace my changes
              </Button>{' '}
              <Button variant="secondary" onClick={clear}>
                Cancel
              </Button>
            </div>
          </Stack>
        </Alert>
      )}
    </>
  );
}
