import { useCallback, useEffect, useState } from 'react'
import { useRouter } from 'next/router'
import NoIndexHead from '@/components/layout/NoIndexHead'
import { AdminLayout } from '@/components/admin-moderation/AdminLayout'
import { AdminAuthProvider, useAdminAuth } from '@/components/admin-moderation/AdminAuthContext'
import { useLocale } from '@/i18n'

type Account = { id: string; name: string; email: string; role: string; active: boolean }
type IdentityDraft = { original: Account; name: string }

const adminHandoffHelp = (ru: boolean): string => ru
  ? 'Попросите другого администратора войти и изменить доступ.'
  : 'Ask another administrator to sign in and change access.'

async function staffError(response: Response, ru: boolean, fallback: string): Promise<string> {
  if (response.status === 401 || response.status === 403) return ru ? 'Доступ изменился. Войдите снова.' : 'Your access has changed. Sign in again.'
  if (response.status === 400) return ru ? 'Проверьте имя и адрес почты.' : 'Check the name and email address.'
  if (response.status === 404) return ru ? 'Аккаунт не найден. Обновите страницу.' : 'Account not found. Reload the page.'
  if (response.status !== 409) return fallback
  const data = await response.json().catch(() => null) as { code?: string } | null
  switch (data?.code) {
    case 'self_delete': return ru ? 'Нельзя удалить свой аккаунт.' : 'You cannot delete your own account.'
    case 'admin_handoff_required': return adminHandoffHelp(ru)
    case 'account_in_use': return ru ? 'На этот аккаунт ссылаются другие записи.' : 'Other records still reference this account.'
    default: return fallback
  }
}

