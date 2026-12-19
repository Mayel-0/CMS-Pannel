// Sous-ensemble du JSON Schema que le panel sait afficher, plus l'extension x-widget.
export type Schema = {
  type?: 'string' | 'number' | 'integer' | 'boolean' | 'object' | 'array'
  title?: string
  description?: string
  properties?: Record<string, Schema>
  items?: Schema
  enum?: string[]
  format?: string
  maxLength?: number
  minimum?: number
  maximum?: number
  'x-widget'?: string
  'x-enumLabels'?: Record<string, string> // libellé affiché pour chaque valeur de `enum`
}

export function kindOf(s: Schema): Schema['type'] {
  if (s.type) return s.type
  if (s.properties) return 'object'
  if (s.items) return 'array'
  return 'string'
}
