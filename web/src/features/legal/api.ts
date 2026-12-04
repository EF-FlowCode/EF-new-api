import { api } from '@/lib/api'
import type { LegalDocumentResponse } from './types'

// Both documents drop the global `Cache-Control: no-store` for the same reason
// as getNotice in @/lib/api: the browser keeps an ETag to revalidate with.
export async function getUserAgreement(): Promise<LegalDocumentResponse> {
  const res = await api.get<LegalDocumentResponse>('/api/user-agreement', {
    headers: { 'Cache-Control': null },
  })
  return res.data
}

export async function getPrivacyPolicy(): Promise<LegalDocumentResponse> {
  const res = await api.get<LegalDocumentResponse>('/api/privacy-policy', {
    headers: { 'Cache-Control': null },
  })
  return res.data
}
