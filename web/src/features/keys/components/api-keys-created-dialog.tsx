/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { useEffect } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'

import { useApiKeys } from './api-keys-provider'

export function ApiKeysCreatedDialog() {
  const { t } = useTranslation()
  const {
    open,
    setOpen,
    createdKeys,
    setCreatedKeys,
    resolveRealKey,
    resolvedKeys,
    loadingKeys,
  } = useApiKeys()
  const isOpen = open === 'created'

  useEffect(() => {
    if (!isOpen) return
    for (const item of createdKeys) {
      if (typeof item.id === 'number') {
        void resolveRealKey(item.id)
      }
    }
  }, [createdKeys, isOpen, resolveRealKey])

  const handleClose = () => {
    setOpen(null)
    setCreatedKeys([])
  }

  return (
    <Dialog
      open={isOpen}
      onOpenChange={(nextOpen) => {
        if (!nextOpen) handleClose()
      }}
      title={t('API Key created. Copy it now and store it securely.')}
      description={t(
        'Do not share this API key or expose it in browser or other client-side code. If it may have leaked, disable or delete it in the API Keys list and create a new one.'
      )}
      contentClassName='sm:max-w-lg'
      contentHeight='auto'
      footer={
        <Button onClick={handleClose}>{t('Done')}</Button>
      }
    >
      <div className='space-y-3'>
        {createdKeys.length === 0 ? (
          <p className='text-muted-foreground text-sm'>
            {t(
              'The new API key is now in your list. You can copy it from the API Keys page.'
            )}
          </p>
        ) : (
          createdKeys.map((item) => {
            const fullKey =
              typeof item.id === 'number' ? resolvedKeys[item.id] : undefined
            const isLoading =
              typeof item.id === 'number' && !!loadingKeys[item.id]
            return (
              <div
                key={typeof item.id === 'number' ? `id-${item.id}` : `name-${item.name}`}
                className='border-border/60 space-y-2 rounded-xl border p-3'
              >
                <p className='text-sm font-medium'>{item.name}</p>
                {isLoading ? (
                  <p className='text-muted-foreground text-xs'>{t('Loading...')}</p>
                ) : null}
                {fullKey ? (
                  <div className='flex items-center gap-2'>
                    <input
                      readOnly
                      value={fullKey}
                      aria-label={t('Full API Key')}
                      className='bg-muted/50 min-w-0 flex-1 rounded-md border px-3 py-2 font-mono text-xs outline-none'
                    />
                    <CopyButton
                      value={fullKey}
                      variant='outline'
                      tooltip={t('Copy API key')}
                      successTooltip={t('Copied!')}
                      aria-label={t('Copy API key')}
                    />
                  </div>
                ) : (
                  !isLoading && (
                    <p className='text-muted-foreground text-xs'>
                      {t(
                        'The new API key is now in your list. You can copy it from the API Keys page.'
                      )}
                    </p>
                  )
                )}
              </div>
            )
          })
        )}
      </div>
    </Dialog>
  )
}
