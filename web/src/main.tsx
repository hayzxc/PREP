import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { createAppQueryClient } from '@/api/queries'
import { App } from './App'
import './index.css'

const root = document.getElementById('root')
if (root) {
  createRoot(root).render(
    <StrictMode>
      <App client={createAppQueryClient()} />
    </StrictMode>,
  )
}
