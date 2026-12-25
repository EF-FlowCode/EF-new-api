import { useEffect } from 'react'
import { useQuery } from '@tanstack/react-query'
import { handleServerError } from '@/lib/handle-server-error'
import { requireServerSuccess } from '@/lib/server-error-message'
import { getUserGroups, getUserModels } from '../api'
import {
  getGroupFallback,
  getModelFallback,
  getVisibleGroups,
  shouldClearModelForGroup,
} from '../lib'
import type { GroupOption, ModelOption, PlaygroundConfig } from '../types'

type UsePlaygroundOptionsParams = {
  currentGroup: string
  currentModel: string
  setGroups: (groups: GroupOption[]) => void
  setModels: (models: ModelOption[]) => void
  updateConfig: <K extends keyof PlaygroundConfig>(
    key: K,
    value: PlaygroundConfig[K]
  ) => void
}

/** 不能发送的原因：模型 / 分组没取到，或当前分组没有模型 */
export type PlaygroundModelIssue = 'failed' | 'empty'

export function usePlaygroundOptions({
  currentGroup,
  currentModel,
  setGroups,
  setModels,
  updateConfig,
}: UsePlaygroundOptionsParams) {
  const {
    data: modelsData,
    error: modelsError,
    isError: isModelsError,
    isLoading: isLoadingModels,
    refetch: refetchModels,
  } = useQuery({
    queryKey: ['playground-models', currentGroup],
    queryFn: async () =>
      requireServerSuccess(await getUserModels(currentGroup)),
    enabled: currentGroup !== '',
    // 输入框里会说明失败并给重试，不跳 /500
    meta: { handlesServerError: true },
  })

  const {
    data: groupsData,
    error: groupsError,
    isError: isGroupsError,
    refetch: refetchGroups,
  } = useQuery({
    queryKey: ['playground-groups'],
    queryFn: async () => requireServerSuccess(await getUserGroups()),
    meta: { handlesServerError: true },
  })

  useEffect(() => {
    if (!isModelsError) return

    handleServerError(modelsError)
  }, [isModelsError, modelsError])

  useEffect(() => {
    if (!isGroupsError) return

    handleServerError(groupsError)
  }, [isGroupsError, groupsError])

  useEffect(() => {
    if (!modelsData) return

    setModels(modelsData)
    const fallback = getModelFallback(modelsData, currentModel)

    if (fallback) {
      updateConfig('model', fallback)
      return
    }

    if (shouldClearModelForGroup(modelsData, currentModel)) {
      updateConfig('model', '')
    }
  }, [modelsData, currentModel, setModels, updateConfig])

  useEffect(() => {
    if (!groupsData) return

    const visibleGroups = getVisibleGroups(groupsData, currentGroup)
    setGroups(visibleGroups)
    const fallback = getGroupFallback(visibleGroups, currentGroup)

    if (fallback) {
      updateConfig('group', fallback)
    }
  }, [groupsData, currentGroup, setGroups, updateConfig])

  const failed =
    (isModelsError && !modelsData) || (isGroupsError && !groupsData)
  let modelIssue: PlaygroundModelIssue | null = null
  if (failed) modelIssue = 'failed'
  else if (modelsData?.length === 0) modelIssue = 'empty'

  return {
    isLoadingModels,
    modelIssue,
    retryOptions: () => {
      if (isGroupsError) void refetchGroups()
      if (isModelsError) void refetchModels()
    },
  }
}
