import { useState, useEffect, useCallback } from 'react'
import i18next from 'i18next'
import { toast } from 'sonner'
import { getUserProfile, updateUserProfile, updateUserSettings } from '../api'
import { parseUserSettings } from '../lib'
import type {
  UserProfile,
  UserSettings,
  UpdateUserRequest,
  UpdateUserSettingsRequest,
} from '../types'

// ============================================================================
// Profile Hook
// ============================================================================

export function useProfile() {
  const [profile, setProfile] = useState<UserProfile | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState(false)
  const [updating, setUpdating] = useState(false)

  // Fetch user profile (with optional silent mode)
  const fetchProfile = useCallback(async (silent = false) => {
    // eflow: 首次读取失败由页面显示错误和重试；静默刷新失败时保留旧数据并提示。
    const fail = () => {
      if (silent) toast.error(i18next.t('Failed to load profile'))
      else setError(true)
    }
    try {
      if (!silent) {
        setLoading(true)
        setError(false)
      }
      const response = await getUserProfile()

      if (response.success && response.data) {
        setProfile(response.data)
      } else {
        fail()
      }
    } catch (error) {
      // eslint-disable-next-line no-console
      console.error('Failed to fetch profile:', error)
      fail()
    } finally {
      if (!silent) {
        setLoading(false)
      }
    }
  }, [])

  // Refresh profile silently (without loading state)
  const refreshProfile = useCallback(async () => {
    await fetchProfile(true)
  }, [fetchProfile])

  // eflow: 保存成功后直接更新本地资料，不重新读取，避免影响其他未保存的表单。
  const patchProfile = useCallback((patch: Partial<UserProfile>) => {
    setProfile((current) => current && { ...current, ...patch })
  }, [])

  const patchSettings = useCallback((patch: Partial<UserSettings>) => {
    setProfile(
      (current) =>
        current && {
          ...current,
          setting: JSON.stringify({
            ...parseUserSettings(current.setting),
            ...patch,
          }),
        }
    )
  }, [])

  // Update user profile
  const updateProfile = useCallback(
    async (data: UpdateUserRequest): Promise<boolean> => {
      try {
        setUpdating(true)
        const response = await updateUserProfile(data)

        if (response.success) {
          toast.success(i18next.t('Profile updated successfully'))
          await refreshProfile() // Refresh profile silently
          return true
        }

        toast.error(response.message || i18next.t('Failed to update profile'))
        return false
      } catch (error) {
        // eslint-disable-next-line no-console
        console.error('Failed to update profile:', error)
        toast.error(i18next.t('Failed to update profile'))
        return false
      } finally {
        setUpdating(false)
      }
    },
    [refreshProfile]
  )

  // Update user settings
  const updateSettings = useCallback(
    async (data: UpdateUserSettingsRequest): Promise<boolean> => {
      try {
        setUpdating(true)
        const response = await updateUserSettings(data)

        if (response.success) {
          toast.success(i18next.t('Settings updated successfully'))
          await refreshProfile() // Refresh profile silently
          return true
        }

        toast.error(response.message || i18next.t('Failed to update settings'))
        return false
      } catch (error) {
        // eslint-disable-next-line no-console
        console.error('Failed to update settings:', error)
        toast.error(i18next.t('Failed to update settings'))
        return false
      } finally {
        setUpdating(false)
      }
    },
    [refreshProfile]
  )

  // Initial fetch
  useEffect(() => {
    fetchProfile()
  }, [fetchProfile])

  return {
    profile,
    loading,
    error,
    updating,
    fetchProfile,
    refreshProfile,
    patchProfile,
    patchSettings,
    updateProfile,
    updateSettings,
  }
}
