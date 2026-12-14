import { AlertDialog } from 'radix-ui'
import { useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { ErrorMessage } from '../components/ErrorMessage'
import { Button } from '../components/ui/button'

interface Props {
  name: string
  disconnect: () => Promise<void>
  /** Takes the focus once disconnected, since the button that had it is gone. */
  focusAfter: () => void
}

/** The "Disconnect" button of a service, and the question it asks first. */
export function DisconnectDialog({ name, disconnect, focusAfter }: Props) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const [sending, setSending] = useState(false)
  const [failure, setFailure] = useState<unknown>()
  const done = useRef(false)

  const confirm = async () => {
    setFailure(undefined)
    setSending(true)
    try {
      await disconnect()
      done.current = true
      setOpen(false)
    } catch (error) {
      setFailure(error)
    } finally {
      setSending(false)
    }
  }

  return (
    <AlertDialog.Root
      open={open}
      onOpenChange={(next) => {
        // Escape cannot take back a request already sent.
        if (!sending) {
          setFailure(undefined)
          setOpen(next)
        }
      }}
    >
      <AlertDialog.Trigger asChild>
        <Button variant="outline" className="flex-1" aria-label={t('services.disconnectName', { name })}>
          {t('services.disconnect')}
        </Button>
      </AlertDialog.Trigger>
      <AlertDialog.Portal>
        <AlertDialog.Overlay className="fixed inset-0 bg-black/50" />
        <AlertDialog.Content
          className="fixed top-1/2 left-1/2 max-h-[calc(100svh-2rem)] w-[calc(100%-2rem)] max-w-md -translate-x-1/2 -translate-y-1/2 overflow-y-auto rounded-lg bg-background p-6"
          onCloseAutoFocus={(event) => {
            if (done.current) {
              event.preventDefault()
              focusAfter()
            }
          }}
        >
          <AlertDialog.Title className="text-lg font-semibold">{t('services.confirm.title', { name })}</AlertDialog.Title>
          <AlertDialog.Description className="mt-2 text-sm text-muted-foreground">
            {t('services.confirm.body', { name })}
          </AlertDialog.Description>
          <div className="mt-4 empty:hidden">
            <ErrorMessage error={failure} />
          </div>
          <div className="mt-6 flex flex-wrap justify-end gap-2">
            <AlertDialog.Cancel asChild>
              <Button variant="outline" disabled={sending}>
                {t('services.confirm.cancel')}
              </Button>
            </AlertDialog.Cancel>
            <Button variant="destructive" disabled={sending} onClick={() => void confirm()}>
              {sending ? t('services.confirm.sending') : t('services.disconnect')}
            </Button>
          </div>
        </AlertDialog.Content>
      </AlertDialog.Portal>
    </AlertDialog.Root>
  )
}
