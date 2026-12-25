/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { api } from '@/lib/api'
import type { PerformanceMetricsData, PerfSummaryAllData } from './types'

/** 调用方自己显示错误和重试时传 inlineError，避免再弹一次提示 */
type RequestOptions = { inlineError?: boolean }

const errorOptions = (options?: RequestOptions) =>
  options?.inlineError
    ? { skipErrorHandler: true, skipBusinessError: true }
    : {}

/** 管理员专用：全站性能汇总（含私有分组），后端 AdminAuth。 */
export async function getDashboardPerfMetricsSummary(
  hours = 24,
  options?: RequestOptions
): Promise<PerfSummaryAllData> {
  const res = await api.get<PerfSummaryAllData>(
    '/api/data/perf-metrics/summary',
    {
      ...errorOptions(options),
      params: { hours },
    }
  )
  return res.data
}

/** 只汇总访问者可用的分组（模型广场、排行榜、普通用户仪表盘）。 */
export async function getPerfMetricsSummary(
  hours = 24,
  options?: RequestOptions
): Promise<PerfSummaryAllData> {
  const res = await api.get<PerfSummaryAllData>('/api/perf-metrics/summary', {
    ...errorOptions(options),
    params: { hours },
  })
  return res.data
}

export async function getPerfMetrics(
  modelName: string,
  hours = 24,
  options?: RequestOptions
): Promise<PerformanceMetricsData> {
  const res = await api.get<PerformanceMetricsData>('/api/perf-metrics', {
    ...errorOptions(options),
    params: {
      model: modelName,
      hours,
    },
  })
  return res.data
}
