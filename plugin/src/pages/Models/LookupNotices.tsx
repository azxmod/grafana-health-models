import React from 'react';
import { Alert } from '@grafana/ui';

import type { LookupState } from './useModelLookup';

/** What the model page says while it looks for its model in the sources (useModelLookup), and when it can't be found. */
export function LookupNotices({ state, failures }: { state: LookupState; failures?: string[] }) {
  return (
    <>
      {state === 'reading' && (
        <Alert severity="info" title="Reading the models" data-testid="model-page-reading">
          Looking for this model in the sources.
        </Alert>
      )}
      {state === 'retrying' && (
        <Alert severity="warning" title="Not found yet: a source hasn't answered" data-testid="model-page-retrying">
          {(failures ?? []).map((f) => (
            <div key={f}>{f}</div>
          ))}
          <div>Looking again.</div>
        </Alert>
      )}
      {state === 'failed' && (
        <Alert severity="error" title="Can't read the models of every source" data-testid="model-page-source-error">
          {(failures ?? []).map((f) => (
            <div key={f}>{f}</div>
          ))}
        </Alert>
      )}
      {state === 'found' && !!failures?.length && (
        <Alert
          severity="warning"
          title="A source hasn't answered: the models shown are as last read"
          data-testid="model-page-stale"
        >
          {failures.map((f) => (
            <div key={f}>{f}</div>
          ))}
        </Alert>
      )}
      {state === 'missing' && (
        <Alert severity="warning" title="No source lists this model" data-testid="model-page-missing">
          Every source answered and none has it. It may have been deleted, or the link is for another Grafana.
        </Alert>
      )}
    </>
  );
}
