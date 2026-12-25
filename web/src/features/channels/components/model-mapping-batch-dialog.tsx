import { useId, useMemo, useState } from 'react'
import { ArrowRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import {
  deriveModelMappingPairs,
  type ModelMappingDirection,
  type ModelMappingPair,
  type ModelMappingRule,
} from '../lib/model-mapping-rules'

// eflow: 按上游 model-mapping-batch-dialog.tsx（0cde9d94f / db536ec8b）用 Radix 重写：
// 先选“给用户起别名 / 改上游名”，再勾选模型、定命名规则，预览后合并进映射。
// 与上游不同：模型勾选用本文件的简单清单（搜索 + 全选），不依赖第 3 期的
// UpstreamModelSelection；“同步模型列表”勾选默认关（站长 2026-12-06 决定）。

/** Where the selectable names come from. */
export type ModelMappingBatchSource = 'upstream' | 'channel'

export type ModelMappingBatchResult = {
  pairs: ModelMappingPair[]
  /** Publish the request names and drop the raw upstream names from the model list. */
  syncModels: boolean
}

type ModelMappingBatchDialogProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
  upstreamModels?: string[]
  channelModels: string[]
  initialSource?: ModelMappingBatchSource
  /** Initial state of the model-list sync checkbox; off unless given. */
  defaultSyncModels?: boolean
  onApply: (result: ModelMappingBatchResult) => void
}

type RuleType = ModelMappingRule['type']

function ModelChecklist(props: {
  models: string[]
  selected: string[]
  onChange: (selected: string[]) => void
}) {
  const { t } = useTranslation()
  const id = useId()
  const [search, setSearch] = useState('')
  const keyword = search.trim().toLowerCase()
  const visible = keyword
    ? props.models.filter((model) => model.toLowerCase().includes(keyword))
    : props.models
  const selectedSet = new Set(props.selected)
  const visibleSelected = visible.filter((model) => selectedSet.has(model))
  let allState: boolean | 'indeterminate' = false
  if (visible.length > 0 && visibleSelected.length === visible.length) {
    allState = true
  } else if (visibleSelected.length > 0) {
    allState = 'indeterminate'
  }

  const toggleAll = (checked: boolean) => {
    const visibleSet = new Set(visible)
    if (checked) {
      props.onChange([
        ...props.selected,
        ...visible.filter((model) => !selectedSet.has(model)),
      ])
    } else {
      props.onChange(props.selected.filter((model) => !visibleSet.has(model)))
    }
  }

  const toggle = (model: string, checked: boolean) => {
    props.onChange(
      checked
        ? [...props.selected, model]
        : props.selected.filter((item) => item !== model)
    )
  }

  if (props.models.length === 0) {
    return (
      <p className='text-muted-foreground rounded-md border border-dashed p-4 text-center text-sm'>
        {t('No models available')}
      </p>
    )
  }

  return (
    <div className='flex min-w-0 flex-col gap-2'>
      <Input
        aria-label={t('Search models...')}
        placeholder={t('Search models...')}
        value={search}
        onChange={(event) => setSearch(event.target.value)}
      />
      <div className='flex items-center justify-between gap-2 text-xs'>
        <div className='flex items-center gap-2'>
          <Checkbox
            id={`${id}-all`}
            checked={allState}
            disabled={visible.length === 0}
            onCheckedChange={(checked) => toggleAll(checked === true)}
          />
          <Label htmlFor={`${id}-all`} className='text-xs font-normal'>
            {t('Select all')}
          </Label>
        </div>
        <span className='text-muted-foreground'>
          {t('Selected {{n}}', { n: props.selected.length })}
        </span>
      </div>
      <ul className='flex max-h-64 flex-col gap-1 overflow-y-auto rounded-md border p-2'>
        {visible.map((model, index) => (
          <li key={model} className='flex items-center gap-2'>
            <Checkbox
              id={`${id}-${index}`}
              checked={selectedSet.has(model)}
              onCheckedChange={(checked) => toggle(model, checked === true)}
            />
            <Label
              htmlFor={`${id}-${index}`}
              className='min-w-0 font-mono text-xs font-normal wrap-anywhere'
            >
              {model}
            </Label>
          </li>
        ))}
        {visible.length === 0 && (
          <li className='text-muted-foreground py-2 text-center text-xs'>
            {t('No matching items')}
          </li>
        )}
      </ul>
    </div>
  )
}

