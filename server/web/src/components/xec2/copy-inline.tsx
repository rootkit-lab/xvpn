import { Copy, ExternalLink } from 'lucide-react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'

export function CopyInline({
  value,
  label,
  href,
  className,
  mono = true,
}: {
  value: string
  label?: string
  href?: string
  className?: string
  mono?: boolean
}) {
  if (!value) {
    return <span className={cn('text-muted-foreground', className)}>—</span>
  }

  async function onCopy(e: React.MouseEvent) {
    e.stopPropagation()
    try {
      await navigator.clipboard.writeText(value)
      toast.success(label ? `${label} copiado` : 'Copiado')
    } catch {
      toast.error('Falha ao copiar')
    }
  }

  return (
    <span className={cn('inline-flex max-w-full items-center gap-1', className)}>
      <span className={cn('truncate', mono && 'font-mono text-xs')}>{value}</span>
      <Button
        type="button"
        variant="ghost"
        size="icon-xs"
        className="size-6 shrink-0"
        onClick={onCopy}
        title={label ? `Copiar ${label}` : 'Copiar'}
      >
        <Copy className="size-3" />
      </Button>
      {href ? (
        <a
          href={href}
          target="_blank"
          rel="noreferrer"
          className="inline-flex size-6 shrink-0 items-center justify-center text-primary hover:opacity-80"
          onClick={(e) => e.stopPropagation()}
          title="Abrir"
        >
          <ExternalLink className="size-3" />
        </a>
      ) : null}
    </span>
  )
}
