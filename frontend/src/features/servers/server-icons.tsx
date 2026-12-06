import { BoxIcon, CloudIcon, CpuIcon, DatabaseIcon, GlobeIcon, HardDriveIcon, MonitorIcon, RouterIcon, ServerIcon, ShieldIcon } from "lucide-react"

export const SERVER_ICONS = ["server", "cloud", "database", "globe", "router", "shield", "box", "cpu", "drive", "desktop"] as const

const MAP: Record<string, typeof ServerIcon> = {
  server: ServerIcon,
  cloud: CloudIcon,
  database: DatabaseIcon,
  globe: GlobeIcon,
  router: RouterIcon,
  shield: ShieldIcon,
  box: BoxIcon,
  cpu: CpuIcon,
  drive: HardDriveIcon,
  desktop: MonitorIcon,
}

export function ServerGlyph({ icon, className, color }: { icon: string; className?: string; color?: string }) {
  const I = MAP[icon] ?? ServerIcon
  return <I className={className} style={color ? { color } : undefined} />
}
