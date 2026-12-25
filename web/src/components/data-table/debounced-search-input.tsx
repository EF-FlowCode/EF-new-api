import { useEffect, useRef, useState } from 'react'
import { Input } from '@/components/ui/input'

type DebouncedSearchInputProps = {
  /** 当前已生效的关键字（来自网址） */
  value: string
  onCommit: (value: string) => void
  placeholder?: string
  className?: string
  delay?: number
}

/**
 * eflow: 输入即搜的搜索框：停顿后提交，回车立即提交；输入法组字期间不提交。
 * 提交时去掉首尾空格，但不改动正在输入的文字。
 */
export function DebouncedSearchInput(props: DebouncedSearchInputProps) {
  const { value, onCommit, delay = 400 } = props
  const [text, setText] = useState(value)
  const [composing, setComposing] = useState(false)
  const committed = useRef(value)
  const commitRef = useRef(onCommit)

  useEffect(() => {
    commitRef.current = onCommit
  }, [onCommit])

  // 外部改了关键字（重置、前进后退）时同步到输入框
  useEffect(() => {
    if (value === committed.current) return
    committed.current = value
    // eslint-disable-next-line react-hooks/set-state-in-effect
    setText(value)
  }, [value])

  useEffect(() => {
    const next = text.trim()
    if (composing || next === committed.current) return
    const timer = setTimeout(() => {
      committed.current = next
      commitRef.current(next)
    }, delay)
    return () => clearTimeout(timer)
  }, [text, composing, delay])

  return (
    <Input
      type='search'
      aria-label={props.placeholder}
      placeholder={props.placeholder}
      className={props.className}
      value={text}
      onChange={(event) => setText(event.target.value)}
      onCompositionStart={() => setComposing(true)}
      onCompositionEnd={() => setComposing(false)}
      onKeyDown={(event) => {
        if (event.key !== 'Enter' || event.nativeEvent.isComposing) return
        event.preventDefault()
        const next = text.trim()
        if (next === committed.current) return
        committed.current = next
        onCommit(next)
      }}
    />
  )
}
