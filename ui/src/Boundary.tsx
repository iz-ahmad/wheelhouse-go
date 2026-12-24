import { Component, type ReactNode } from 'react'
import { Failure } from './Failure'
import { m } from './messages'

// Only a reload recovers: a failed script import stays failed.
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
