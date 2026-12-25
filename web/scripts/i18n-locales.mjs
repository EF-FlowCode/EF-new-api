// eflow: 语言文件读写（文件系统部分）。纯函数在 src/i18n/locale-tools.ts，测试和脚本共用。
// 这些脚本只在 Docker 里用 bun 运行（scripts/docker-check.sh i18n-add / i18n-sort / i18n-sync），
// 不要在宿主机跑。
import fs from 'node:fs'
import path from 'node:path'
import { LOCALE_CODES, serializeLocale, stripBom } from '../src/i18n/locale-tools.ts'

export * from '../src/i18n/locale-tools.ts'

export function localesDir(webRoot = process.cwd()) {
  return path.resolve(webRoot, 'src/i18n/locales')
}

export function readLocale(locale, dir = localesDir()) {
  const file = path.join(dir, `${locale}.json`)
  const raw = fs.readFileSync(file, 'utf8')
  const json = JSON.parse(stripBom(raw))
  const translation = json?.translation
  if (!translation || typeof translation !== 'object' || Array.isArray(translation)) {
    throw new Error(`${file}: missing "translation" object`)
  }
  const extraTop = Object.keys(json).filter((k) => k !== 'translation')
  if (extraTop.length) throw new Error(`${file}: unexpected top-level keys ${extraTop.join(', ')}`)
  return { file, raw, translation }
}

export function readAllLocales(dir = localesDir()) {
  const out = {}
  for (const l of LOCALE_CODES) out[l] = readLocale(l, dir)
  return out
}

/** 先全部写到临时文件再逐个改名，避免中途失败留下只改了一半的语言文件。 */
export function writeLocales(byLocale, dir = localesDir()) {
  const tmp = []
  for (const [locale, translation] of Object.entries(byLocale)) {
    const file = path.join(dir, `${locale}.json`)
    fs.writeFileSync(`${file}.tmp`, serializeLocale(translation), 'utf8')
    tmp.push(file)
  }
  for (const file of tmp) fs.renameSync(`${file}.tmp`, file)
}
