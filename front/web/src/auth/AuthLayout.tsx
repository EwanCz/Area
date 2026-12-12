import { useTranslation } from 'react-i18next'
import { Outlet } from 'react-router'

/** The public screens: the product on the left, the form on the right. */
export function AuthLayout() {
  const { t } = useTranslation()
  return (
    <div className="grid min-h-svh md:grid-cols-[2fr_3fr]">
      <aside className="hidden flex-col justify-between bg-primary p-10 text-primary-foreground md:flex">
        <p className="text-lg font-bold tracking-tight">AREA</p>
        <div>
          <p className="text-xl leading-snug font-semibold">{t('auth.pitch.title')}</p>
          <p className="mt-3 text-sm text-primary-foreground/70">{t('auth.pitch.body')}</p>
        </div>
        <span />
      </aside>
      <main className="flex flex-col justify-center px-6 py-10 md:px-16">
        <div className="mx-auto w-full max-w-sm">
          <p className="mb-8 text-lg font-bold tracking-tight md:hidden">AREA</p>
          <Outlet />
        </div>
      </main>
    </div>
  )
}
