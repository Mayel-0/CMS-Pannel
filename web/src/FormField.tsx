import { createContext, useContext, useEffect, useId, useRef, useState, type ReactNode } from 'react'
import { Icone, type NomIcone } from './icones'
import { ImageField } from './ImageField'
import { complementOf, counterText, isFilled, isPlus, kindOf, type Schema } from './schema'

// `path` : chemin du champ dans le JSON de la page (« hero.titre »), repris par l'attribut data-cms du site.
type Props = { name: string; path?: string; schema: Schema; value: unknown; onChange: (v: unknown) => void }

const LONG_TEXT = 60 // au-delà, zone multiligne : les titres longs se lisent mieux sur 2 lignes (décision Maël 2026-12-19)
const NAME_MAX = 40 // nom d'un élément de liste coupé au-delà, pour tenir dans son titre
const PLUS_LISTE = 3 // le résumé de « Plus de réglages » cite les 3 premiers champs

// Icône de la section ouverte, reprise par les listes vides (règle G7).
export const SectionIcon = createContext<NomIcone>('etiquette')

export function FormField({ name, path = name, schema, value, onChange }: Props) {
  const kind = kindOf(schema)
  const label = schema.title ?? name
  if (schema['x-widget'] === 'image') return <ImageField label={label} path={path} schema={schema} value={value} onChange={onChange} />
  if (kind === 'object') return <Fields path={path} schema={schema} value={value} onChange={onChange} group={label} />
  if (kind === 'array') return <ListField label={label} path={path} schema={schema} value={value} onChange={onChange} />
  return <Leaf label={label} path={path} kind={kind} schema={schema} value={value} onChange={onChange} />
}

type FieldsProps = { path: string; schema: Schema; value: unknown; onChange: (v: unknown) => void; group?: string }

const focusIn = (path: string) =>
  [...document.querySelectorAll<HTMLElement>('[data-path]')].find((e) => e.dataset.path === path)
    ?.querySelector<HTMLElement>('input:not([tabindex="-1"]), textarea, select, button')?.focus()

// Les champs d'un objet : essentiels, puis boutons « Ajouter » (G3), puis « Plus de réglages » (G2).
// Avec `group`, ils sont posés dans un cadre légendé, qui disparaît si tous ses champs sont masqués (G6).
export function Fields({ path, schema, value, onChange, group }: FieldsProps) {
  const obj = (value ?? {}) as Record<string, unknown>
  const [revealed, setRevealed] = useState<ReadonlySet<string>>(new Set())
  const toFocus = useRef<string | null>(null)

  useEffect(() => {
    if (!toFocus.current) return
    focusIn(toFocus.current)
    toFocus.current = null
  }, [revealed])

  const entries = Object.entries(schema.properties ?? {})
  const open = (key: string) => isFilled(obj[key]) || revealed.has(key)
  const shown = entries.filter(([, s]) => !s['x-si'] || open(s['x-si']))
  const asked = (key: string, s: Schema) => Boolean(s['x-ajouter']) && kindOf(s) !== 'array' && !open(key)
  const visible = shown.filter(([k, s]) => !asked(k, s))
  const render = ([key, sub]: [string, Schema]) => (
    <FormField key={key} name={key} path={`${path}.${key}`} schema={sub} value={obj[key]} onChange={(v) => onChange({ ...obj, [key]: v })} />
  )
  const essentials = visible.filter(([k, s]) => !isPlus(k, s)).map(render)
  const plus = visible.filter(([k, s]) => isPlus(k, s))
  const todo = plus.filter(([k, s]) => { const c = complementOf(k, s); return c && isFilled(obj[c]) && !isFilled(obj[k]) }).length
  const buttons = shown.filter(([k, s]) => asked(k, s)).map(([key, sub]) => (
    <AddButton key={key} text={sub['x-ajouter']!} help={sub.description}
      onClick={() => { toFocus.current = `${path}.${key}`; setRevealed(new Set([...revealed, key])) }} />
  ))
  const more = plus.length > 0 && (
    <MoreSettings labels={plus.map(([k, s]) => s.title ?? k)} todo={todo}>{plus.map(render)}</MoreSettings>
  )

  if (!group) return <>{essentials}{buttons}{more}</>
  if (essentials.length === 0 && !more) {
    if (buttons.length === 0) return null
    return <div className="champ"><span className="champ__libelle">{group}</span>{buttons}</div>
  }
  return (
    <fieldset className="groupe">
      <legend>{group}</legend>
      {schema.description && <p className="champ__aide">{schema.description}</p>}
      {essentials}{buttons}{more}
    </fieldset>
  )
}

