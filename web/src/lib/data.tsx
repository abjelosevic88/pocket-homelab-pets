// The person's pets and pros, loaded once for every picker; any change in
// the app ("ppt:changed") reloads them.
import React, { createContext, useCallback, useContext, useEffect, useState } from 'react'
import { api, V1 } from './api'
import type { Pet, Pro } from './types'

interface Data { pets: Pet[] | null; pros: Pro[]; reload: () => void }
const Ctx = createContext<Data>({ pets: null, pros: [], reload: () => {} })
export const useData = () => useContext(Ctx)

/** Something was added or changed: lists and pages reload. */
export const announceChange = () => window.dispatchEvent(new CustomEvent('ppt:changed'))
export function useOnChange(cb: () => void) {
  const ref = React.useRef(cb)
  ref.current = cb
  useEffect(() => {
    const h = () => ref.current()
    window.addEventListener('ppt:changed', h)
    return () => window.removeEventListener('ppt:changed', h)
  }, [])
}

export function DataProvider({ children }: { children: React.ReactNode }) {
  const [pets, setPets] = useState<Pet[] | null>(null)
  const [pros, setPros] = useState<Pro[]>([])
  const reload = useCallback(() => {
    api.get<Pet[]>(`${V1}/pets`).then(setPets).catch(() => setPets([]))
    api.get<Pro[]>(`${V1}/pros`).then(setPros).catch(() => {})
  }, [])
  useEffect(() => { reload() }, [reload])
  useOnChange(reload)
  return <Ctx.Provider value={{ pets, pros, reload }}>{children}</Ctx.Provider>
}
