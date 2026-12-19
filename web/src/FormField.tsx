import { useId, type ReactNode } from 'react'
import { ImageField } from './ImageField'
import { kindOf, type Schema } from './schema'

// `path` : chemin du champ dans le JSON de la page (« hero.titre »), repris par l'attribut data-cms du site.
type Props = { name: string; path?: string; schema: Schema; value: unknown; onChange: (v: unknown) => void }

const NEAR_LIMIT = 0.9 // compteur en ambre à 90 %
const LONG_TEXT = 60 // au-delà, zone multiligne : les titres longs se lisent mieux sur 2 lignes (décision Maël 2026-12-19)

export function FormField({ name, path = name, schema, value, onChange }: Props) {
  const kind = kindOf(schema)
  const label = schema.title ?? name
  if (schema['x-widget'] === 'image') return <ImageField label={label} schema={schema} value={value} onChange={onChange} />
  if (kind === 'object') return <ObjectBlock label={label} path={path} schema={schema} value={value} onChange={onChange} />
  if (kind === 'array') return <ListField label={label} path={path} schema={schema} value={value} onChange={onChange} />
  return <Leaf label={label} path={path} kind={kind} schema={schema} value={value} onChange={onChange} />
}

function ObjectBlock({ label, path, schema, value, onChange }: Omit<Props, 'name'> & { label: string }) {
  const obj = (value ?? {}) as Record<string, unknown>
  return (
    <fieldset className="groupe">
      <legend>{label}</legend>
      {schema.description && <p className="hint">{schema.description}</p>}
      {Object.entries(schema.properties ?? {}).map(([key, sub]) => (
        <FormField key={key} name={key} path={`${path}.${key}`} schema={sub} value={obj[key]} onChange={(v) => onChange({ ...obj, [key]: v })} />
      ))}
    </fieldset>
  )
}

function ListField({ label, path, schema, value, onChange }: Omit<Props, 'name'> & { label: string }) {
  const list = Array.isArray(value) ? value : []
  const item = schema.items ?? { type: 'string' as const }
  return (
    <fieldset>
      <legend>{label}</legend>
      {schema.description && <p className="hint">{schema.description}</p>}
      {list.map((entry, i) => (
        <div key={i} className="list-item">
          <FormField
            name={`${label} ${i + 1}`}
            path={`${path}.${i}`}
            schema={{ ...item, title: item.title ?? `${label} ${i + 1}` }}
            value={entry}
            onChange={(v) => onChange(list.map((e, j) => (j === i ? v : e)))}
          />
          <button type="button" onClick={() => onChange(list.filter((_, j) => j !== i))}>
            Supprimer {label} {i + 1}
          </button>
        </div>
      ))}
      <button type="button" onClick={() => onChange([...list, emptyValue(item)])}>
        Ajouter à « {label} »
      </button>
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
  const hintId = `${id}-hint`
  const describedBy = schema.description ? hintId : undefined
  const wrap = (control: ReactNode, counter?: ReactNode) => (
    <div className="field" data-path={path}>
      <label htmlFor={id}>{label}</label>
      {control}
      {schema.description && <p id={hintId} className="hint">{schema.description}</p>}
      {counter}
    </div>
  )

  if (kind === 'boolean') {
    return (
      <div className="field" data-path={path}>
        <label className="check">
          <input type="checkbox" checked={value === true} onChange={(e) => onChange(e.target.checked)} aria-describedby={describedBy} />
          {label}
        </label>
        {schema.description && <p id={hintId} className="hint">{schema.description}</p>}
      </div>
    )
  }
  if (schema.enum) {
    return wrap(
      <select id={id} value={String(value ?? '')} onChange={(e) => onChange(e.target.value)} aria-describedby={describedBy}>
        {!schema.enum.includes(String(value ?? '')) && <option value="">— Choisir —</option>}
        {schema.enum.map((o) => <option key={o} value={o}>{o}</option>)}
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

  const text = typeof value === 'string' ? value : ''
  const counter = schema.maxLength ? (
    <p className={`hint champ__compteur${text.length >= schema.maxLength * NEAR_LIMIT ? ' is-presque' : ''}`} aria-live="polite">{text.length} / {schema.maxLength} caractères</p>
  ) : undefined
  const common = { id, value: text, maxLength: schema.maxLength, 'aria-describedby': describedBy }
  const longText = schema['x-widget'] === 'textarea' || (schema.maxLength ?? 0) > LONG_TEXT
  if (longText) {
    return wrap(<textarea {...common} rows={3} onChange={(e) => onChange(e.target.value)} />, counter)
  }
  return wrap(<input {...common} type={inputType(schema)} onChange={(e) => onChange(e.target.value)} />, counter)
}

function inputType(s: Schema): string {
  if (s['x-widget'] === 'color' || s.format === 'color') return 'color'
  if (s['x-widget'] === 'link' || s.format === 'uri') return 'url'
  if (s.format === 'date') return 'date'
  return 'text'
}