function Content(): JSX.Element {
  const router = useRouter()
  const { isAuthenticated, isLoading, session } = useAdminAuth()
  const ru = useLocale() === 'ru'
  const [accounts, setAccounts] = useState<Account[]>([])
  const [name, setName] = useState('')
  const [email, setEmail] = useState('')
  const [role, setRole] = useState('moderator')
  const [roles, setRoles] = useState<Record<string, string>>({})
  const [draft, setDraft] = useState<IdentityDraft | null>(null)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const title = ru ? 'Администраторы и модераторы' : 'Administrators and moderators'
  useEffect(() => {
    if (isLoading) return
    if (!isAuthenticated) void router.replace('/admin/login')
    else if (session?.role !== 'admin') void router.replace('/admin/mentors/pending')
  }, [isLoading, isAuthenticated, session?.role, router])
  const load = useCallback(async (): Promise<void> => {
    const response = await fetch('/api/admin/staff')
    if (!response.ok) throw new Error('load')
    const data = await response.json() as { accounts: Account[] }
    setAccounts(data.accounts)
    setRoles({})
  }, [])
  useEffect(() => {
    if (isAuthenticated && session?.role === 'admin') {
      void load().catch(() => setError(ru ? 'Не удалось загрузить список' : 'Could not load accounts'))
    }
  }, [isAuthenticated, session?.role, ru, load])
  const reloadAfterWrite = async (): Promise<void> => {
    await load().catch(() => setError(ru ? 'Изменения сохранены, но список не обновился. Перезагрузите страницу.' : 'Changes were saved, but the list did not reload. Reload the page.'))
  }

  const submit = async (event: React.FormEvent): Promise<void> => {
    event.preventDefault(); setBusy(true); setError('')
    const failure = ru ? 'Не удалось добавить аккаунт.' : 'Could not add the account.'
    try {
      const response = await fetch('/api/admin/staff', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name, email, role }) })
      if (!response.ok) {
        setError(response.status === 409 ? (ru ? 'Этот адрес уже используется' : 'This email is already in use') : await staffError(response, ru, failure))
        return
      }
      setName(''); setEmail(''); await reloadAfterWrite()
    } catch { setError(failure) }
    finally { setBusy(false) }
  }
  const update = async (account: Account, active: boolean, nextRole = account.role): Promise<void> => {
    if (!window.confirm(ru ? 'Изменить доступ этого сотрудника?' : 'Change this account’s access?')) return
    setBusy(true); setError('')
    const failure = ru ? 'Не удалось изменить доступ.' : 'Could not change access.'
    try {
      const response = await fetch(`/api/admin/staff/${encodeURIComponent(account.id)}`, { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ role: nextRole, active }) })
      if (!response.ok) {
        setError(await staffError(response, ru, failure))
        return
      }
      await reloadAfterWrite()
    } catch { setError(failure) }
    finally { setBusy(false) }
  }
  const saveIdentity = async (event: React.FormEvent, values: IdentityDraft): Promise<void> => {
    event.preventDefault()
    const { original } = values
    const name = values.name.trim()
    if (name === original.name) { setDraft(null); return }
    const failure = ru ? 'Не удалось сохранить имя.' : 'Could not save the name.'
    setBusy(true); setError('')
    try {
      const response = await fetch(`/api/admin/staff/${encodeURIComponent(original.id)}`, { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name }) })
      if (!response.ok) {
        setError(response.status === 400 ? (ru ? 'Проверьте имя.' : 'Check the name.') : await staffError(response, ru, failure))
        return
      }
      setDraft(null)
      await reloadAfterWrite()
    } catch { setError(failure) }
    finally { setBusy(false) }
  }
  const remove = async (account: Account): Promise<void> => {
    const label = account.email ? `${account.name} (${account.email})` : account.name
    if (!window.confirm(ru ? `Удалить аккаунт «${label}» навсегда? Доступ будет закрыт, а журнал действий сохранится. Удаление нельзя отменить.` : `Delete the account for ${label} permanently? They will lose access. Audit history is kept. You cannot undo this deletion.`)) return
    const failure = ru ? 'Не удалось удалить аккаунт.' : 'Could not delete the account.'
    setBusy(true); setError('')
    try {
      const response = await fetch(`/api/admin/staff/${encodeURIComponent(account.id)}`, { method: 'DELETE' })
      if (!response.ok) { setError(await staffError(response, ru, failure)); return }
      if (draft?.original.id === account.id) setDraft(null)
      setAccounts((items) => items.filter((item) => item.id !== account.id))
      await reloadAfterWrite()
    } catch { setError(failure) }
    finally { setBusy(false) }
  }
  if (isLoading || !isAuthenticated || session?.role !== 'admin') return <p role="status">{ru ? 'Проверяем доступ…' : 'Checking access…'}</p>
  return <><NoIndexHead title={title} /><AdminLayout title={title}>
    <p>{ru ? 'Добавленные пользователи смогут войти по ссылке, отправленной на почту.' : 'Added users can sign in using a link sent to their email.'}</p>
    {error && <p role="alert">{error}</p>}
    <form onSubmit={(e) => void submit(e)} className="grid gap-3 rounded-panel border border-line bg-white p-6 sm:grid-cols-2 xl:grid-cols-[1fr_1fr_1fr_auto] xl:items-end">
      <label className="grid min-w-0 gap-2 text-sm font-medium">{ru ? 'Имя' : 'Name'}<input className="field min-h-11 w-full text-base" required maxLength={120} disabled={busy} value={name} onChange={(e) => setName(e.target.value)} /></label>
      <label className="grid min-w-0 gap-2 text-sm font-medium">{ru ? 'Эл. почта' : 'Email'}<input className="field min-h-11 w-full text-base" required type="email" maxLength={254} disabled={busy} value={email} onChange={(e) => setEmail(e.target.value)} /></label>
      <label className="grid min-w-0 gap-2 text-sm font-medium">{ru ? 'Роль' : 'Role'}<select aria-label={ru ? 'Роль' : 'Role'} className="field min-h-11 w-full pr-10 text-base" value={role} disabled={busy} onChange={(e) => setRole(e.target.value)}><option value="moderator">{ru ? 'Модератор' : 'Moderator'}</option><option value="admin">{ru ? 'Администратор' : 'Administrator'}</option></select></label>
      <button className="button" disabled={busy} type="submit">{ru ? 'Добавить' : 'Add account'}</button>
    </form>
    <ul>{accounts.map((account) => <li key={account.id} className="flex flex-wrap items-center gap-3 py-3">
      <span className="min-w-0 break-all">{account.name} — {account.email} — {account.active ? (ru ? 'Активен' : 'Active') : (ru ? 'Доступ отозван' : 'Revoked')}</span>
      {account.id === session?.moderatorId ? <>
        <span>{ru ? 'Администратор' : 'Administrator'}</span>
        <span className="text-sm">{adminHandoffHelp(ru)}</span>
      </> : <>
        <select className="field min-h-11 max-w-full pr-10" aria-label={ru ? `Роль: ${account.name}` : `Role for ${account.name}`} disabled={busy} value={roles[account.id] ?? account.role} onChange={(e) => setRoles({ ...roles, [account.id]: e.target.value })}><option value="moderator">{ru ? 'Модератор' : 'Moderator'}</option><option value="admin">{ru ? 'Администратор' : 'Administrator'}</option></select>
        <button type="button" className="button" disabled={busy || roles[account.id] === undefined || roles[account.id] === account.role} onClick={() => void update(account, account.active, roles[account.id])}>{ru ? `Сохранить роль: ${account.name}` : `Save ${account.name}`}</button>
        <button type="button" className="button-secondary" disabled={busy} onClick={() => void update(account, !account.active)}>{account.active ? (ru ? `Отозвать: ${account.name}` : `Revoke ${account.name}`) : (ru ? `Восстановить: ${account.name}` : `Reinstate ${account.name}`)}</button>
      </>}
      <button type="button" className="button-secondary" disabled={busy || draft !== null} onClick={() => { setDraft({ original: account, name: account.name }); setError('') }}>{ru ? `Редактировать: ${account.name}` : `Edit ${account.name}`}</button>
      {account.id !== session?.moderatorId && <button type="button" className="button-secondary" disabled={busy} onClick={() => void remove(account)}>{ru ? `Удалить: ${account.name}` : `Delete ${account.name}`}</button>}
      {draft?.original.id === account.id && <form className="w-full rounded-panel border border-line bg-white p-4" onSubmit={(e) => void saveIdentity(e, draft)}>
        <fieldset disabled={busy} className="grid gap-3 sm:grid-cols-2">
          <label className="grid min-w-0 gap-2 text-sm font-medium">{ru ? 'Имя' : 'Name'}<input aria-label={ru ? `Имя: ${account.name}` : `Name for ${account.name}`} className="field min-h-11 w-full text-base" autoComplete="off" required maxLength={120} value={draft.name} onChange={(e) => setDraft({ ...draft, name: e.target.value })} /></label>
          <label className="grid min-w-0 gap-2 text-sm font-medium">{ru ? 'Эл. почта' : 'Email'}<input aria-label={ru ? `Эл. почта: ${account.name}` : `Email for ${account.name}`} className="field min-h-11 w-full text-base" type="email" readOnly value={draft.original.email} /></label>
          <p className="my-0 text-sm sm:col-span-2">{ru ? 'Адрес для входа здесь изменить нельзя.' : 'You can’t change the sign-in email here.'}</p>
          <div className="flex flex-wrap gap-2 sm:col-span-2">
            <button type="submit" className="button">{ru ? 'Сохранить изменения' : 'Save changes'}</button>
            <button type="button" className="button-secondary" onClick={() => { setDraft(null); setError('') }}>{ru ? 'Отмена' : 'Cancel'}</button>
          </div>
        </fieldset>
      </form>}
    </li>)}</ul>
  </AdminLayout></>
}
export default function StaffPage(): JSX.Element { return <AdminAuthProvider><Content /></AdminAuthProvider> }
