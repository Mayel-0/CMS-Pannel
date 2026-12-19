import { describe, expect, it } from 'vitest'
import { edit, redo, startDraft, undo, UNDO_GROUP_MS } from './undo'

describe('brouillon avec annuler / rétablir', () => {
  it('annule puis rétablit une modification', () => {
    const d = edit(startDraft('a'), 'b', 1000)
    expect(undo(d).value).toBe('a')
    expect(redo(undo(d)).value).toBe('b')
  })

  it('regroupe une frappe rapide en une seule étape', () => {
    let d = startDraft('')
    d = edit(d, 'B', 1000)
    d = edit(d, 'Bo', 1000 + UNDO_GROUP_MS / 2)
    d = edit(d, 'Bon', 1000 + UNDO_GROUP_MS)
    expect(undo(d).value).toBe('')
  })

  it('une pause sépare deux étapes', () => {
    let d = edit(startDraft(''), 'a', 1000)
    d = edit(d, 'ab', 1000 + UNDO_GROUP_MS + 1)
    expect(undo(d).value).toBe('a')
  })

  it('une nouvelle modification efface ce qui pouvait être rétabli', () => {
    const d = edit(undo(edit(startDraft('a'), 'b', 1000)), 'c', 5000)
    expect(d.future).toEqual([])
    expect(redo(d)).toBe(d)
  })

  it('rien à annuler : renvoie le même brouillon, sans le modifier', () => {
    const d = startDraft({ t: 'a' })
    expect(undo(d)).toBe(d)
    expect(d).toEqual({ value: { t: 'a' }, past: [], future: [], last: 0 })
  })
})
