import {
  api,
  CALLER_HANDLED_REQUEST_CONFIG,
  unwrapApiResult,
  type ApiResult,
} from '@/lib/api'
import type { LeaderboardRange, ModelRankingPayload } from './types'

export async function getModelRanking(
  range: LeaderboardRange
): Promise<ModelRankingPayload> {
  const res = await api.get<ApiResult<ModelRankingPayload>>(
    '/api/model_ranking',
    {
      ...CALLER_HANDLED_REQUEST_CONFIG,
      params: { range },
      disableDuplicate: true,
    }
  )
  return unwrapApiResult(res.data, 'Failed to load')
}
