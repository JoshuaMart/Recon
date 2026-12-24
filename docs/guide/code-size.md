---
description: The lines of code of each brick, counted when this site is built.
---

<script setup lang="ts">
import { data } from './code-size.data.mts'
const n = (x: number) => x.toLocaleString('en-US')
</script>

# Code size

Lines of code per brick, without blank lines and comments. They are counted when the site is served or
built, so the table only shows there, not on GitHub.

<table>
  <thead>
    <tr><th>Brick</th><th>Where</th><th>Files</th><th>Code</th><th>Tests</th></tr>
  </thead>
  <tbody>
    <tr v-for="r in data.rows" :key="r.name">
      <td><a :href="r.page">{{ r.name }}</a></td>
      <td><template v-for="(p, i) in r.paths" :key="p"><br v-if="i"><code>{{ p }}</code></template></td>
      <td>{{ n(r.files) }}</td>
      <td>{{ n(r.code) }}</td>
      <td>{{ r.test ? n(r.test) : '' }}</td>
    </tr>
    <tr>
      <td><strong>Total</strong></td><td></td>
      <td><strong>{{ n(data.total.files) }}</strong></td>
      <td><strong>{{ n(data.total.code) }}</strong></td>
      <td><strong>{{ n(data.total.test) }}</strong></td>
    </tr>
  </tbody>
</table>

Not counted: the documentation, lockfiles, and the {{ n(data.generated) }} lines of query code that sqlc
generates.
