import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { SelectableValue } from '@grafana/data';

import { errorMessage } from '../../backend';
import { appDatasources, ownerLookup, readAllModelStatus, RoutedModel } from '../../datasourceRoute';
import { rememberModelNames } from '../../modelNames';
import { TreeRow } from '../entityTree/tree';
import { readEntityTree } from '../entityTree/read';
import { readEntities } from './entities';
import { EntityRows } from './TargetRows';

/**
 * What the maintenance form's targets are chosen from: the models of every datasource, each once (`models`, for the
 * pickers), and the entities and tree of the models the window names or the modal opens, read once each through the
 * model's owning datasource (`need`). `given` is the datasource the form was opened with; it stands in when the page
 * lists none. `onProblem` gets the message when the models can't be read.
 */
export function useTargetData(given: string | undefined, onProblem: (message: string) => void) {
  const uids = useMemo(() => {
    const all = appDatasources().map((d) => d.uid);
    return all.length || !given ? all : [given];
  }, [given]);
  const [owners, setOwners] = useState<RoutedModel[]>([]);
  const dsUid = given ?? uids[0];
  const dsUidOf = useMemo(() => ownerLookup(owners, dsUid), [owners, dsUid]);
  const [models, setModels] = useState<Array<SelectableValue<string>>>();
  const [entities, setEntities] = useState<Record<string, EntityRows>>({});
  const [trees, setTrees] = useState<Record<string, TreeRow[]>>({});

  useEffect(() => {
    if (!uids.length) {
      return;
    }
    readAllModelStatus(uids).then(
      (r) => {
        setOwners(r.models);
        rememberModelNames(r.models);
        setModels(
          r.models
            .filter((m) => m.id && !m.error)
            .sort((a, b) => a.name.localeCompare(b.name))
            .map((m) => ({ label: m.name, value: m.id, description: m.type }))
        );
      },
      (e) => onProblem(errorMessage(e))
    );
  }, [uids, onProblem]);

  const asked = useRef(new Set<string>());
  const need = useCallback(
    (id: string) => {
      const ds = dsUidOf(id);
      if (!ds || !id || asked.current.has(id.toLowerCase())) {
        return;
      }
      asked.current.add(id.toLowerCase());
      readEntityTree(ds, id).then(
        (rows) => setTrees((t) => ({ ...t, [id.toLowerCase()]: rows })),
        () => undefined
      );
      readEntities(ds, id).then(
        (rows) => setEntities((e) => ({ ...e, [id.toLowerCase()]: rows })),
        (e) => setEntities((x) => ({ ...x, [id.toLowerCase()]: { error: errorMessage(e) } }))
      );
    },
    [dsUidOf]
  );
  return { models, entities, trees, need, dsUidOf };
}