function AddButton({ text, help, onClick }: { text: string; help?: string; onClick: () => void }) {
  return (
    <button type="button" className="ajouter" onClick={onClick}>
      <Icone nom="plus" />
      <span>{text}{help && <small>{help}</small>}</span>
    </button>
  )
}

type MoreProps = { labels: string[]; todo: number; children: ReactNode; initiallyOpen?: boolean }

export function MoreSettings({ labels, todo, children, initiallyOpen }: MoreProps) {
  const rest = labels.length > PLUS_LISTE ? '…' : ''
  return (
    <details className="plus" open={initiallyOpen}>
      <summary>
        <Icone nom="reglages" />
        <span>
          <span className="plus__titre">Plus de réglages</span>
          <span className="plus__liste">{labels.slice(0, PLUS_LISTE).join(', ')}{rest}</span>
        </span>
        {todo > 0 && <span className="plus__a-faire">{todo} à compléter</span>}
        <Icone nom="chevron" />
      </summary>
      <div className="plus__champs">{children}</div>
    </details>
  )
}

const shorten = (t: string) => (t.length > NAME_MAX ? `${t.slice(0, NAME_MAX - 1)}…` : t)

const textOf = (v: unknown, s: Schema): string =>
  typeof v === 'string' && v.trim() ? (s['x-enumLabels']?.[v] ?? v.trim()) : ''

// Nom lisible d'un élément de liste : son texte, ou le 1er texte libre rempli de l'objet (« La carte »),
// à défaut le libellé d'un choix (« Horaires et accès »), sinon « Lien 4 ».
export function itemName(entry: unknown, item: Schema, fallback: string): string {
  if (typeof entry !== 'object' || entry === null) return shorten(textOf(entry, item)) || fallback
  const obj = entry as Record<string, unknown>
  const props = Object.entries(item.properties ?? {})
  const free = props.filter(([, s]) => !s.enum).map(([k, s]) => textOf(obj[k], s)).find(Boolean)
  const choice = props.filter(([, s]) => s.enum).map(([k, s]) => textOf(obj[k], s)).find(Boolean)
  return shorten(free || choice || '') || fallback
}

function ListField({ label, path, schema, value, onChange }: Omit<Props, 'name'> & { label: string }) {
  const icone = useContext(SectionIcon)
  const list = Array.isArray(value) ? value : []
  const item = schema.items ?? { type: 'string' as const }
  const blocks = kindOf(item) === 'object' && item['x-widget'] !== 'image'
  const add = (
    <button type="button" className="ajouter" onClick={() => onChange([...list, emptyValue(item)])}>
      <Icone nom="plus" />{schema['x-ajouter'] ?? `Ajouter à « ${label} »`}
    </button>
  )
  return (
    <fieldset className="groupe">
      <legend>{label}</legend>
      {schema.description && <p className="champ__aide">{schema.description}</p>}
      {list.length === 0 && (
        <div className="vide-liste">
          <Icone nom={icone} className="vide-liste__icone" />
          <div><p>Rien dans « {label} » pour l’instant.</p>{add}</div>
        </div>
      )}
      {list.map((entry, i) => {
        const fallback = `${item.title ?? label} ${i + 1}`
        const name = itemName(entry, item, fallback)
        const set = (v: unknown) => onChange(list.map((e, j) => (j === i ? v : e)))
        const remove = (
          <button type="button" className="bouton-clair bouton-danger" onClick={() => onChange(list.filter((_, j) => j !== i))}>
            Supprimer « {name} »
          </button>
        )
        // Objets : un bloc replié par élément, nommé par son contenu (comme les blocs d'un éditeur de thème).
        return blocks ? (
          <details key={i} className="bloc">
            <summary>{name}<Icone nom="chevron" /></summary>
            <div className="bloc__champs">
              <Fields path={`${path}.${i}`} schema={item} value={entry} onChange={set} />
              {remove}
            </div>
          </details>
        ) : (
          <div key={i} className="element">
            <FormField name={fallback} path={`${path}.${i}`} schema={{ ...item, title: fallback }} value={entry} onChange={set} />
            {remove}
          </div>
        )
      })}
      {list.length > 0 && add}
    </fieldset>
  )
}

