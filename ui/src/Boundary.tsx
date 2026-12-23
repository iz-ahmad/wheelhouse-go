import { Component, type ReactNode } from 'react'
import { Failure } from './Failure'
import { m } from './messages'

/**
 * Catches what would otherwise leave a blank page: a script that didn't arrive,
 * or an answer the interface can't show. The way back is a reload, because a
 * script that failed once stays failed for the life of the page.
 */
export class Boundary extends Component<{ children: ReactNode }, { failed: boolean }> {
  static getDerivedStateFromError() {
    return { failed: true }
  }

  state = { failed: false }

  render() {
    return this.state.failed ? (
      <Failure action={m('reload')} onAction={() => location.reload()} />
    ) : (
      this.props.children
    )
  }
}
