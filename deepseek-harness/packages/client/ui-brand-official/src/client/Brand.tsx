import { FishLogo } from '@deepseek-ai/dsh-client-ui-primitives/client'
import type { HeroBrandMarkOwnerProps } from '@deepseek-ai/dsh-client-ui-conversation/client'
import type { SidebarBrandMarkOwnerProps } from '@deepseek-ai/dsh-client-ui-sidebar/client'

type OfficialBrandMarkProps = HeroBrandMarkOwnerProps & SidebarBrandMarkOwnerProps

/**
 * Render the official mark with the presentation requested by its host surface.
 * @param props - Host-supplied mark presentation.
 * @returns the official mascot mark.
 */
export function OfficialBrandMark({ size, className }: OfficialBrandMarkProps) {
  return <FishLogo size={size} className={className} />
}

/**
 * Render the official name in the sidebar brand-name slot. Plain text so it
 * inherits the shell's 18px/600 row instead of a separate SVG alphabet.
 * @returns the product name.
 */
export function OfficialBrandName() {
  return <span>OpenHarness</span>
}
