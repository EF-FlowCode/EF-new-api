import { useFormContext, useWatch } from 'react-hook-form'
import { Code, Link2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import {
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { CHANNEL_TYPE_WARNINGS } from '../../../constants'
import type { ChannelFormValues } from '../../../lib'
import { SectionCard } from './section-card'

type ApiAccessSectionProps = {
  baseUrlPlaceholder: string
  isBatchMode: boolean
  doubaoApiEditUnlocked: boolean
  onApiConfigSecretClick: () => void
  /** Shows the routing tab, where Advanced Custom routes are edited. */
  onOpenAdvancedCustom: () => void
}

export function ApiAccessSection({
  baseUrlPlaceholder,
  isBatchMode,
  doubaoApiEditUnlocked,
  onApiConfigSecretClick,
  onOpenAdvancedCustom,
}: ApiAccessSectionProps) {
  const { t } = useTranslation()
  const form = useFormContext<ChannelFormValues>()
  const currentType = useWatch({ control: form.control, name: 'type' })
  const vertexKeyType = useWatch({
    control: form.control,
    name: 'vertex_key_type',
  })

  return (
    <SectionCard title={t('API Access')} icon={<Link2 className='h-4 w-4' />}>
      {CHANNEL_TYPE_WARNINGS[currentType] && (
        <Alert>
          <AlertDescription>
            {t(CHANNEL_TYPE_WARNINGS[currentType])}
          </AlertDescription>
        </Alert>
      )}

      {/* Azure (type 3) */}
      {currentType === 3 && (
        <>
          <FormField
            control={form.control}
            name='base_url'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('AZURE_OPENAI_ENDPOINT *')}</FormLabel>
                <FormControl>
                  <Input
                    placeholder={t(
                      'e.g., https://docs-test-001.openai.azure.com'
                    )}
                    {...field}
                  />
                </FormControl>
                <FormDescription>
                  {t('Your Azure OpenAI endpoint URL')}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
          <FormField
            control={form.control}
            name='other'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Default API Version *')}</FormLabel>
                <FormControl>
                  <Input
                    placeholder={t('e.g., 2025-04-01-preview')}
                    {...field}
                  />
                </FormControl>
                <FormDescription>
                  {t('Default API version for this channel')}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
          <FormField
            control={form.control}
            name='azure_responses_version'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Responses API Version')}</FormLabel>
                <FormControl>
                  <Input placeholder={t('e.g., preview')} {...field} />
                </FormControl>
                <FormDescription>
                  {t(
                    'Default Responses API version, if empty, will use the API version above'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
        </>
      )}

      {/* Custom (type 8) */}
      {currentType === 8 && (
        <div className='space-y-4'>
          <FormField
            control={form.control}
            name='base_url'
            render={({ field }) => (
              <FormItem>
                <FormLabel>
                  {t('Full Base URL (supports')} {'{'}
                  {t('model')}
                  {'}'} {t('variable) *')}
                </FormLabel>
                <FormControl>
                  <Input
                    placeholder={t(
                      'e.g., https://api.openai.com/v1/chat/completions'
                    )}
                    {...field}
                  />
                </FormControl>
                <FormDescription>
                  {t('Enter the complete URL, supports')} {'{'}
                  {t('model')}
                  {'}'} {t('variable')}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
          <div className='flex items-center justify-between gap-3'>
            <div className='space-y-1'>
              <p className='text-sm font-medium'>
                {t('Advanced Custom Routes')}
              </p>
              <p className='text-muted-foreground text-sm'>
                {t(
                  'Route rules and management endpoints of this Custom channel are edited in its channel routing on the Routing & Mapping tab.'
                )}
              </p>
            </div>
            <Button
              type='button'
              variant='outline'
              size='sm'
              onClick={onOpenAdvancedCustom}
            >
              <Code className='mr-1.5 size-4' aria-hidden='true' />
              {t('Edit routes')}
            </Button>
          </div>
        </div>
      )}

      {/* Xunfei/Spark (type 18) */}
      {currentType === 18 && (
        <FormField
          control={form.control}
          name='other'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Model Version *')}</FormLabel>
              <FormControl>
                <Input placeholder={t('e.g., v2.1')} {...field} />
              </FormControl>
              <FormDescription>
                {t(
                  'Spark model version, e.g., v2.1 (version number in API URL)'
                )}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />
      )}

      {/* OpenRouter (type 20) */}
      {currentType === 20 && (
        <FormField
          control={form.control}
          name='is_enterprise_account'
          render={({ field }) => (
            <FormItem className='flex items-center justify-between'>
              <div className='space-y-0.5'>
                <FormLabel>{t('Enterprise Account')}</FormLabel>
                <FormDescription>
                  {t(
                    'Enable if this is an OpenRouter enterprise account with special response format'
                  )}
                </FormDescription>
              </div>
              <FormControl>
                <Switch
                  checked={field.value}
                  onCheckedChange={field.onChange}
                />
              </FormControl>
            </FormItem>
          )}
        />
      )}

      {/* AWS (type 33) */}
      {currentType === 33 && (
        <FormField
          control={form.control}
          name='aws_key_type'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('AWS Key Format')}</FormLabel>
              <Select onValueChange={field.onChange} value={field.value}>
                <FormControl>
                  <SelectTrigger>
                    <SelectValue placeholder={t('Select key format')} />
                  </SelectTrigger>
                </FormControl>
                <SelectContent>
                  <SelectItem value='ak_sk'>
                    {t('AccessKey / SecretAccessKey')}
                  </SelectItem>
                  <SelectItem value='api_key'>{t('API Key')}</SelectItem>
                </SelectContent>
              </Select>
              <FormDescription>
                {field.value === 'api_key'
                  ? t('API Key mode: use APIKey|Region')
                  : t('AK/SK mode: use AccessKey|SecretAccessKey|Region')}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />
      )}
      {currentType === 33 && (
        <FormField
          control={form.control}
          name='aws_api_type'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('AWS API')}</FormLabel>
              <Select
                onValueChange={field.onChange}
                value={field.value ?? 'invoke_model'}
              >
                <FormControl>
                  <SelectTrigger>
                    <SelectValue />
                  </SelectTrigger>
                </FormControl>
                <SelectContent>
                  <SelectItem value='invoke_model'>
                    {t('InvokeModel (legacy)')}
                  </SelectItem>
                  <SelectItem value='mantle'>
                    {t('Mantle (Messages API)')}
                  </SelectItem>
                </SelectContent>
              </Select>
              <FormDescription>
                {t(
                  'Use Mantle for supported Claude models and automatic prompt caching. Keep InvokeModel for older models and Amazon Nova.'
                )}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />
      )}

      {/* AI Proxy Library (type 21) */}
      {currentType === 21 && (
        <FormField
          control={form.control}
          name='other'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Knowledge Base ID *')}</FormLabel>
              <FormControl>
                <Input placeholder={t('e.g., 123456')} {...field} />
              </FormControl>
              <FormDescription>
                {t('Enter the knowledge base ID')}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />
      )}

      {/* FastGPT (type 22) */}
      {currentType === 22 && (
        <FormField
          control={form.control}
          name='base_url'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Private Deployment URL')}</FormLabel>
              <FormControl>
                <Input placeholder={baseUrlPlaceholder} {...field} />
              </FormControl>
              <FormDescription>
                {t(
                  'For private deployments, format: https://fastgpt.run/api/openapi'
                )}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />
      )}

      {/* SunoAPI (type 36) */}
      {currentType === 36 && (
        <FormField
          control={form.control}
          name='base_url'
          render={({ field }) => (
            <FormItem>
              <FormLabel>
                {t('API Base URL (Important: Not Chat API) *')}
              </FormLabel>
              <FormControl>
                <Input
                  placeholder={t(
                    'e.g., https://api.example.com (path before /suno)'
                  )}
                  {...field}
                />
              </FormControl>
              <FormDescription>
                {t('Enter the path before /suno, usually just the domain')}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />
      )}

      {/* Cloudflare Workers AI (type 39) */}
      {currentType === 39 && (
        <FormField
          control={form.control}
          name='other'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Account ID *')}</FormLabel>
              <FormControl>
                <Input
                  placeholder={t('e.g., d6b5da8hk1awo8nap34ube6gh')}
                  {...field}
                />
              </FormControl>
              <FormDescription>
                {t('Your Cloudflare Account ID')}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />
      )}

      {/* SiliconFlow (type 40) */}
      {currentType === 40 && (
        <Alert>
          <AlertDescription>
            {t('Referral link:')}{' '}
            <a
              href='https://cloud.siliconflow.cn/i/hij0YNTZ'
              target='_blank'
              rel='noopener noreferrer'
              className='text-primary underline'
            >
              {t('https://cloud.siliconflow.cn/i/hij0YNTZ')}
            </a>
          </AlertDescription>
        </Alert>
      )}

      {/* Vertex AI (type 41) */}
      {currentType === 41 && (
        <>
          <FormField
            control={form.control}
            name='vertex_key_type'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Vertex AI Key Format')}</FormLabel>
                <Select onValueChange={field.onChange} value={field.value}>
                  <FormControl>
                    <SelectTrigger>
                      <SelectValue />
                    </SelectTrigger>
                  </FormControl>
                  <SelectContent>
                    <SelectItem value='json'>{t('JSON')}</SelectItem>
                    <SelectItem value='api_key'>{t('API Key')}</SelectItem>
                  </SelectContent>
                </Select>
                <FormDescription>
                  {field.value === 'json'
                    ? t('JSON format supports service account JSON files')
                    : t('API Key mode (does not support batch creation)')}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
          <FormField
            control={form.control}
            name='vertex_api_version'
            render={({ field }) => (
              <FormItem className='flex items-center justify-between rounded-lg border px-4 py-3'>
                <div className='space-y-0.5'>
                  <FormLabel>{t('Use Vertex AI v1beta1 endpoint')}</FormLabel>
                  <FormDescription className='text-xs'>
                    {t(
                      'Switches Gemini and Imagen requests on this Vertex channel from v1 to v1beta1. Some features require v1beta1; check the Vertex AI documentation.'
                    )}
                  </FormDescription>
                </div>
                <FormControl>
                  <Switch
                    checked={field.value === 'v1beta1'}
                    onCheckedChange={(checked) =>
                      field.onChange(checked ? 'v1beta1' : 'v1')
                    }
                  />
                </FormControl>
              </FormItem>
            )}
          />
          {vertexKeyType === 'api_key' && (
            <FormField
              control={form.control}
              name='vertex_project_id'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Vertex AI Project ID')}</FormLabel>
                  <FormControl>
                    <Input placeholder={t('e.g., my-project-123')} {...field} />
                  </FormControl>
                  <FormDescription>
                    {t(
                      'Optional. Without it, Google picks the region; with it, requests go to the deployment region below.'
                    )}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
          )}
          {vertexKeyType === 'json' && (
            <FormItem>
              <FormLabel>{t('Service account JSON file(s)')}</FormLabel>
              <FormControl>
                <Input
                  type='file'
                  accept='.json,application/json'
                  multiple={isBatchMode}
                  onChange={async (e) => {
                    const fileList = e.target.files
                    const files = fileList ? Array.from(fileList) : []
                    // allow re-selecting the same file
                    e.target.value = ''

                    if (files.length === 0) {
                      toast.info(t('Please upload key file(s)'))
                      return
                    }

                    const keys: unknown[] = []
                    for (const file of files) {
                      try {
                        const txt = await file.text()
                        keys.push(JSON.parse(txt))
                      } catch {
                        toast.error(
                          t('Failed to parse JSON file: {{name}}', {
                            name: file.name,
                          })
                        )
                        return
                      }
                    }

                    if (keys.length === 0) {
                      toast.info(t('Please upload key file(s)'))
                      return
                    }

                    const keyValue = isBatchMode
                      ? JSON.stringify(keys)
                      : JSON.stringify(keys[0])

                    form.setValue('key', keyValue, {
                      shouldDirty: true,
                      shouldValidate: true,
                    })

                    toast.success(
                      t('Parsed {{count}} service account file(s)', {
                        count: keys.length,
                      })
                    )
                  }}
                />
              </FormControl>
              <FormDescription>
                {isBatchMode
                  ? t('Upload multiple JSON files in batch modes')
                  : t('Upload a single service account JSON file')}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
          <FormField
            control={form.control}
            name='other'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Deployment Region *')}</FormLabel>
                <FormControl>
                  <Textarea
                    placeholder={t(
                      'e.g., us-central1 or JSON format for model-specific regions'
                    )}
                    rows={3}
                    {...field}
                  />
                </FormControl>
                <FormDescription>
                  {t('Enter deployment region or JSON mapping:')} {'{'}
                  {t(
                    '"default": "us-central1", "claude-3-5-sonnet-20240620": "europe-west1"'
                  )}
                  {'}'}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
        </>
      )}

      {/* VolcEngine (type 45) */}
      {currentType === 45 && !doubaoApiEditUnlocked && (
        <FormField
          control={form.control}
          name='base_url'
          render={({ field }) => (
            <FormItem>
              <FormLabel
                className='cursor-pointer select-none'
                onClick={onApiConfigSecretClick}
              >
                {t('API Base URL *')}
              </FormLabel>
              <Select
                onValueChange={field.onChange}
                value={field.value || 'https://ark.cn-beijing.volces.com'}
              >
                <FormControl>
                  <SelectTrigger>
                    <SelectValue />
                  </SelectTrigger>
                </FormControl>
                <SelectContent>
                  <SelectItem value='https://ark.cn-beijing.volces.com'>
                    {t('https://ark.cn-beijing.volces.com')}
                  </SelectItem>
                  <SelectItem value='https://ark.ap-southeast.bytepluses.com'>
                    {t('https://ark.ap-southeast.bytepluses.com')}
                  </SelectItem>
                  <SelectItem value='doubao-coding-plan'>
                    {t('Doubao Coding Plan')}
                  </SelectItem>
                </SelectContent>
              </Select>
              <FormDescription>
                {t('Select the API endpoint region')}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />
      )}

      {/* VolcEngine (type 45) - Custom API URL (unlocked) */}
      {currentType === 45 && doubaoApiEditUnlocked && (
        <FormField
          control={form.control}
          name='base_url'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('API Base URL *')}</FormLabel>
              <FormControl>
                <Input placeholder={baseUrlPlaceholder} {...field} />
              </FormControl>
              <FormDescription>
                {t('Enter custom API endpoint URL')}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />
      )}

      {/* Coze (type 49) */}
      {currentType === 49 && (
        <FormField
          control={form.control}
          name='other'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Agent ID *')}</FormLabel>
              <FormControl>
                <Input placeholder={t('e.g., 7342866812345')} {...field} />
              </FormControl>
              <FormDescription>{t('Enter the Coze agent ID')}</FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />
      )}

      {/* General base_url for other types */}
      {![3, 8, 22, 36, 45].includes(currentType) && (
        <FormField
          control={form.control}
          name='base_url'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Base URL')}</FormLabel>
              <FormControl>
                <Input placeholder={baseUrlPlaceholder} {...field} />
              </FormControl>
              <FormDescription>
                {t(
                  'Custom API base URL. For official channels, New API has built-in addresses. Only fill this for third-party proxy sites or special endpoints. Do not add /v1 or trailing slash.'
                )}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />
      )}
    </SectionCard>
  )
}
