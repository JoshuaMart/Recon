import { defineConfig, type DefaultTheme } from 'vitepress'

function section(text: string, dir: string, pages: [string, string][]): DefaultTheme.SidebarItem {
  return { text, items: pages.map(([text, page]) => ({ text, link: `/${dir}/${page}` })) }
}

export default defineConfig({
  title: 'Recon',
  description: 'Personal attack surface management for bug bounty.',
  lang: 'en',
  cleanUrls: true,
  srcExclude: ['README.md', 'AGENTS.md', 'node_modules/**'],
  head: [['link', { rel: 'icon', type: 'image/svg+xml', href: '/favicon.svg' }]],
  // 5173, the default, is the interface's (make ui-dev).
  vite: {
    server: { port: 4321 },
    preview: { port: 4321 },
  },
  markdown: {
    config(md) {
      const fence = md.renderer.rules.fence!
      md.renderer.rules.fence = (tokens, idx, options, env, self) => {
        const token = tokens[idx]
        if (token.info.trim() === 'mermaid') {
          return `<Mermaid code="${encodeURIComponent(token.content)}" />`
        }
        return fence(tokens, idx, options, env, self)
      }
    },
  },
  themeConfig: {
    logo: '/logo.svg',
    outline: [2, 3],
    search: { provider: 'local' },
    socialLinks: [{ icon: 'github', link: 'https://github.com/JoshuaMart/Recon' }],
    nav: [
      { text: 'Guide', link: '/guide/', activeMatch: '^/guide/' },
      { text: 'For agents', link: '/agents/', activeMatch: '^/agents/' },
      { text: 'Roadmap', link: '/roadmap/', activeMatch: '^/roadmap/' },
    ],
    sidebar: {
      '/guide/': [
        section('Start', 'guide', [
          ['Overview', ''],
          ['Getting started', 'getting-started'],
          ['Principles', 'principles'],
        ]),
        section('Building the inventory', 'guide', [
          ['Programs and scope', 'programs'],
          ['Discovery', 'discovery'],
          ['Certificate Transparency', 'certificate-transparency'],
          ['Runs and runners', 'runs'],
          ['Verification', 'verification'],
          ['Rendering', 'rendering'],
        ]),
        section('Using it', 'guide', [
          ['Search language', 'search'],
          ['Changes and notifications', 'notifications'],
          ['Interface', 'interface'],
          ['HTTP API', 'api'],
        ]),
        section('Running it', 'guide', [
          ['Configuration and operations', 'operations'],
          ['Code size', 'code-size'],
          ['Glossary', 'glossary'],
        ]),
      ],
      '/agents/': [
        section('Start', 'agents', [
          ['Overview', ''],
          ['Architecture', 'architecture'],
          ['Data model', 'data-model'],
        ]),
        section('Building the inventory', 'agents', [
          ['Scope', 'scope'],
          ['Ingestion', 'ingestion'],
          ['Runs', 'runs'],
          ['Certificate Transparency', 'ct'],
          ['Lifecycle', 'lifecycle'],
          ['Rendering', 'rendering'],
        ]),
        section('Using it', 'agents', [
          ['Search', 'search'],
          ['Notifications', 'notifications'],
          ['HTTP API', 'api'],
          ['Interface', 'interface'],
        ]),
        section('Running it', 'agents', [['Deployment', 'deployment']]),
      ],
      '/roadmap/': [
        section('Roadmap', 'roadmap', [
          ['What is next', ''],
          ['TODO', 'todo'],
          ['Known limitations', 'limitations'],
        ]),
      ],
    },
  },
})
