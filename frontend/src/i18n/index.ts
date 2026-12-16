import { ref } from 'vue'

export type Locale = 'en' | 'id' | 'fr'

const STORAGE_KEY = 'undie.locale'

const messages: Record<Locale, Record<string, string>> = {
  en: {
    'nav.projects': 'Projects',
    'nav.issues': 'Issues',
    'nav.rules': 'Rules',
    'nav.qualityGates': 'Quality Gates',
    'nav.qualityProfiles': 'Quality Profiles',
    'nav.portfolios': 'Portfolios',
    'nav.admin': 'Administration',
    'auth.signIn': 'Sign in',
    'auth.signOut': 'Sign out',
    'reports.cweTop25': 'CWE Top 25 (2025)',
    'reports.vex': 'Download VEX (CycloneDX 1.7)',
  },
  id: {
    'nav.projects': 'Proyek',
    'nav.issues': 'Masalah',
    'nav.rules': 'Aturan',
    'nav.qualityGates': 'Gerbang Kualitas',
    'nav.qualityProfiles': 'Profil Kualitas',
    'nav.portfolios': 'Portofolio',
    'nav.admin': 'Administrasi',
    'auth.signIn': 'Masuk',
    'auth.signOut': 'Keluar',
    'reports.cweTop25': 'CWE Top 25 (2025)',
    'reports.vex': 'Unduh VEX (CycloneDX 1.7)',
  },
  fr: {
    'nav.projects': 'Projets',
    'nav.issues': 'Problèmes',
    'nav.rules': 'Règles',
    'nav.qualityGates': 'Quality Gates',
    'nav.qualityProfiles': 'Profils Qualité',
    'nav.portfolios': 'Portefeuilles',
    'nav.admin': 'Administration',
    'auth.signIn': 'Connexion',
    'auth.signOut': 'Déconnexion',
    'reports.cweTop25': 'CWE Top 25 (2025)',
    'reports.vex': 'Télécharger VEX (CycloneDX 1.7)',
  },
}

function readStoredLocale(): Locale {
  if (typeof localStorage === 'undefined') return 'en'
  const raw = localStorage.getItem(STORAGE_KEY)
  if (raw === 'en' || raw === 'id' || raw === 'fr') return raw
  return 'en'
}

export const currentLocale = ref<Locale>(readStoredLocale())

export function setLocale(locale: Locale): void {
  currentLocale.value = locale
  if (typeof localStorage !== 'undefined') {
    localStorage.setItem(STORAGE_KEY, locale)
  }
}

export function useI18n() {
  const t = (key: string): string =>
    messages[currentLocale.value]?.[key] ?? messages.en[key] ?? key

  return { locale: currentLocale, setLocale, t }
}
