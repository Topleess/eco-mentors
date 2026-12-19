import { useState } from 'react'
import type { FormEvent } from 'react'
import Link from 'next/link'
import type { GetServerSideProps } from 'next'
import NoIndexHead from '@/components/layout/NoIndexHead'
import { AdminAuthProvider, useAdminAuth } from '@/components/admin-moderation/AdminAuthContext'
import { useLocale } from '@/i18n'

function Confirmation(): JSX.Element {
  const ru = useLocale() === 'ru'
  const { isAuthenticated, isLoading } = useAdminAuth()
  const [result, setResult] = useState<'idle' | 'pending' | 'reauth' | 'invalid' | 'unavailable' | 'success'>('idle')
  const title = ru ? 'Подтвердить новый адрес для входа' : 'Confirm your new sign-in email'

  async function confirm(event: FormEvent<HTMLFormElement>): Promise<void> {
    event.preventDefault()
    const form = event.currentTarget
    const code = new FormData(form).get('token')?.toString().trim()
    form.reset()
    setResult('pending')
    try {
      const response = await fetch('/api/admin/staff/email-change/confirm', {
        method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ token: code }),
      })
      if (response.ok) setResult('success')
      else if (response.status === 401 || response.status === 403) setResult('reauth')
      else if (response.status === 409) setResult('invalid')
      else setResult('unavailable')
    } catch {
      setResult('unavailable')
    }
  }

  return <main className="mx-auto w-full max-w-lg px-4 py-12">
    <NoIndexHead title={title} />
    <h1>{title}</h1>
    {result === 'success' ? <>
      <p role="status">{ru ? 'Адрес изменён. Теперь входите с новой почтой.' : 'Your email has changed. Sign in using the new address.'}</p>
      <Link className="button" href="/admin/login">{ru ? 'Войти' : 'Sign in'}</Link>
    </> : isLoading ? <p role="status">{ru ? 'Проверяем доступ…' : 'Checking access…'}</p> : <>
      {(!isAuthenticated || result === 'reauth') ? <>
        <p>{ru ? 'Войдите с текущим адресом по новой ссылке. Затем вернитесь сюда и введите код с новой почты.' : 'Sign in with a fresh link sent to your current address. Then return here and enter the code sent to your new address.'}</p>
        <Link className="button" href="/admin/login?reauth=staff-email">{ru ? 'Войти с текущим адресом' : 'Sign in with your current email'}</Link>
      </> : <>
        <p>{ru ? 'Введите код из письма на новой почте. После подтверждения нужно войти заново.' : 'Enter the code sent to your new address. You will need to sign in again after confirming.'}</p>
        {result === 'invalid' && <p role="alert">{ru ? 'Код не подошёл, истёк или запрос больше не действует. Проверьте код или попросите администратора отправить новый.' : 'The code is incorrect, expired, or the request is no longer valid. Check the code or ask an administrator for a new one.'}</p>}
        {result === 'unavailable' && <p role="alert">{ru ? 'Не удалось подтвердить адрес. Попробуйте снова.' : 'Could not confirm the address. Try again.'}</p>}
        <form method="post" className="ph-no-capture grid gap-3" onSubmit={(event) => void confirm(event)}>
          <label className="grid gap-2">{ru ? 'Код подтверждения' : 'Confirmation code'}<input className="field" type="password" name="token" autoComplete="off" maxLength={68} disabled={result === 'pending'} required /></label>
          <button className="button" type="submit" disabled={result === 'pending'}>{ru ? 'Подтвердить адрес' : 'Confirm email'}</button>
        </form>
      </>}
    </>}
  </main>
}

export const getServerSideProps: GetServerSideProps = async ({ res }) => {
  res.setHeader('Cache-Control', 'no-store')
  res.setHeader('Referrer-Policy', 'no-referrer')
  if (process.env.NODE_ENV === 'production') {
    res.setHeader('Content-Security-Policy', "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
  }
  return { props: {} }
}

export default function StaffEmailConfirmationPage(): JSX.Element {
  return <AdminAuthProvider><Confirmation /></AdminAuthProvider>
}