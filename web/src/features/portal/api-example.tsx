import { useState } from 'react'
import { ArrowUpRight, Check, Copy } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useCopyToClipboard } from '@/hooks/use-copy-to-clipboard'

const languages = ['Python', 'JavaScript', 'cURL'] as const
type Language = (typeof languages)[number]
const baseUrl = 'https://e-flowcode.cc/v1'
const model = 'claude-opus-4-7'

const examples: Record<Language, string> = {
  Python: `from openai import OpenAI

client = OpenAI(base_url="${baseUrl}")

reply = client.chat.completions.create(
    model="${model}",
    messages=[{"role": "user", "content": "Hello!"}],
)
print(reply.choices[0].message.content)`,
  JavaScript: `import OpenAI from "openai";

const client = new OpenAI({ baseURL: "${baseUrl}" });

const reply = await client.chat.completions.create({
  model: "${model}",
  messages: [{ role: "user", content: "Hello!" }],
});
console.log(reply.choices[0].message.content);`,
  cURL: `curl ${baseUrl}/chat/completions \\
  -H "Authorization: Bearer $OPENAI_API_KEY" \\
  -H "Content-Type: application/json" \\
  -d '{
    "model": "${model}",
    "messages": [
      {"role": "user", "content": "Hello!"}
    ]
  }'`,
}

// 仅高亮固定示例的字符串、关键字和函数，复制时直接取原文。
function highlight(source: string) {
  return source
    .split(/("[^"]*"|\b(?:import|from|const|new|await|curl)\b|\b\w+(?=\())/g)
    .map((part, index, parts) => {
      if (index % 2 === 0) return part
      const kind = part.startsWith('"')
        ? 'str'
        : parts[index + 1]?.startsWith('(')
          ? 'fn'
          : 'key'
      return (
        <span key={index} className={`cw-${kind}`}>
          {part}
        </span>
      )
    })
}

export function ApiExample() {
  const { t } = useTranslation()
  const [language, setLanguage] = useState<Language>('Python')
  const { copiedText, copyToClipboard } = useCopyToClipboard()
  const source = examples[language]
  const copied = copiedText === source
  return (
    <div className='codewin'>
      <div className='codewin-head'>
        <div className='cw-tabs' role='group' aria-label={t('API examples')}>
          {languages.map((item) => (
            <button
              type='button'
              key={item}
              aria-pressed={language === item}
              onClick={() => setLanguage(item)}
            >
              {item}
            </button>
          ))}
        </div>
        <button
          className='cw-copy'
          type='button'
          onClick={() => void copyToClipboard(source)}
          aria-label={copied ? t('Copied') : t('Copy code')}
          title={t('Copy code')}
        >
          {copied ? <Check size={16} /> : <Copy size={16} />}
          <span>{copied ? t('Copied') : t('Copy')}</span>
        </button>
      </div>
      <pre className='codewin-body'>
        <code>{highlight(source)}</code>
      </pre>
      <div className='codewin-foot'>
        <span>{t('Set OPENAI_API_KEY before running.')}</span>
        <a
          href='https://e-flowcode.cc/docs/'
          target='_blank'
          rel='noopener noreferrer'
        >
          {t('Docs')}
          <ArrowUpRight size={15} />
        </a>
      </div>
    </div>
  )
}
