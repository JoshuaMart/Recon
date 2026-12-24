import { execFileSync } from 'node:child_process'
import { existsSync, readFileSync } from 'node:fs'
import { extname, join } from 'node:path'

// Counts the lines of each brick when the site is served or built, from the files git knows, so the page
// is never stale and nothing generated is committed.

const root = join(import.meta.dirname, '../..')

type Brick = { name: string; page: string; paths: string[] }

const bricks: Brick[] = [
  { name: 'Programs and scope', page: './programs', paths: ['internal/scope'] },
  { name: 'Inventory and ingestion', page: '../agents/ingestion', paths: ['internal/inventory', 'internal/ingest', 'internal/canon', 'internal/enrich'] },
  { name: 'Runs and runners', page: './runs', paths: ['internal/runs'] },
  { name: 'Certificate Transparency', page: './certificate-transparency', paths: ['internal/ct'] },
  { name: 'Lifecycle', page: './verification', paths: ['internal/lifecycle'] },
  { name: 'Rendering', page: './rendering', paths: ['internal/render', 'internal/fingerprint'] },
  { name: 'Search', page: './search', paths: ['internal/search'] },
  { name: 'Notifications', page: './notifications', paths: ['internal/notify'] },
  { name: 'HTTP API', page: './api', paths: ['internal/api'] },
  { name: 'Interface', page: './interface', paths: ['web', 'internal/ui'] },
  { name: 'Storage', page: '../agents/data-model', paths: ['internal/store', 'db', 'sqlc.yaml'] },
  { name: 'Binary and configuration', page: './operations', paths: ['cmd', 'internal/config', 'internal/version', 'config.example.yml'] },
  { name: 'Deployment and CI', page: './operations', paths: ['deploy', '.github', '.githooks', 'Makefile'] },
]

// Everything under these must belong to a brick.
const covered = ['internal/', 'cmd/', 'db/', 'web/', 'deploy/']
const generated = 'internal/store/sqlcgen/'

// How a line comment starts, per kind of file. A file of any other kind is not code.
const slashes = /^(\/\/|\/\*|\*|<!--)/
const comments: Record<string, RegExp> = {
  '.go': slashes, '.ts': slashes, '.svelte': slashes, '.css': slashes, '.html': slashes,
  '.sql': /^--/, '.sh': /^#/, '.yml': /^#/, '.yaml': /^#/, '': /^#/,
}

export type Row = { name: string; page: string; paths: string[]; files: number; code: number; test: number }
export type Data = { rows: Row[]; total: Omit<Row, 'name' | 'page' | 'paths'>; generated: number }

declare const data: Data
export { data }

export default {
  load(): Data {
    const files = execFileSync('git', ['ls-files', '--cached', '--others', '--exclude-standard'], { cwd: root, encoding: 'utf8' })
      .split('\n')
      .filter((f) => f && !f.endsWith('pnpm-lock.yaml') && extname(f) in comments && existsSync(join(root, f)))

    const rows: Row[] = bricks.map((b) => ({ ...b, files: 0, code: 0, test: 0 }))
    let sqlc = 0
    for (const file of files) {
      const row = rows.find((r) => r.paths.some((p) => file === p || file.startsWith(p + '/')))
      if (!row) {
        if (covered.some((p) => file.startsWith(p))) throw new Error(`${file} belongs to no brick of guide/code-size.data.mts`)
        continue
      }
      const comment = comments[extname(file)]
      const lines = readFileSync(join(root, file), 'utf8').split('\n').map((l) => l.trim())
        .filter((l) => l !== '' && !comment.test(l)).length
      if (file.startsWith(generated)) {
        sqlc += lines
        continue
      }
      row.files++
      if (/_test\.go$|\.test\.ts$/.test(file) || file.includes('/storetest/')) row.test += lines
      else row.code += lines
    }
    const sum = (k: 'files' | 'code' | 'test') => rows.reduce((n, r) => n + r[k], 0)
    return { rows, total: { files: sum('files'), code: sum('code'), test: sum('test') }, generated: sqlc }
  },
}
