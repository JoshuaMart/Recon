import { defineConfig } from 'vitepress'

export default defineConfig({
  title: 'Recon',
  description: 'Design record of the Recon attack surface management platform.',
  lang: 'en',
  cleanUrls: true,
  srcExclude: ['README.md', 'AGENTS.md'],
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
      { text: 'Design', link: '/architecture/principles', activeMatch: '^/architecture/' },
      { text: 'Search language', link: '/architecture/search' },
      { text: 'Roadmap', link: '/architecture/roadmap' },
    ],
    sidebar: [
      {
        text: 'Foundations',
        items: [
          { text: 'Principles', link: '/architecture/principles' },
          { text: 'Overview', link: '/architecture/overview' },
          { text: 'Data model', link: '/architecture/data-model' },
        ],
      },
      {
        text: 'Building the inventory',
        items: [
          { text: 'Programs and scope', link: '/architecture/programs' },
          { text: 'Discovery', link: '/architecture/discovery' },
          { text: 'Verification and lifecycle', link: '/architecture/lifecycle' },
          { text: 'Fingerprinting', link: '/architecture/fingerprinting' },
        ],
      },
      {
        text: 'Using it',
        items: [
          { text: 'Search language', link: '/architecture/search' },
          { text: 'Notifications and changes', link: '/architecture/notifications' },
          { text: 'Interface', link: '/architecture/interface' },
          { text: 'HTTP API', link: '/architecture/api' },
        ],
      },
      {
        text: 'Project',
        items: [
          { text: 'Stack and deployment', link: '/architecture/stack' },
          { text: 'Roadmap', link: '/architecture/roadmap' },
          { text: 'Glossary', link: '/architecture/glossary' },
        ],
      },
    ],
  },
})
