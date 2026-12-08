import i18n from 'i18next'
import { initReactI18next } from 'react-i18next'
import en from './locales/en.json'
import fr from './locales/fr.json'

void i18n.use(initReactI18next).init({
  resources: {
    en: { translation: structuredClone(en) },
    fr: { translation: structuredClone(fr) },
  },
  lng: 'en',
  fallbackLng: 'en',
  supportedLngs: ['en', 'fr'],
  // React already escapes what it renders.
  interpolation: { escapeValue: false },
})

export default i18n
