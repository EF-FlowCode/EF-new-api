// Run inside the project's Docker source volume. --write refreshes the file.
import fs from 'node:fs/promises'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const web = fileURLToPath(new URL('../', import.meta.url))
const directory = path.join(web, 'node_modules/@lobehub/icons/es')
const output = path.resolve(web, '../internal/modelcatalog/icon-manifest.txt')
const variants = new Set(['Avatar', 'Brand', 'BrandColor', 'BrandMono', 'Color', 'Combine', 'Inner', 'Mono', 'Morden', 'Simple', 'Text', 'TextCn', 'TextColor'])
const icons = []
for (const entry of await fs.readdir(directory, { withFileTypes: true })) {
  if (!entry.isDirectory()) continue
  let files
  try { files = await fs.readdir(path.join(directory, entry.name, 'components')) }
  catch (error) { if (error.code === 'ENOENT') continue; throw error }
  for (const file of files) {
    if (file.endsWith('.js') && variants.has(file.slice(0, -3))) icons.push(`${entry.name}.${file.slice(0, -3)}`)
  }
}
const manifest = icons.sort().join('\n') + '\n'
if (process.argv.includes('--write')) {
  await fs.writeFile(output, manifest)
  console.log(`Wrote ${icons.length} icon variants`)
} else {
  const saved = (await fs.readFile(output, 'utf8')).replaceAll('\r\n', '\n')
  if (saved !== manifest) throw new Error('Catalog icon manifest differs from installed icons; run with --write in Docker and copy the updated manifest back')
  console.log(`PASS: ${icons.length} catalog icon variants match installed icons`)
}
