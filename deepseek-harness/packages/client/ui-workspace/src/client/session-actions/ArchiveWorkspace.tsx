/** Confirmation for stopping a Workspace's running Session work before archiving it. */
import { useState } from 'react'
import { Button, Modal } from '@deepseek-ai/dsh-client-ui-primitives/client'
import type {
  WorkspaceArchiveConfirmInjected, WorkspaceArchiveConfirmProps, WorkspaceArchiveConfirmRequest,
} from '../contract/slots.ts'
import browserCss from '../rows/WorkspaceBrowser.module.css'
import { activityLine } from './ArchiveSession.tsx'

/**
 * The `shell.overlay` entry: nothing while no confirmation is pending,
 * otherwise one dialog per request (keyed by the Workspace). Confirming asks
 * the Host to stop the listed work and archive the Workspace with its
 * Sessions; cancelling leaves everything running and visible.
 * @param props - the request hook, its settlement, the stop-and-archive hop, and the locale seat.
 * @returns the open dialog, or null.
 */
export function WorkspaceArchiveConfirmDialog({
  useWorkspaceArchiveRequest, settleWorkspaceArchive, stopAndArchiveWorkspace, t,
}: WorkspaceArchiveConfirmProps) {
  const request = useWorkspaceArchiveRequest(pending => pending)
  if (request === null) return null
  return (
    <WorkspaceArchiveConfirmForm
      key={request.workspaceId}
      request={request}
      stopAndArchiveWorkspace={stopAndArchiveWorkspace}
      onSettle={settleWorkspaceArchive}
      t={t}
    />
  )
}

/** One request's dialog: in-flight and error state die with it. */
function WorkspaceArchiveConfirmForm({ request, stopAndArchiveWorkspace, onSettle, t }: {
  request: WorkspaceArchiveConfirmRequest
  stopAndArchiveWorkspace: WorkspaceArchiveConfirmInjected['stopAndArchiveWorkspace']
  onSettle: () => void
  t: WorkspaceArchiveConfirmProps['t']
}) {
  const [archiving, setArchiving] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const close = () => {
    if (archiving) return
    onSettle()
  }
  const confirm = () => {
    setArchiving(true)
    setError(null)
    stopAndArchiveWorkspace(request.workspaceId).then(() => {
      setArchiving(false)
      onSettle()
    }).catch((reason: unknown) => {
      setArchiving(false)
      setError(reason instanceof Error ? reason.message : String(reason))
    })
  }
  return (
    <Modal
      open
      onClose={close}
      closeLabel={t('close')}
      title={t('archive.workspace.confirm.title')}
      description={t('archive.workspace.confirm.desc', { name: request.displayTitle })}
      footer={(
        <>
          <Button variant="outline" disabled={archiving} onClick={close}>{t('cancel')}</Button>
          <Button
            variant="outline"
            className={browserCss.deleteAction}
            disabled={archiving}
            onClick={confirm}
          >
            {t('archive.confirm.action')}
          </Button>
        </>
      )}
    >
      <ul className={browserCss.archiveActivity} aria-label={t('archive.confirm.activity')}>
        {request.sessions.map(session => (
          <li key={session.sessionId}>
            {t('archive.workspace.confirm.session', {
              title: session.displayTitle === '' ? t('session.untitled') : session.displayTitle,
              activity: session.activity.map(entry => activityLine(entry, t)).join(t('archive.confirm.listSeparator')),
            })}
          </li>
        ))}
      </ul>
      {archiving && <div className={browserCss.deleteStatus} role="status">{t('archive.confirm.pending')}</div>}
      {error !== null && <div className={browserCss.renameError} role="alert">{error}</div>}
    </Modal>
  )
}
