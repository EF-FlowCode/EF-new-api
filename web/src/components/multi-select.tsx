import * as React from 'react'
import { Command as CommandPrimitive } from 'cmdk'
import { ArrowRightLeft, Check, Plus, X } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { copyToClipboard } from '@/lib/copy-to-clipboard'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Command, CommandItem } from '@/components/ui/command'

export type Option = {
  label: string
  value: string
  /**
   * Secondary text shown beside the option in the dropdown. Chips for hinted
   * values also carry a marker icon whose tooltip repeats the hint.
   */
  hint?: string
  /**
   * Leading icon rendered before the label in the dropdown and on the chip.
   * Decorative only: it never changes the accessible name.
   */
  icon?: React.ReactNode
}

interface MultiSelectProps {
  options: Option[]
  selected: string[]
  onChange: (values: string[]) => void
  placeholder?: string
  className?: string
  /**
   * Lets the user add values that are not in `options`: type and press Enter
   * or a comma, or paste a comma / newline separated list to add several.
   */
  allowCreate?: boolean
  /**
   * Label of the "create" item. Supports the `{{value}}` placeholder, which is
   * replaced with the typed text. Defaults to `Add "{{value}}"`.
   */
  createLabel?: string
  /** Text shown when the search matches nothing. */
  emptyText?: string
  /** Disables the whole control. */
  disabled?: boolean
  /**
   * Caps the rendered chips while keeping every value selected. Hidden values
   * stay searchable and removable from the dropdown.
   */
  maxVisibleChips?: number
  /** Clicking a chip label copies its value; the remove button is unchanged. */
  copyChipOnClick?: boolean
}

const SEPARATOR_REGEX = /[,，\n]/
const CREATE_ITEM_PREFIX = '\u0000create:'

function splitDraft(value: string): { completed: string[]; draft: string } {
  if (!SEPARATOR_REGEX.test(value)) {
    return { completed: [], draft: value }
  }
  const parts = value.split(SEPARATOR_REGEX)
  const draft = parts.at(-1) ?? ''
  const completed = parts
    .slice(0, -1)
    .map((part) => part.trim())
    .filter(Boolean)
  return { completed, draft }
}

/**
 * Chips style multi-select (cmdk). The dropdown lists every option, selected
 * ones carry a check mark and clicking toggles them. Backspace on an empty
 * input removes the last value; Escape closes the dropdown.
 */
