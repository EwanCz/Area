import type { ReactNode } from 'react'
import { cn } from '../lib/utils'

// The paths are those of Lucide (https://lucide.dev): check, x, clock,
// loader-circle and chevron-right. ISC License, Copyright (c) for portions of
// Lucide are held by Cole Bemis 2013-2022 as part of Feather (MIT); all other
// copyright (c) for Lucide are held by Lucide Contributors 2022. Permission to
// use, copy, modify, and/or distribute this software for any purpose with or
// without fee is hereby granted, provided that the above copyright notice and
// this permission notice appear in all copies.

// Decorative only: every icon repeats a text written next to it.
function Icon({ children, className, strokeWidth = 3 }: { children: ReactNode; className?: string; strokeWidth?: number }) {
  return (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={strokeWidth} aria-hidden="true" className={cn('size-3', className)}>
      {children}
    </svg>
  )
}

export const CheckIcon = () => (
  <Icon>
    <path d="M20 6 9 17l-5-5" />
  </Icon>
)

export const CrossIcon = () => (
  <Icon>
    <path d="M18 6 6 18M6 6l12 12" />
  </Icon>
)

export const ClockIcon = () => (
  <Icon>
    <circle cx="12" cy="12" r="9" />
    <path d="M12 7v5l3 2" />
  </Icon>
)

export const ArcIcon = () => (
  <Icon>
    <path d="M21 12a9 9 0 1 1-6.2-8.6" />
  </Icon>
)

export const ChevronIcon = ({ className }: { className?: string }) => (
  <Icon strokeWidth={2} className={cn('size-4', className)}>
    <path d="m9 18 6-6-6-6" />
  </Icon>
)
