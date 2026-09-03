/** Client-side OpenSSH public key parsing (browser upload / paste only). */

const OPENSSH_PUB_RE =
  /^(ssh-(?:ed25519|rsa)|ecdsa-sha2-[a-z0-9-]+)\s+[A-Za-z0-9+/=]+(?:\s+(.+))?$/m

export type ParsedOpenSSHPublicKey = { publicKey: string; comment?: string }

export function parseOpenSSHPublicKey(raw: string): ParsedOpenSSHPublicKey | null {
  const text = raw.replace(/\r\n/g, '\n').trim()
  if (!text) return null
  for (const line of text.split('\n')) {
    const trimmed = line.trim()
    if (!trimmed || trimmed.startsWith('#')) continue
    if (!OPENSSH_PUB_RE.test(trimmed)) continue
    const parts = trimmed.split(/\s+/)
    const comment = parts.slice(2).join(' ') || undefined
    return {
      publicKey: comment ? `${parts[0]} ${parts[1]} ${comment}` : `${parts[0]} ${parts[1]}`,
      comment,
    }
  }
  return null
}

function sanitizeKeyName(input: string): string {
  return (
    input
      .trim()
      .toLowerCase()
      .replace(/\.pub$/i, '')
      .replace(/[^a-z0-9._-]+/g, '-')
      .replace(/^-+|-+$/g, '')
      .slice(0, 64) || 'imported-key'
  )
}

export function suggestKeyPairName(source: { comment?: string; filename?: string }): string {
  const fromFile = source.filename ? sanitizeKeyName(source.filename) : ''
  if (fromFile && fromFile !== 'imported-key') return fromFile
  const comment = source.comment?.trim()
  if (!comment) return 'imported-key'
  const userHost = comment.split('@')
  return sanitizeKeyName(userHost.length === 2 ? `${userHost[0]}-${userHost[1]}` : comment)
}

export async function readPublicKeyFile(file: File): Promise<{ text: string; filename: string }> {
  if (!file.name.toLowerCase().endsWith('.pub')) {
    throw new Error('Seleccione um ficheiro .pub (chave pública OpenSSH)')
  }
  return { text: await file.text(), filename: file.name }
}
