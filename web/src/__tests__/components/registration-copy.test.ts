import { messages as forms } from '@/i18n/messages/forms'
import { messages as pages } from '@/i18n/messages/public-pages'

it('uses the requested Russian mentor photo and login copy', () => {
  expect(pages.whatOpenmentorIsWhyItSFree.ru).toBe('Наставничество для карьеры в сфере экологии и устойчивого развития.')
  expect(forms.aboutPlaceholder.ru).toContain('Работаю экологом')
  expect(forms.aboutPlaceholder.en).toContain('environmental professional')
  expect(forms.helpPlaceholder.ru).toContain('разобраться в экологической отчётности')
  expect(forms.profilePhoto.ru).toBe('Фото ментора')
  expect(pages.enterTheEmailYouRegisteredWithAnd.ru).toContain('Пароль не нужен для входа, мы пришлём ссылку на электронную почту')
  expect(pages.enterTheEmailYouRegisteredWithAnd.ru).not.toContain('утекать')
  expect(pages.enterTheEmailYouRegisteredWithAnd.en).not.toContain('leak')
  expect(pages.mentorApplicationFreeIntro.ru).toContain('Напоминаем, что по правилам платформы взаимодействие с менти осуществляется на безвозмездной основе')
  expect(pages.mentorApplicationFreeIntro.en).toContain('platform rules')
})

it('explains email confirmation and gives multiple illustrative examples', () => {
  expect(forms.confirmEmailPrompt.ru).toMatch(/письмо.*подтвержден/i)
  expect(forms.confirmEmailPrompt.en).toMatch(/confirmation email/i)
  expect(forms.aboutPlaceholder.ru.length).toBeGreaterThan(160)
  expect(forms.helpPlaceholder.ru.split('\n').length).toBeGreaterThanOrEqual(3)
})
