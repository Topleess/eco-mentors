import { useEffect, useRef, useState, type FormEvent } from 'react'
import Link from 'next/link'
import Captcha, { type CaptchaInstance } from '@/components/forms/Captcha'
import { useTranslation } from '@/i18n'
import { messages } from './messages'
import { editorMessages } from '@/i18n/messages/vacancies-admin'
import type { VacancyDictionaries } from '@/features/vacancies/model'

export const applicationMessages = {
  ...messages,
  propose: { ru: 'Предложить вакансию', en: 'Suggest a vacancy' },
  intro: { ru: 'Расскажите о вакансии. Редакция проверит её перед публикацией.', en: 'Tell us about the vacancy. We will review it before publication.' },
  chooseIndustry: { ru: 'Выберите отрасль', en: 'Choose an industry' },
  chooseCity: { ru: 'Выберите город', en: 'Choose a city' },
  onePerLine: { ru: 'По одному пункту в строке', en: 'One item per line' },
  sourceHint: { ru: 'По этой ссылке соискатели смогут перейти к вакансии и откликнуться.', en: 'Applicants will use this link to view the vacancy and apply.' },
  contact: { ru: 'Контакт для связи', en: 'Contact details' },
  privateContactHint: { ru: 'Только для редакции, не публикуется.', en: 'Only the editors will see this.' },
  consent: { ru: 'Согласен на обработку персональных данных.', en: 'I consent to the processing of my personal data.' },
  privacy: { ru: 'Политика конфиденциальности', en: 'Privacy policy' },
  loadingError: { ru: 'Не удалось загрузить справочники. Обновите страницу.', en: 'Could not load the options. Refresh the page and try again.' },
  sendError: { ru: 'Не удалось отправить заявку. Проверьте данные и попробуйте снова.', en: 'Could not send the vacancy. Check the details and try again.' },
  sent: { ru: 'Заявка отправлена на проверку.', en: 'The vacancy has been sent for review.' },
  send: { ru: 'Отправить заявку', en: 'Send for review' },
  sending: { ru: 'Отправка…', en: 'Sending…' },
} as const

const labelClass = 'grid min-w-0 gap-1.5 text-sm font-semibold text-ink'
const inputClass = 'field min-h-11 w-full text-base font-normal'
const selectClass = `${inputClass} pr-9`

