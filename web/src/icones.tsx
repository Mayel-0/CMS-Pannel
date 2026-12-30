import type { CSSProperties, ReactNode } from 'react'

// Icônes « Établi » (Léa, design/v1.2/editeur.html) : trait 1,75 px sur grille 24, un seul détail jaune (.a) par icône de section.
const DESSINS = {
  vitrine: <><path d="M3.5 9.5 5 4h14l1.5 5.5" /><path d="M3.5 9.5a2.8 2.8 0 0 0 5.6 0 2.8 2.8 0 0 0 5.7 0 2.8 2.8 0 0 0 5.7 0" /><path d="M5 12.5V20h14v-7.5" /><path className="a" d="M10 20v-5.5h4V20z" /><path d="M10 20v-5.5h4V20" /></>,
  panneau: <><path d="M12 3v18M9 21h6" /><path className="a" d="M5 5.5h10.5L18 8l-2.5 2.5H5z" /><path d="M5 5.5h10.5L18 8l-2.5 2.5H5z" /><path d="M19 13H8.5L6 15.5 8.5 18H19z" /></>,
  carte: <><rect x="5" y="3" width="14" height="18" rx="2" /><path d="M8.5 8h7M8.5 11.5h7M8.5 15h4" /><circle className="a" cx="15.5" cy="16.5" r="1.8" /></>,
  midi: <><circle className="a" cx="12" cy="13" r="3.8" /><circle cx="12" cy="13" r="3.8" /><path d="M3 19.5h18M12 4v2M5.6 6.6 7 8M18.4 6.6 17 8M3 13h2M19 13h2" /></>,
  rouleau: <><path className="a" d="m6.3 14.7 8.4-8.4 3 3-8.4 8.4z" /><path d="m6.3 14.7 8.4-8.4 3 3-8.4 8.4z" /><path d="m4 20 2.3-2.3M17.7 6.3 20 4" /></>,
  tasse: <><path className="a" d="M5.5 10h10v2h-10z" /><path d="M5 10h11v3.5a5 5 0 0 1-5 5h-1a5 5 0 0 1-5-5z" /><path d="M16 11h1.5a2.5 2.5 0 0 1 0 5H16" /><path d="M8.5 3c-1 1.3 1 2.4 0 4M12.5 3c-1 1.3 1 2.4 0 4M4 21h14" /></>,
  horaires: <><path d="M12 21.5s-7-6-7-11.2a7 7 0 0 1 14 0c0 5.2-7 11.2-7 11.2z" /><path d="M12 6.8v3.6l2.3 1.4" /><circle className="a" cx="12" cy="10.4" r="1.2" /></>,
  etiquette: <><path d="M3.5 12.5V4.5a1 1 0 0 1 1-1h8l8 8-9 9z" /><circle className="a" cx="8.5" cy="8.5" r="1.8" /></>,
  photo: <><rect x="3" y="5" width="18" height="14" rx="2" /><path d="m3.5 17 5-5 4 4 2.5-2.5 5 4.5" /><circle cx="15.5" cy="9.5" r="1.5" /></>,
  pdf: <><path d="M6 3h8l4 4v14H6z" /><path d="M14 3v4h4M9 12h6M9 15.5h6" /></>,
  plus: <path d="M12 5v14M5 12h14" />,
  fermer: <path d="m6.5 6.5 11 11M17.5 6.5l-11 11" />,
  coche: <path d="m5 12.5 4.5 4.5L19 7.5" />,
  alerte: <><circle cx="12" cy="12" r="9" /><path d="M12 7.5v5.5M12 16.5v.01" /></>,
  retour: <path d="m14.5 6-6 6 6 6" />,
  chevron: <path d="m9.5 6 6 6-6 6" />,
  haut: <path d="m6 14.5 6-6 6 6" />,
  bas: <path d="m6 9.5 6 6 6-6" />,
  dehors: <path d="M14 4h6v6M20 4l-8.5 8.5M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5" />,
  annuler: <><path d="M8.5 5 4 9.5 8.5 14" /><path d="M4.5 9.5H14a5.5 5.5 0 0 1 0 11h-3" /></>,
  ordi: <><rect x="3" y="4.5" width="18" height="12" rx="1.5" /><path d="M8.5 20h7M12 16.5V20" /></>,
  mobile: <><rect x="7" y="3" width="10" height="18" rx="2" /><path d="M11 17.5h2" /></>,
  menu: <path d="M4 7h16M4 12h16M4 17h10" />,
  reglages: <><path d="M4 7h9M17 7h3M4 17h3M11 17h9" /><circle cx="15" cy="7" r="2" /><circle cx="9" cy="17" r="2" /></>,
  historique: <><path d="M3.5 12a8.5 8.5 0 1 0 2.5-6L3.5 8.5" /><path d="M3.5 4v4.5H8M12 8v4l3 2" /></>,
  infos: <><path d="M4 20V9l8-5 8 5v11z" /><path d="M9.5 20v-6h5v6" /></>,
  sortir: <path d="M10 4H5v16h5M15 8l4 4-4 4M19 12H9" />,
  cle: <><circle cx="8" cy="15" r="4.5" /><path d="m11.2 11.8 8.3-8.3M16.5 6.5l2.5 2.5M14 9l2 2" /></>,
  pages: <><path d="M8 3h8l4 4v11H8z" /><path d="M16 3v4h4M4 7v14h11" /></>,
  dossier: <path d="M3 6.5a1 1 0 0 1 1-1h5l2 2.5h9a1 1 0 0 1 1 1V18a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1z" />,
  branche: <><circle cx="7" cy="5.5" r="2.2" /><circle cx="7" cy="18.5" r="2.2" /><circle cx="17" cy="8.5" r="2.2" /><path d="M7 7.7v8.6M17 10.7c0 3.6-6 2.6-9.4 5.8" /></>,
  gens: <><circle cx="9" cy="8.5" r="3.5" /><path d="M2.5 20a6.5 6.5 0 0 1 13 0M16 5.3a3.5 3.5 0 0 1 0 6.4M18.5 14.6a6.5 6.5 0 0 1 3 5.4" /></>,
  poubelle: <path d="M4.5 7h15M9.5 7V4.5h5V7M6.5 7l1 13h9l1-13M10 11v5M14 11v5" />,
  copier: <><rect x="8.5" y="8.5" width="11.5" height="11.5" rx="1.5" /><path d="M15.5 8.5V5a1 1 0 0 0-1-1H5a1 1 0 0 0-1 1v9.500a1 1 0 0 0 1 1h3.500" /></>,
  telecharger: <path d="M12 4v11M7.500 10.500 12 15l4.500-4.500M4.500 19.500h15" />,
  lien: <path d="M10 14a4 4 0 0 0 5.700 0l3-3a4 4 0 0 0-5.700-5.700l-1.200 1.200M14 10a4 4 0 0 0-5.700 0l-3 3a4 4 0 0 0 5.700 5.700l1.200-1.200" />,
  gomme: <path d="M9 19.500h11M5 15.500l8.500-9.500a1.500 1.500 0 0 1 2.200 0l3.300 3.300a1.500 1.500 0 0 1 0 2.200L11.500 19.500H9z" />,
  palette: <><path d="M12 3.500a8.500 8.500 0 1 0 0 17c1.600 0 2-1.100 1.500-2.200-.6-1.400.2-2.800 1.800-2.800h2.200a3 3 0 0 0 3-3c0-5-3.800-9-8.500-9z" /><circle className="a" cx="8" cy="11" r="1.500" /><circle className="a" cx="12" cy="7.800" r="1.500" /><circle className="a" cx="16" cy="10.500" r="1.500" /></>,
  textes: <><path d="M4 6V4.500h11V6M9.500 4.500V18M7 18h5" /><path d="M14.500 12v-1h6v1M17.500 11v7M16 18h3" /></>,
  bouton: <><rect x="3" y="7.500" width="18" height="9" rx="4.500" /><path d="M8.500 12h7" /></>,
  sante: <><path d="M3 12.500h4l2.500-6 4 11 2.500-5H21" /></>,
  serveur: <><rect x="4" y="4" width="16" height="7" rx="1.500" /><rect x="4" y="13" width="16" height="7" rx="1.500" /><circle className="a" cx="8" cy="7.500" r="1.200" /><circle className="a" cx="8" cy="16.500" r="1.200" /></>,
  doigt: <><path d="M6.500 17.500c.6-1.700.8-3.400.8-5.200a4.700 4.700 0 0 1 9.400 0c0 1.700-.1 3.300-.4 4.900M12 12.300c0 3-.5 5.500-1.600 7.900M4.500 8.500A8.500 8.500 0 0 1 12 4a8.500 8.500 0 0 1 7.700 5.200M14.300 20c.3-.8.500-1.500.700-2.300" /></>,
  relancer: <><path d="M20 12a8 8 0 1 1-2.500-5.800L20 8.500" /><path d="M20 4v4.500h-4.500" /></>,
} satisfies Record<string, ReactNode>

export type NomIcone = keyof typeof DESSINS

// Icônes proposées aux schémas par `x-icone` ; toute autre valeur retombe sur « etiquette ».
const ICONES_DE_SECTION = new Set<string>(['vitrine', 'carte', 'midi', 'rouleau', 'tasse', 'horaires', 'panneau', 'etiquette'])

// Blocs : toutes les icônes sont permises, les schémas viennent du panel.
export const iconeDeBloc = (nom: unknown): NomIcone => (typeof nom === 'string' && nom in DESSINS ? (nom as NomIcone) : 'etiquette')

export function iconeDeSection(nom: unknown): NomIcone {
  return typeof nom === 'string' && ICONES_DE_SECTION.has(nom) ? (nom as NomIcone) : 'etiquette'
}

type Props = { nom: NomIcone; style?: CSSProperties; className?: string }

// Toujours décorative : le texte à côté porte le sens.
export function Icone({ nom, style, className = '' }: Props) {
  return (
    <svg className={`i ${className}`.trim()} viewBox="0 0 24 24" aria-hidden="true" focusable="false" style={style}>
      {DESSINS[nom]}
    </svg>
  )
}

export { Marque } from './Logo'
