export type VacancyStatus = 'published' | 'draft' | 'archived'
export type WorkFormat = 'remote' | 'hybrid' | 'office'
export type Industry = string
export interface DictionaryEntry {
  id: string
  slug: string
  name: string
  active: boolean
  version: number
  updatedAt: string
}
export interface VacancyDictionaries { industries: DictionaryEntry[]; cities: DictionaryEntry[] }
export interface Vacancy {
  id: string
  telegramSource?: { channelId: string; messageId: number; rawText: string; photoIds: string[]; sourceUrl: string } | null
  privateContact?: string | null
  slug: string
  title: string
  company: string
  industryId: string
  cityId: string
  location: string
  industry: Industry
  workFormat: WorkFormat
  status: VacancyStatus
  salary: { min: number | null; max: number | null; currency: 'RUB' } | null
  experience: 'none' | 'junior' | 'middle' | 'senior' | 'years3to6' | 'years6plus'
  sourceUrl?: string
  employment: 'fullTime' | 'partTime' | 'internship'
  description: string
  responsibilities: string[]
  requirements: string[]
  conditions: string[]
  provenance: 'synthetic' | 'manual'
  version: number
  createdAt: string
  updatedAt: string
}
export type VacancyWrite = Omit<Vacancy, 'id' | 'industry' | 'location' | 'createdAt' | 'updatedAt' | 'version' | 'privateContact' | 'telegramSource'> & { version?: number }
export interface VacancyProvider {
  readonly source: 'mock'
  listPublished(): Vacancy[]
  listAdmin(): Vacancy[]
}