export function VacancyApplicationForm(): JSX.Element {
  const { t, locale } = useTranslation(applicationMessages)
  const { t: e } = useTranslation(editorMessages)
  const [dict, setDict] = useState<VacancyDictionaries | null>(null)
  const [error, setError] = useState<'loadingError' | 'sendError' | ''>('')
  const [token, setToken] = useState('')
  const [consent, setConsent] = useState(false)
  const [busy, setBusy] = useState(false)
  const [done, setDone] = useState(false)
  const captcha = useRef<CaptchaInstance>(null)
  useEffect(() => { let active = true; void fetch('/api/vacancies/dictionaries').then(async response => { if (!response.ok) throw new Error(); return response.json() as Promise<VacancyDictionaries> }).then(data => { if (active) setDict(data) }).catch(() => { if (active) setError('loadingError') }); return () => { active = false } }, [])
  async function submit(event: FormEvent<HTMLFormElement>): Promise<void> {
    event.preventDefault()
    if (!token || !consent || !dict || busy) return
    const values = new FormData(event.currentTarget)
    const text = (key: string) => String(values.get(key) || '').trim()
    const lines = (key: string) => text(key).split('\n').map(line => line.trim()).filter(Boolean)
    setBusy(true); setError('')
    try {
      const response = await fetch('/api/vacancies/applications', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ title: text('title'), company: text('company'), industryId: text('industryId'), cityId: text('cityId'), workFormat: text('workFormat'), experience: text('experience'), sourceUrl: text('sourceUrl'), employment: text('employment'), description: text('description'), responsibilities: lines('responsibilities'), requirements: lines('requirements'), conditions: lines('conditions'), contact: text('contact'), captchaToken: token, consent }) })
      if (!response.ok) throw new Error()
      setDone(true)
    } catch { setError('sendError') }
    finally { setToken(''); captcha.current?.reset(); setBusy(false) }
  }
  if (done) return <p role="status" className="rounded-field bg-surface p-4 text-mint-ink">{t('sent')}</p>
  return <form onSubmit={submit} className="mt-6 grid max-w-2xl gap-5">
    {error && <p role="alert" className="rounded-field border border-danger/40 bg-danger/5 p-3 text-sm text-danger">{t(error)}</p>}
    <label className={labelClass}>{e('title')}<input className={inputClass} name="title" required maxLength={200} /></label>
    <label className={labelClass}>{e('company')}<input className={inputClass} name="company" required maxLength={200} /></label>
    <label className={labelClass}>{t('industry')}<select aria-label={t('industry')} className={selectClass} name="industryId" required defaultValue=""><option value="">{t('chooseIndustry')}</option>{dict?.industries.map(item => <option key={item.id} value={item.id}>{item.name}</option>)}</select></label>
    <label className={labelClass}>{e('city')}<select className={selectClass} name="cityId" required defaultValue=""><option value="">{t('chooseCity')}</option>{dict?.cities.map(item => <option key={item.id} value={item.id}>{item.name}</option>)}</select></label>
    <label className={labelClass}>{t('workFormat')}<select className={selectClass} name="workFormat">{(['office', 'remote', 'hybrid'] as const).map(key => <option key={key} value={key}>{t(key)}</option>)}</select></label>
    <label className={labelClass}>{t('experience')}<select className={selectClass} name="experience">{(['none', 'middle', 'years3to6', 'years6plus'] as const).map(key => <option key={key} value={key}>{t(key)}</option>)}</select></label>
    <label className={labelClass}>{e('employment')}<select className={selectClass} name="employment">{(['fullTime', 'partTime', 'internship'] as const).map(key => <option key={key} value={key}>{t(key)}</option>)}</select></label>
    <label className={labelClass}>{t('description')}<textarea className={inputClass} name="description" maxLength={30000} rows={5} /></label>
    {(['responsibilities', 'requirements', 'conditions'] as const).map(name => <div key={name} className="grid gap-1.5">
      <label className={labelClass} htmlFor={`application-${name}`}>{t(name)}</label>
      <textarea id={`application-${name}`} aria-describedby={`application-${name}-hint`} className={inputClass} name={name} rows={4} />
      <p id={`application-${name}-hint`} className="m-0 text-sm text-ink-soft">{t('onePerLine')}</p>
    </div>)}
    <div className="grid gap-1.5">
      <label className={labelClass} htmlFor="application-source">{t('sourceUrl')}</label>
      <input id="application-source" className={inputClass} aria-describedby="application-source-hint" name="sourceUrl" type="url" maxLength={2048} />
      <p id="application-source-hint" className="m-0 text-sm text-ink-soft">{t('sourceHint')}</p>
    </div>
    <div className="grid gap-1.5">
      <label className={labelClass} htmlFor="application-contact">{t('contact')}</label>
      <input id="application-contact" className={inputClass} aria-describedby="application-contact-hint" name="contact" required maxLength={500} />
      <p id="application-contact-hint" className="m-0 text-sm text-ink-soft">{t('privateContactHint')}</p>
    </div>
    <div className="flex items-start gap-3 text-sm">
      <input id="application-consent" type="checkbox" className="mt-0.5 h-5 w-5 rounded border-line text-brand-cobalt" checked={consent} onChange={event => setConsent(event.target.checked)} required />
      <div><label htmlFor="application-consent">{t('consent')}</label>{' '}<Link className="font-medium text-brand-cobalt underline underline-offset-2" href="/privacy">{t('privacy')}</Link></div>
    </div>
    <Captcha ref={captcha} siteKey={process.env.NEXT_PUBLIC_TURNSTILE_SITE_KEY || ''} onSuccess={setToken} onExpire={() => setToken('')} onError={() => setToken('')} options={{ language: locale }} />
    <button className="button min-h-11 justify-self-start" type="submit" disabled={!token || !consent || !dict || busy}>{t(busy ? 'sending' : 'send')}</button>
  </form>
}
