import { useEffect, useMemo, useState } from 'react'
import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { Download } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { getRequestErrorMessage } from '@/lib/api'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { Skeleton } from '@/components/ui/skeleton'
import { DateTimePicker } from '@/components/datetime-picker'
import {
  createInvitationCode,
  fetchInvitationCode,
  updateInvitationCode,
} from '../api'
import {
  INVITATION_CODE_STATUS,
  type InvitationCodeSavePayload,
  type InvitationCodeStatus,
} from '../types'

type EditFormValues = {
  name: string
  count: number
  max_uses: number
  owner_user_id: number
  expired_time?: Date
}

const EMPTY_FORM: EditFormValues = {
  name: '',
  count: 1,
  max_uses: 1,
  owner_user_id: 0,
  expired_time: undefined,
}

const FORM_ID = 'invitation-code-form'

type EditInvitationCodeDrawerProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
  /** 要编辑的邀请码 id；null 表示新建 */
  editingId: number | null
  onSaved: () => void
}

export function EditInvitationCodeDrawer({
  open,
  onOpenChange,
  editingId,
  onSaved,
}: EditInvitationCodeDrawerProps) {
  const { t } = useTranslation()
  const isEdit = editingId !== null
  const [loading, setLoading] = useState(false)
  // 编辑时已成功载入的记录 id；没载入成功前不允许提交，免得用空表单覆盖原记录
  const [loadedId, setLoadedId] = useState<number | null>(null)
  const [submitting, setSubmitting] = useState(false)
  const [createdCodes, setCreatedCodes] = useState<string[] | null>(null)
  // 编辑表单不改状态，提交时把载入时的状态原样带回
  const [editingStatus, setEditingStatus] = useState<InvitationCodeStatus>(
    INVITATION_CODE_STATUS.ENABLED
  )

  const formSchema = useMemo(
    () =>
      z.object({
        name: z.string().trim().min(1, t('Please enter a name')),
        count: z.number(),
        max_uses: z.number(),
        owner_user_id: z.number(),
        expired_time: z.date().optional(),
      }),
    [t]
  )
  const form = useForm<EditFormValues>({
    resolver: zodResolver(formSchema),
    defaultValues: EMPTY_FORM,
  })

  // 打开时重置；编辑则载入该记录
  useEffect(() => {
    if (!open) return
    form.reset(EMPTY_FORM)
    setEditingStatus(INVITATION_CODE_STATUS.ENABLED)
    setLoadedId(null)
    if (editingId === null) {
      setLoading(false)
      return
    }

    let ignoreResult = false
    setLoading(true)
    fetchInvitationCode(editingId)
      .then((data) => {
        if (ignoreResult) return
        form.reset({
          name: data.name || '',
          count: 1,
          max_uses: data.max_uses ?? 0,
          owner_user_id: data.owner_user_id ?? 0,
          expired_time:
            data.expired_time && data.expired_time !== 0
              ? new Date(data.expired_time * 1000)
              : undefined,
        })
        setEditingStatus(data.status)
        setLoadedId(editingId)
      })
      .catch((e) => {
        if (ignoreResult) return
        toast.error(
          getRequestErrorMessage(e, t('Failed to load invitation code'))
        )
      })
      .finally(() => {
        if (!ignoreResult) setLoading(false)
      })

    return () => {
      ignoreResult = true
    }
  }, [open, editingId, form, t])

  const isReady = !isEdit || (!loading && loadedId === editingId)

  const closeAfterSave = () => {
    onSaved()
    onOpenChange(false)
  }

  const onSubmit = async (values: EditFormValues) => {
    if (!isReady) return
    setSubmitting(true)
    try {
      const payload: InvitationCodeSavePayload = {
        name: values.name,
        max_uses: Math.max(0, Math.floor(values.max_uses) || 0),
        owner_user_id: Math.max(0, Math.floor(values.owner_user_id) || 0),
        expired_time: values.expired_time
          ? Math.floor(values.expired_time.getTime() / 1000)
          : 0,
      }
      if (isEdit && editingId !== null) {
        payload.id = editingId
        payload.status = editingStatus
        await updateInvitationCode(payload)
        toast.success(t('Invitation code updated'))
        closeAfterSave()
      } else {
        payload.count = Math.max(1, Math.floor(values.count) || 1)
        const created = await createInvitationCode(payload)
        toast.success(t('Invitation code created'))
        if (Array.isArray(created) && created.length > 0) {
          // 先让用户看到 / 下载生成的码，关掉结果弹窗时再收起抽屉并刷新列表
          setCreatedCodes(created)
        } else {
          closeAfterSave()
        }
      }
    } catch (e) {
      toast.error(getRequestErrorMessage(e, t('Save failed')))
    } finally {
      setSubmitting(false)
    }
  }

  const closeCreatedDialog = () => {
    setCreatedCodes(null)
    closeAfterSave()
  }

  const handleDownloadCreated = () => {
    if (!createdCodes || createdCodes.length === 0) return
    const text = createdCodes.join('\n')
    const blob = new Blob([text], { type: 'text/plain;charset=utf-8' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = `${form.getValues('name') || 'invitation-codes'}.txt`
    document.body.appendChild(a)
    a.click()
    a.remove()
    URL.revokeObjectURL(url)
  }

  return (
    <>
      <Sheet open={open} onOpenChange={onOpenChange}>
        <SheetContent className='flex w-full flex-col gap-0 p-0 sm:max-w-md'>
          <SheetHeader className='border-b px-4 py-3 sm:px-6 sm:py-4'>
            <SheetTitle>
              {isEdit
                ? t('Update invitation code')
                : t('Create invitation code')}
            </SheetTitle>
            <SheetDescription>
              {isEdit
                ? t('Adjust name, expiry, max uses and owner')
                : t('Generate one or more invitation codes')}
            </SheetDescription>
          </SheetHeader>

          <Form {...form}>
            <form
              id={FORM_ID}
              onSubmit={form.handleSubmit(onSubmit)}
              className='flex-1 space-y-5 overflow-y-auto p-4 sm:p-6'
            >
              {loading ? (
                <Skeleton className='h-40 w-full' />
              ) : (
                <>
                  <FormField
                    control={form.control}
                    name='name'
                    render={({ field }) => (
                      <FormItem>
                        <FormLabel>{t('Name')}</FormLabel>
                        <FormControl>
                          <Input {...field} placeholder={t('Enter name')} />
                        </FormControl>
                        <FormMessage />
                      </FormItem>
                    )}
                  />

                  <FormField
                    control={form.control}
                    name='expired_time'
                    render={({ field }) => (
                      <FormItem>
                        <FormLabel>{t('Expiry time')}</FormLabel>
                        <FormControl>
                          <DateTimePicker
                            value={field.value}
                            onChange={field.onChange}
                            placeholder={t(
                              'Select expiry (leave empty for never)'
                            )}
                          />
                        </FormControl>
                        <FormMessage />
                      </FormItem>
                    )}
                  />

                  <div className='grid gap-3 sm:grid-cols-2'>
                    <FormField
                      control={form.control}
                      name='max_uses'
                      render={({ field }) => (
                        <FormItem>
                          <FormLabel>{t('Max uses')}</FormLabel>
                          <FormControl>
                            <Input
                              {...field}
                              type='number'
                              min={0}
                              onChange={(e) =>
                                field.onChange(Number(e.target.value) || 0)
                              }
                              placeholder={t('0 = unlimited')}
                            />
                          </FormControl>
                          <FormMessage />
                        </FormItem>
                      )}
                    />
                    <FormField
                      control={form.control}
                      name='owner_user_id'
                      render={({ field }) => (
                        <FormItem>
                          <FormLabel>{t('Owner user ID')}</FormLabel>
                          <FormControl>
                            <Input
                              {...field}
                              type='number'
                              min={0}
                              onChange={(e) =>
                                field.onChange(Number(e.target.value) || 0)
                              }
                              placeholder={t('0 = no owner')}
                            />
                          </FormControl>
                          <FormMessage />
                        </FormItem>
                      )}
                    />
                    {!isEdit && (
                      <FormField
                        control={form.control}
                        name='count'
                        render={({ field }) => (
                          <FormItem>
                            <FormLabel>{t('Generate count')}</FormLabel>
                            <FormControl>
                              <Input
                                {...field}
                                type='number'
                                min={1}
                                onChange={(e) =>
                                  field.onChange(Number(e.target.value) || 1)
                                }
                              />
                            </FormControl>
                            <FormMessage />
                          </FormItem>
                        )}
                      />
                    )}
                  </div>
                </>
              )}
            </form>
          </Form>

          <SheetFooter className='border-t px-4 py-3 sm:px-6 sm:py-4'>
            <Button
              type='button'
              variant='outline'
              onClick={() => onOpenChange(false)}
              disabled={submitting}
            >
              {t('Cancel')}
            </Button>
            <Button
              type='submit'
              form={FORM_ID}
              disabled={submitting || !isReady}
            >
              {t('Submit')}
            </Button>
          </SheetFooter>
        </SheetContent>
      </Sheet>

      <Dialog
        open={createdCodes !== null}
        onOpenChange={(o) => {
          if (!o) closeCreatedDialog()
        }}
      >
        <DialogContent className='sm:max-w-md'>
          <DialogHeader>
            <DialogTitle>{t('Invitation codes created')}</DialogTitle>
            <DialogDescription>
              {t('Generated {{n}} codes. Download them as a text file?', {
                n: createdCodes?.length ?? 0,
              })}
            </DialogDescription>
          </DialogHeader>
          {createdCodes && createdCodes.length > 0 && (
            <div className='bg-muted max-h-48 overflow-y-auto rounded-md p-3 font-mono text-xs'>
              {createdCodes.map((code) => (
                <div key={code}>{code}</div>
              ))}
            </div>
          )}
          <DialogFooter>
            <Button variant='outline' onClick={closeCreatedDialog}>
              {t('Close')}
            </Button>
            <Button onClick={handleDownloadCreated}>
              <Download className='mr-1.5 h-3.5 w-3.5' />
              {t('Download')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  )
}
