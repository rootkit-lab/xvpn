import { useCallback } from 'react'
import { usePollingData } from '@/hooks/use-polling-data'
import { api, type MaintenanceFlag } from '@/lib/api'

const DEFAULT_MSG = 'Sistema em manutenção — atualização em andamento'

/** Poll /maintenance.json (Nginx) + /api/status — works while Go is down. */
export function useMaintenance(): { active: boolean; message: string } {
  const fetchFlag = useCallback(async (): Promise<MaintenanceFlag> => {
    try {
      return await api.maintenance()
    } catch {
      return { active: false }
    }
  }, [])
  const fetchStatus = useCallback(() => api.status().catch(() => null), [])
  const { data: flag } = usePollingData(fetchFlag, 3_000)
  const { data: status } = usePollingData(fetchStatus, 5_000)

  if (flag?.active) {
    return { active: true, message: flag.message?.trim() || DEFAULT_MSG }
  }
  if (status?.maintenance) {
    return {
      active: true,
      message: status.maintenance_message?.trim() || DEFAULT_MSG,
    }
  }
  return { active: false, message: DEFAULT_MSG }
}
