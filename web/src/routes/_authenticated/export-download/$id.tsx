import { createFileRoute } from '@tanstack/react-router'
import { ExportDownloadPage } from '@/features/usage-logs/components/export-download-page'

// eflow: 离线导出邮件里的下载链接。在已登录壳内：没登录先跳登录页，登录后回到这里自动下载。
export const Route = createFileRoute('/_authenticated/export-download/$id')({
  component: ExportDownloadRoute,
})

function ExportDownloadRoute() {
  const { id } = Route.useParams()
  return <ExportDownloadPage id={id} />
}
