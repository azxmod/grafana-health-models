import { useEffect, useState } from 'react';
import { getResource } from '../../resource';

/** The IDs of the viewer's Grafana teams (/api/user/teams); none: not read yet, or no teams. */
export function useMyTeams(): string[] | undefined {
  const [ids, setIds] = useState<string[]>();
  useEffect(() => {
    getResource<Array<{ id: number }>>('/api/user/teams')
      .then((ts) => setIds(ts.map((t) => String(t.id))))
      .catch(() => setIds([]));
  }, []);
  return ids;
}