function emptyValue(s: Schema): unknown {
  switch (kindOf(s)) {
    case 'object':
      return Object.fromEntries(Object.entries(s.properties ?? {}).map(([k, sub]) => [k, emptyValue(sub)]))
    case 'array':
      return []
    case 'boolean':
      return false
    case 'number':
    case 'integer':
      return null
    default:
      return ''
  }
}

type LeafProps = { label: string; path?: string; kind: Schema['type']; schema: Schema; value: unknown; onChange: (v: unknown) => void }

function Leaf({ label, path, kind, schema, value, onChange }: LeafProps) {
  const id = useId()
  const hintId = `${id}-aide`
  const counterId = `${id}-compteur`
  const text = typeof value === 'string' ? value : ''
  const counter = kind === 'string' && !schema.enum ? counterText(text.length, schema.maxLength) : null
  const describedBy = [schema.description && hintId, counter && counterId].filter(Boolean).join(' ') || undefined
  const hint = schema.description && <p id={hintId} className="champ__aide">{schema.description}</p>
  const wrap = (control: ReactNode) => (
    <div className="champ" data-path={path}>
      <label htmlFor={id}>{label}</label>
      {control}
      {hint}
      {counter && <p id={counterId} className={`compteur${counter.full ? ' compteur--limite' : ''}`} aria-live="polite">{counter.text}</p>}
    </div>
  )

  if (kind === 'boolean') {
    return (
      <div className="champ" data-path={path}>
        <label className="check">
          <input type="checkbox" checked={value === true} onChange={(e) => onChange(e.target.checked)} aria-describedby={describedBy} />
          {label}
        </label>
        {hint}
      </div>
    )
  }
  if (schema.enum) {
    return wrap(
      <select id={id} value={String(value ?? '')} onChange={(e) => onChange(e.target.value)} aria-describedby={describedBy}>
        {!schema.enum.includes(String(value ?? '')) && <option value="">— Choisir —</option>}
        {schema.enum.map((o) => <option key={o} value={o}>{schema['x-enumLabels']?.[o] ?? o}</option>)}
      </select>,
    )
  }
  if (kind === 'number' || kind === 'integer') {
    return wrap(
      <input
        id={id}
        type="number"
        inputMode="decimal"
        step={kind === 'integer' ? 1 : 'any'}
        min={schema.minimum}
        max={schema.maximum}
        value={typeof value === 'number' ? value : ''}
        onChange={(e) => onChange(e.target.value === '' ? null : Number(e.target.value))}
        aria-describedby={describedBy}
      />,
    )
  }

  const common = { id, value: text, maxLength: schema.maxLength, 'aria-describedby': describedBy }
  const longText = schema['x-widget'] === 'textarea' || (schema.maxLength ?? 0) > LONG_TEXT
  if (longText) return wrap(<textarea {...common} rows={3} onChange={(e) => onChange(e.target.value)} />)
  return wrap(<input {...common} type={inputType(schema)} onChange={(e) => onChange(e.target.value)} />)
}

function inputType(s: Schema): string {
  if (s['x-widget'] === 'color' || s.format === 'color') return 'color'
  if (s['x-widget'] === 'link' || s.format === 'uri') return 'url'
  if (s.format === 'date') return 'date'
  return 'text'
}