export function ModelMappingBatchDialog(props: ModelMappingBatchDialogProps) {
  const { t } = useTranslation()
  const id = useId()
  const upstreamModels = props.upstreamModels ?? []
  const hasUpstream = upstreamModels.length > 0
  const [source, setSource] = useState<ModelMappingBatchSource>(() =>
    hasUpstream ? (props.initialSource ?? 'upstream') : 'channel'
  )
  // Opening a batch action never opts models into a change on the user's behalf.
  const [selected, setSelected] = useState<string[]>([])
  const [direction, setDirection] = useState<ModelMappingDirection>(
    source === 'upstream' ? 'upstream' : 'request'
  )
  const [ruleType, setRuleType] = useState<RuleType>(
    direction === 'upstream' ? 'strip-suffix' : 'add-suffix'
  )
  const [affix, setAffix] = useState('')
  const [find, setFind] = useState('')
  const [replaceWith, setReplaceWith] = useState('')
  const [syncModels, setSyncModels] = useState(props.defaultSyncModels ?? false)
  const candidates =
    source === 'upstream' ? upstreamModels : props.channelModels
  const rule = useMemo<ModelMappingRule>(() => {
    if (ruleType === 'strip-prefix' || ruleType === 'strip-suffix') {
      return { type: ruleType, values: affix }
    }
    if (ruleType === 'add-prefix' || ruleType === 'add-suffix') {
      return { type: ruleType, value: affix }
    }
    return { type: 'replace', find, replaceWith }
  }, [ruleType, affix, find, replaceWith])
  const derivation = useMemo(
    () => deriveModelMappingPairs(selected, direction, rule),
    [selected, direction, rule]
  )
  const hasRule =
    ruleType === 'replace' ? find.length > 0 : affix.trim().length > 0
  const isPrefix = ruleType === 'add-prefix' || ruleType === 'strip-prefix'
  const isStrip = ruleType === 'strip-prefix' || ruleType === 'strip-suffix'
  const ruleOptions: Array<{ value: RuleType; label: string }> = [
    { value: 'strip-suffix', label: t('Strip suffix') },
    { value: 'strip-prefix', label: t('Strip prefix') },
    { value: 'add-suffix', label: t('Add suffix') },
    { value: 'add-prefix', label: t('Add prefix') },
    { value: 'replace', label: t('Replace text') },
  ]
  const pairCount = hasRule ? derivation.pairs.length : 0

  return (
    <Dialog open={props.open} onOpenChange={props.onOpenChange}>
      <DialogContent className='sm:max-w-4xl'>
        <DialogHeader>
          <DialogTitle>{t('Batch add mappings')}</DialogTitle>
          <DialogDescription>
            {t(
              'Users call the model on the left. The platform forwards the request to the upstream model on the right.'
            )}
          </DialogDescription>
        </DialogHeader>

        <div className='flex min-w-0 flex-col gap-5'>
          <fieldset className='flex flex-col gap-2'>
            <legend id={`${id}-task`} className='mb-2 text-sm font-medium'>
              {t('What do you want to change?')}
            </legend>
            <RadioGroup
              aria-labelledby={`${id}-task`}
              value={direction}
              className='grid gap-3 sm:grid-cols-2'
              onValueChange={(value) => {
                if (value !== 'upstream' && value !== 'request') return
                setDirection(value)
                setRuleType(
                  value === 'upstream' ? 'strip-suffix' : 'add-suffix'
                )
                setAffix('')
                setFind('')
                setReplaceWith('')
              }}
            >
              <label
                htmlFor={`${id}-aliases`}
                className='hover:bg-muted/50 flex cursor-pointer items-start gap-3 rounded-lg border p-3'
              >
                <RadioGroupItem
                  id={`${id}-aliases`}
                  value='upstream'
                  className='mt-0.5'
                  aria-labelledby={`${id}-aliases-label`}
                  aria-describedby={`${id}-aliases-hint`}
                />
                <span className='min-w-0'>
                  <span
                    id={`${id}-aliases-label`}
                    className='block text-sm font-medium'
                  >
                    {t('Create aliases for users')}
                  </span>
                  <span
                    id={`${id}-aliases-hint`}
                    className='text-muted-foreground block text-xs'
                  >
                    {t('Keep upstream names; choose what users call.')}
                  </span>
                </span>
              </label>
              <label
                htmlFor={`${id}-upstream`}
                className='hover:bg-muted/50 flex cursor-pointer items-start gap-3 rounded-lg border p-3'
              >
                <RadioGroupItem
                  id={`${id}-upstream`}
                  value='request'
                  className='mt-0.5'
                  aria-labelledby={`${id}-upstream-label`}
                  aria-describedby={`${id}-upstream-hint`}
                />
                <span className='min-w-0'>
                  <span
                    id={`${id}-upstream-label`}
                    className='block text-sm font-medium'
                  >
                    {t('Change upstream model names')}
                  </span>
                  <span
                    id={`${id}-upstream-hint`}
                    className='text-muted-foreground block text-xs'
                  >
                    {t(
                      'Keep the names users call; change what is sent upstream.'
                    )}
                  </span>
                </span>
              </label>
            </RadioGroup>
          </fieldset>

          <div className='grid min-w-0 gap-6 md:grid-cols-2'>
            <section
              aria-labelledby={`${id}-models`}
              className='flex min-w-0 flex-col gap-3'
            >
              <h3 id={`${id}-models`} className='text-sm font-semibold'>
                {direction === 'upstream'
                  ? t('1. Select upstream models')
                  : t('1. Select models users call')}
              </h3>
              {hasUpstream && (
                <Tabs
                  value={source}
                  onValueChange={(value) => {
                    if (value !== 'channel' && value !== 'upstream') return
                    setSource(value)
                    setSelected([])
                  }}
                >
                  <TabsList
                    className='grid h-auto w-full grid-cols-2'
                    aria-label={t('Select models')}
                  >
                    <TabsTrigger
                      value='upstream'
                      className='h-auto min-h-8 whitespace-normal'
                    >
                      {t('Upstream model list')} ({upstreamModels.length})
                    </TabsTrigger>
                    <TabsTrigger
                      value='channel'
                      className='h-auto min-h-8 whitespace-normal'
                    >
                      {t('Channel models')} ({props.channelModels.length})
                    </TabsTrigger>
                  </TabsList>
                </Tabs>
              )}
              <ModelChecklist
                key={source}
                models={candidates}
                selected={selected}
                onChange={setSelected}
              />
            </section>

            <section
              aria-labelledby={`${id}-naming`}
              className='flex min-w-0 flex-col gap-3'
            >
              <h3 id={`${id}-naming`} className='text-sm font-semibold'>
                {direction === 'upstream'
                  ? t('2. Set names users call')
                  : t('2. Set upstream model names')}
              </h3>
              <div className='flex flex-col gap-2'>
                <Label htmlFor={`${id}-rule`}>{t('Rule')}</Label>
                <Select
                  value={ruleType}
                  onValueChange={(value) => {
                    const option = ruleOptions.find(
                      (item) => item.value === value
                    )
                    if (option) {
                      setRuleType(option.value)
                      setAffix('')
                    }
                  }}
                >
                  <SelectTrigger id={`${id}-rule`} className='w-full'>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {ruleOptions.map((option) => (
                      <SelectItem key={option.value} value={option.value}>
                        {option.label}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
              {ruleType === 'replace' ? (
                <div className='grid gap-3 sm:grid-cols-2'>
                  <div className='flex flex-col gap-2'>
                    <Label htmlFor={`${id}-find`}>{t('Find')}</Label>
                    <Input
                      id={`${id}-find`}
                      placeholder='.'
                      value={find}
                      onChange={(event) => setFind(event.target.value)}
                    />
                  </div>
                  <div className='flex flex-col gap-2'>
                    <Label htmlFor={`${id}-replacement`}>
                      {t('Replace with')}
                    </Label>
                    <Input
                      id={`${id}-replacement`}
                      placeholder='-'
                      value={replaceWith}
                      onChange={(event) => setReplaceWith(event.target.value)}
                    />
                  </div>
                </div>
              ) : (
                <div className='flex flex-col gap-2'>
                  <Label htmlFor={`${id}-affix`}>
                    {isPrefix ? t('Prefix') : t('Suffix')}
                  </Label>
                  <Input
                    id={`${id}-affix`}
                    placeholder={isPrefix ? 'openai/' : '-all'}
                    value={affix}
                    onChange={(event) => setAffix(event.target.value)}
                  />
                  {isStrip && (
                    <p className='text-muted-foreground text-xs'>
                      {t('Separate several values with commas')}
                    </p>
                  )}
                </div>
              )}

              <section
                aria-labelledby={`${id}-preview`}
                className='mt-2 flex min-w-0 flex-col gap-3 rounded-lg border p-3'
              >
                <h3 id={`${id}-preview`} className='text-sm font-semibold'>
                  {t('3. Review mappings')}
                </h3>
                <div className='text-muted-foreground grid grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] gap-2 text-xs'>
                  <span>{t('Users call')}</span>
                  <span aria-hidden='true'>→</span>
                  <span>{t('Upstream receives')}</span>
                </div>
                {derivation.pairs.length > 0 && hasRule && (
                  <ul
                    aria-label={t('Preview')}
                    className='flex max-h-56 flex-col gap-2 overflow-y-auto font-mono text-xs'
                  >
                    {derivation.pairs.map((pair) => (
                      <li
                        key={pair.from}
                        className='grid grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] items-start gap-2'
                      >
                        <span className='min-w-0 wrap-anywhere'>
                          {pair.from}
                        </span>
                        <ArrowRight
                          className='size-3.5 shrink-0'
                          aria-hidden='true'
                        />
                        <span className='min-w-0 wrap-anywhere'>{pair.to}</span>
                      </li>
                    ))}
                  </ul>
                )}
                {(!hasRule || selected.length === 0) && (
                  <p className='text-muted-foreground text-sm'>
                    {selected.length === 0
                      ? t('Select at least one model to preview mappings.')
                      : t('Enter a rule to preview mappings.')}
                  </p>
                )}
                {selected.length === 0 && (
                  <p className='text-muted-foreground text-xs'>
                    {t(
                      'Example: users call gpt-4o; upstream receives gpt-4o-all.'
                    )}
                  </p>
                )}
                {hasRule && derivation.unchanged.length > 0 && (
                  <p className='text-muted-foreground text-xs'>
                    {t(
                      '{{count}} model(s) unchanged by the rule were skipped',
                      { count: derivation.unchanged.length }
                    )}
                  </p>
                )}
                {hasRule && derivation.conflicts.length > 0 && (
                  <p className='text-xs text-amber-600 dark:text-amber-400'>
                    {t(
                      '{{count}} model(s) skipped because another model derives the same request name',
                      { count: derivation.conflicts.length }
                    )}
                  </p>
                )}
              </section>

              {direction === 'upstream' && (
                <div className='flex items-start gap-3'>
                  <Checkbox
                    id={`${id}-sync`}
                    className='mt-0.5'
                    checked={syncModels}
                    onCheckedChange={(checked) =>
                      setSyncModels(checked === true)
                    }
                  />
                  <Label
                    htmlFor={`${id}-sync`}
                    className='leading-5 font-normal'
                  >
                    {t(
                      'Publish the request names and remove the raw upstream names from the model list'
                    )}
                  </Label>
                </div>
              )}
            </section>
          </div>
        </div>

        <DialogFooter>
          <Button
            type='button'
            variant='outline'
            onClick={() => props.onOpenChange(false)}
          >
            {t('Cancel')}
          </Button>
          <Button
            type='button'
            disabled={pairCount === 0}
            onClick={() => {
              props.onApply({
                pairs: derivation.pairs,
                syncModels: direction === 'upstream' && syncModels,
              })
              props.onOpenChange(false)
            }}
          >
            {t('Add {{count}} mapping(s)', { count: pairCount })}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
