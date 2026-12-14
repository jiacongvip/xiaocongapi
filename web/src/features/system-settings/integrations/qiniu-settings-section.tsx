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

For commercial licensing, please contact support@quantumnous.com
*/
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import * as z from 'zod'

import { Button } from '@/components/ui/button'
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { api } from '@/lib/api'
import { handleServerError } from '@/lib/handle-server-error'
import { requireServerSuccess } from '@/lib/server-error-message'

import { SettingsForm } from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'

type QiniuSettings = {
  configured: boolean
  accessKey: string
  hasSecret: boolean
  bucket: string
  publicUrl: string
  uploadHost: string
}

const createQiniuSchema = (t: (key: string) => string) =>
  z.object({
    accessKey: z.string(),
    secretKey: z.string(),
    bucket: z.string(),
    publicUrl: z.string().refine((value) => {
      const trimmed = value.trim()
      if (!trimmed) return true
      return /^https?:\/\//.test(trimmed)
    }, t('Provide a valid URL starting with http:// or https://')),
    uploadHost: z.string().refine((value) => {
      const trimmed = value.trim()
      if (!trimmed) return true
      return /^https?:\/\//.test(trimmed)
    }, t('Provide a valid URL starting with http:// or https://')),
  })

type QiniuFormValues = z.infer<ReturnType<typeof createQiniuSchema>>

const EMPTY_FORM: QiniuFormValues = {
  accessKey: '',
  secretKey: '',
  bucket: '',
  publicUrl: '',
  uploadHost: '',
}

const QUERY_KEY = ['xiaocong', 'qiniu'] as const

export function QiniuSettingsSection() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const schema = createQiniuSchema(t)

  const query = useQuery({
    queryKey: QUERY_KEY,
    queryFn: async () => {
      const response = requireServerSuccess(
        (await api.get('/api/xiaocong/qiniu')).data
      ) as { data: QiniuSettings }
      return response.data
    },
  })

  const form = useForm<QiniuFormValues>({
    resolver: zodResolver(schema),
    defaultValues: EMPTY_FORM,
  })

  useEffect(() => {
    if (!query.data) return
    form.reset({
      accessKey: '',
      secretKey: '',
      bucket: query.data.bucket,
      publicUrl: query.data.publicUrl,
      uploadHost: query.data.uploadHost,
    })
  }, [query.data, form])

  const mutation = useMutation({
    mutationFn: async (values: QiniuFormValues) => {
      const payload = {
        accessKey: values.accessKey.trim(),
        secretKey: values.secretKey.trim(),
        bucket: values.bucket.trim(),
        publicUrl: values.publicUrl.trim(),
        uploadHost: values.uploadHost.trim(),
      }
      requireServerSuccess((await api.put('/api/xiaocong/qiniu', payload)).data)
    },
    onSuccess: () => {
      toast.success(t('Qiniu settings saved'))
      form.reset({ ...form.getValues(), secretKey: '' })
      void queryClient.invalidateQueries({ queryKey: QUERY_KEY })
    },
    onError: (error) => {
      handleServerError(error, t('Failed to save Qiniu settings'))
    },
  })

  const submit = form.handleSubmit((values) => mutation.mutate(values))
  const status = query.data?.configured
    ? t('Configured')
    : t('Not configured')

  return (
    <SettingsSection title={t('Qiniu Storage')}>
      <Form {...form}>
        <SettingsForm onSubmit={submit} autoComplete='off'>
          <SettingsPageFormActions
            onSave={submit}
            isSaving={mutation.isPending}
            saveLabel='Save Qiniu settings'
          />

          <p className='text-muted-foreground text-sm'>
            {t(
              'Qiniu Kodo publishes uploaded clone material so the digital human vendor can download it by public URL.'
            )}{' '}
            <span className='text-foreground font-medium'>{status}</span>
          </p>

          {query.isError && (
            <div className='text-destructive flex items-center gap-3 text-sm'>
              <span>{t('Failed to load Qiniu settings')}</span>
              <Button
                type='button'
                size='sm'
                variant='outline'
                onClick={() => void query.refetch()}
              >
                {t('Retry')}
              </Button>
            </div>
          )}

          <FormField
            control={form.control}
            name='accessKey'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Qiniu AccessKey')}</FormLabel>
                <FormControl>
                  <Input
                    autoComplete='off'
                    placeholder={query.data?.accessKey || 'AccessKey'}
                    {...field}
                    onChange={(event) => field.onChange(event.target.value)}
                  />
                </FormControl>
                <FormDescription>
                  {t('Leave blank to keep the stored AccessKey')}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='secretKey'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Qiniu SecretKey')}</FormLabel>
                <FormControl>
                  <Input
                    type='password'
                    autoComplete='new-password'
                    placeholder={t('Enter new key to update')}
                    {...field}
                    onChange={(event) => field.onChange(event.target.value)}
                  />
                </FormControl>
                <FormDescription>
                  {t('Leave blank to keep the stored secret')}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='bucket'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Qiniu Bucket')}</FormLabel>
                <FormControl>
                  <Input
                    autoComplete='off'
                    placeholder='bucket-name'
                    {...field}
                    onChange={(event) => field.onChange(event.target.value)}
                  />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='publicUrl'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Qiniu public URL')}</FormLabel>
                <FormControl>
                  <Input
                    type='url'
                    autoComplete='off'
                    placeholder='https://cdn.example.com'
                    {...field}
                    onChange={(event) => field.onChange(event.target.value)}
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'Public prefix for uploaded files. Files are published under digital-human/<date>/<id>.<ext>'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='uploadHost'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Qiniu upload host')}</FormLabel>
                <FormControl>
                  <Input
                    type='url'
                    autoComplete='off'
                    placeholder='https://upload.qiniup.com'
                    {...field}
                    onChange={(event) => field.onChange(event.target.value)}
                  />
                </FormControl>
                <FormDescription>
                  {t('Leave blank to use https://upload.qiniup.com')}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}
