import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

const escape = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')

// Ouvre une section depuis la liste du panneau, comme le client.
export async function openSection(title: string): Promise<void> {
  await userEvent.click(await screen.findByRole('button', { name: new RegExp(`^${escape(title)}( |$)`) }))
}

// Ouvre la section puis renvoie le champ voulu.
export async function field(section: string, label: string): Promise<HTMLElement> {
  await openSection(section)
  return screen.findByLabelText(label, { selector: 'input, textarea, select' })
}
