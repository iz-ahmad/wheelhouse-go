import './app.css'

import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { App } from './App'
import { readConfig } from './config'
import { m, translate } from './messages'

const root = document.getElementById('wheelhouse')
if (root) {
  try {
    const config = readConfig(root)
    translate(config.messages)
    createRoot(root).render(
      <StrictMode>
        <App config={config} />
      </StrictMode>,
    )
  } catch (error) {
    console.error(error)
    root.setAttribute('role', 'alert')
    root.textContent = m('noSettings')
  }
}