export function MultiSelect(props: MultiSelectProps) {
  const { t } = useTranslation()
  const placeholder = props.placeholder ?? t('Select items...')
  const inputRef = React.useRef<HTMLInputElement>(null)
  const [open, setOpen] = React.useState(false)
  const [inputValue, setInputValue] = React.useState('')
  const [expanded, setExpanded] = React.useState(false)
  const { selected, onChange, options, disabled } = props

  const selectedSet = React.useMemo(() => new Set(selected), [selected])
  const optionMap = React.useMemo(() => {
    const map = new Map<string, Option>()
    for (const option of options) map.set(option.value, option)
    return map
  }, [options])

  const trimmedInput = inputValue.trim()
  const canCreate =
    props.allowCreate === true &&
    trimmedInput.length > 0 &&
    !selectedSet.has(trimmedInput) &&
    !options.some(
      (option) => option.value === trimmedInput || option.label === trimmedInput
    )

  // Every option plus selected values that are not options (custom ones).
  const items = React.useMemo(() => {
    const values = options.map((option) => option.value)
    const known = new Set(values)
    for (const value of selected) {
      if (!known.has(value)) values.push(value)
    }
    const keyword = trimmedInput.toLowerCase()
    if (!keyword) return values
    return values.filter((value) => {
      const label = optionMap.get(value)?.label ?? value
      return (
        value.toLowerCase().includes(keyword) ||
        label.toLowerCase().includes(keyword)
      )
    })
  }, [options, selected, optionMap, trimmedInput])

  const addValues = (values: string[]) => {
    const seen = new Set(selected)
    const next: string[] = []
    for (const raw of values) {
      const value = raw.trim()
      if (!value || seen.has(value)) continue
      seen.add(value)
      next.push(value)
    }
    if (next.length > 0) onChange([...selected, ...next])
  }

  const toggleValue = (value: string) => {
    if (selectedSet.has(value)) {
      onChange(selected.filter((item) => item !== value))
    } else {
      onChange([...selected, value])
      setInputValue('')
    }
  }

  const handleInputValueChange = (value: string) => {
    if (props.allowCreate) {
      const parsed = splitDraft(value)
      if (parsed.completed.length > 0) {
        addValues(parsed.completed)
        setInputValue(parsed.draft)
        return
      }
    }
    setInputValue(value)
  }

  const handlePaste = (event: React.ClipboardEvent<HTMLInputElement>) => {
    if (!props.allowCreate || disabled) return
    const pasted = event.clipboardData.getData('text/plain')
    if (!SEPARATOR_REGEX.test(pasted)) return

    event.preventDefault()
    const input = event.currentTarget
    const value =
      input.value.slice(0, input.selectionStart ?? input.value.length) +
      pasted +
      input.value.slice(input.selectionEnd ?? input.value.length)
    // A pasted batch is complete, including its last value. Read it before the
    // single-line input strips the newlines.
    addValues(value.split(SEPARATOR_REGEX))
    setInputValue('')
  }

  const handleKeyDown = (event: React.KeyboardEvent<HTMLDivElement>) => {
    if (disabled) return
    const input = inputRef.current
    if (!input) return
    if (
      (event.key === 'Backspace' || event.key === 'Delete') &&
      input.value === '' &&
      selected.length > 0
    ) {
      onChange(selected.slice(0, -1))
    }
    if (event.key === 'Escape') {
      input.blur()
    }
  }

  const handleCopyChip = async (
    event: React.MouseEvent<HTMLButtonElement>,
    value: string,
    label: string
  ) => {
    event.preventDefault()
    event.stopPropagation()
    if (await copyToClipboard(value)) {
      toast.success(t('Copied: {{model}}', { model: label }))
    } else {
      toast.error(t('Failed to copy'))
    }
  }

  const limit =
    typeof props.maxVisibleChips === 'number' && !expanded
      ? props.maxVisibleChips
      : undefined
  const visibleValues =
    limit === undefined ? selected : selected.slice(0, Math.max(0, limit))
  const hiddenCount = selected.length - visibleValues.length
  const canCollapse =
    expanded &&
    typeof props.maxVisibleChips === 'number' &&
    selected.length > props.maxVisibleChips
  const showDropdown = open && !disabled && (items.length > 0 || canCreate)
  const showEmpty = open && !disabled && items.length === 0 && !canCreate

  const chipToggleClass =
    'bg-muted text-muted-foreground hover:bg-muted/80 hover:text-foreground inline-flex h-[22px] cursor-pointer items-center rounded-md px-1.5 text-xs font-medium whitespace-nowrap transition-colors'

  return (
    <Command
      shouldFilter={false}
      // cmdk names its input through this (visually hidden) label.
      label={placeholder}
      onKeyDown={handleKeyDown}
      className={cn('overflow-visible bg-transparent', props.className)}
    >
      <div
        className={cn(
          'group border-input ring-offset-background focus-within:ring-ring rounded-md border px-3 py-2 text-sm focus-within:ring-2 focus-within:ring-offset-2',
          disabled && 'cursor-not-allowed opacity-50'
        )}
        onClick={(event) => {
          if (event.target === event.currentTarget) inputRef.current?.focus()
        }}
      >
        <div className='flex flex-wrap gap-1'>
          {visibleValues.map((value) => {
            const option = optionMap.get(value)
            const label = option?.label ?? value
            return (
              <Badge
                key={value}
                variant='secondary'
                className='max-w-full gap-1'
              >
                {option?.icon && (
                  <span aria-hidden='true' className='inline-flex shrink-0'>
                    {option.icon}
                  </span>
                )}
                {props.copyChipOnClick ? (
                  <button
                    type='button'
                    title={t('Click to copy')}
                    className='max-w-[16rem] cursor-pointer truncate rounded-sm hover:underline'
                    onMouseDown={(event) => event.stopPropagation()}
                    onClick={(event) =>
                      void handleCopyChip(event, value, label)
                    }
                  >
                    {label}
                  </button>
                ) : (
                  <span className='max-w-[16rem] truncate'>{label}</span>
                )}
                {option?.hint && (
                  <span
                    title={option.hint}
                    aria-hidden='true'
                    className='text-muted-foreground inline-flex shrink-0'
                  >
                    <ArrowRightLeft className='size-3' />
                  </span>
                )}
                <Button
                  type='button'
                  variant='ghost'
                  size='icon-sm'
                  aria-label={t('Remove')}
                  disabled={disabled}
                  className='size-auto rounded-full p-0'
                  onKeyDown={(event) => {
                    if (event.key === 'Enter') {
                      onChange(selected.filter((item) => item !== value))
                    }
                  }}
                  onMouseDown={(event) => {
                    event.preventDefault()
                    event.stopPropagation()
                  }}
                  onClick={() =>
                    onChange(selected.filter((item) => item !== value))
                  }
                >
                  <X
                    className='text-muted-foreground hover:text-foreground h-3 w-3'
                    aria-hidden='true'
                  />
                </Button>
              </Badge>
            )
          })}
          {hiddenCount > 0 && (
            <button
              type='button'
              title={t('Show All')}
              className={chipToggleClass}
              onClick={() => setExpanded(true)}
            >
              {t('+{{count}} more', { count: hiddenCount })}
            </button>
          )}
          {canCollapse && (
            <button
              type='button'
              title={t('Collapse')}
              className={chipToggleClass}
              onClick={() => setExpanded(false)}
            >
              {t('Collapse')}
            </button>
          )}
          <CommandPrimitive.Input
            ref={inputRef}
            value={inputValue}
            disabled={disabled}
            onValueChange={handleInputValueChange}
            onPaste={handlePaste}
            onBlur={() => setOpen(false)}
            onFocus={() => setOpen(true)}
            placeholder={selected.length === 0 ? placeholder : ''}
            className='placeholder:text-muted-foreground min-w-[8rem] flex-1 bg-transparent outline-none disabled:cursor-not-allowed'
          />
        </div>
      </div>
      <div className='relative'>
        {showDropdown && (
          <CommandPrimitive.List className='bg-popover text-popover-foreground animate-in absolute top-0 z-10 max-h-60 w-full overflow-auto rounded-md border p-1 shadow-md outline-none'>
            {items.map((value) => {
              const option = optionMap.get(value)
              const checked = selectedSet.has(value)
              return (
                <CommandItem
                  key={value}
                  value={value}
                  data-checked={checked ? 'true' : undefined}
                  aria-description={option?.hint}
                  onMouseDown={(event) => event.preventDefault()}
                  onSelect={() => toggleValue(value)}
                  className='cursor-pointer'
                >
                  <Check
                    aria-hidden='true'
                    className={cn(
                      'size-4 shrink-0',
                      checked ? 'opacity-100' : 'opacity-0'
                    )}
                  />
                  {option?.icon && (
                    <span aria-hidden='true' className='inline-flex shrink-0'>
                      {option.icon}
                    </span>
                  )}
                  <span className='truncate'>{option?.label ?? value}</span>
                  {option?.hint && (
                    <span
                      aria-hidden='true'
                      className='text-muted-foreground ml-auto max-w-40 shrink-0 truncate text-xs'
                    >
                      {option.hint}
                    </span>
                  )}
                </CommandItem>
              )
            })}
            {canCreate && (
              <CommandItem
                value={`${CREATE_ITEM_PREFIX}${trimmedInput}`}
                onMouseDown={(event) => event.preventDefault()}
                onSelect={() => {
                  addValues([trimmedInput])
                  setInputValue('')
                }}
                className='text-foreground cursor-pointer'
              >
                <Plus
                  aria-hidden='true'
                  className='text-muted-foreground size-4 shrink-0'
                />
                <span className='truncate'>
                  {props.createLabel
                    ? t(props.createLabel, { value: trimmedInput })
                    : t('Add "{{value}}"', { value: trimmedInput })}
                </span>
              </CommandItem>
            )}
          </CommandPrimitive.List>
        )}
        {showEmpty && trimmedInput && (
          <div className='bg-popover text-muted-foreground absolute top-0 z-10 w-full rounded-md border px-3 py-4 text-center text-sm shadow-md'>
            {props.emptyText ?? t('No matching items')}
          </div>
        )}
      </div>
    </Command>
  )
}
