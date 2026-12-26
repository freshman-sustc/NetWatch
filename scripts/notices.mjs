// Collect licenses for the actual target's linked modules and bundled UI.
import { execFileSync } from 'node:child_process'
import { readFileSync, readdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'

const [, , tags, destination] = process.argv
const go = (...args) => execFileSync('go', args, { encoding: 'utf8' }).trim()
const notices = ['NetWatch - third-party notices', '']
function add(name, dir) {
  const files = readdirSync(dir, { withFileTypes: true })
    .filter((entry) => entry.isFile() && /^(LICENSE|COPYING|NOTICE)([-.].+)?$/i.test(entry.name))
    .map((entry) => entry.name)
    .sort()
  if (!files.length) throw new Error('Missing license for ' + name)
  for (const file of files) {
    notices.push('=== ' + name + ' - ' + file + ' ===', readFileSync(join(dir, file), 'utf8'), '')
  }
}

add('Go', go('env', 'GOROOT'))
const format = '{{with .Module}}{{if not .Main}}{{.Path}}|{{.Version}}|{{.Dir}}{{end}}{{end}}'
const list = go('list', '-tags', tags, '-deps', '-f', format, '.')
for (const entry of [...new Set(list.split(/\r?\n/))].filter(Boolean).sort()) {
  const [name, version, folder] = entry.split('|')
  add(name + ' ' + version, folder)
  if (name === 'github.com/wailsapp/go-webview2') add('WebView2 Loader', join(folder, 'webviewloader'))
}
for (const name of ['react', 'react-dom', 'scheduler', 'lucide-react']) {
  const dir = join('ui', 'node_modules', name)
  const pkg = JSON.parse(readFileSync(join(dir, 'package.json'), 'utf8'))
  add(name + ' ' + pkg.version, dir)
}
writeFileSync(destination, notices.join('\n'))
