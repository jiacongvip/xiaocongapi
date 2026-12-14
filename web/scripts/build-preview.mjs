import { spawn } from 'node:child_process'

process.env.VITE_UI_PREVIEW = '1'
const child = spawn('rsbuild', ['build'], {
  stdio: 'inherit',
  env: process.env,
  shell: true,
})
child.on('exit', (code) => {
  process.exit(code ?? 1)
})
