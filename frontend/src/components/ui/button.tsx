import * as React from "react"
import { Slot } from "@radix-ui/react-slot"
import { cva, type VariantProps } from "class-variance-authority"
import { cn } from "@/lib/utils"

// Reference rule: every action is a full pill; default is a quiet panel-2
// fill with a line-2 border, primary is the white (ink) fill, one per block.
export const buttonVariants = cva(
  "inline-flex shrink-0 items-center justify-center gap-1.5 whitespace-nowrap rounded-full border font-medium leading-none transition-[background-color,border-color,color,transform] duration-200 ease-[var(--ease-out)] active:translate-y-px disabled:pointer-events-none disabled:opacity-45 [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-4 outline-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ink no-drag",
  {
    variants: {
      variant: {
        default: "border-line-2 bg-panel-2 text-ink hover:border-ink-4 hover:bg-panel-3",
        primary: "border-accent-fill bg-accent-fill text-accent-ink hover:opacity-90",
        ghost: "border-transparent bg-transparent text-ink-2 hover:bg-panel-2 hover:text-ink",
        outline: "border-line-2 bg-transparent text-ink hover:bg-panel-2",
        danger: "border-danger/40 bg-transparent text-danger hover:bg-danger/10",
        "danger-solid": "border-danger bg-danger text-white hover:opacity-90",
      },
      size: {
        xs: "h-6 px-2.5 text-xs",
        sm: "h-7 px-3 text-[0.8125rem]",
        md: "h-8 px-3.5 text-sm",
        lg: "h-10 px-5 text-[0.95rem]",
        icon: "size-8 p-0",
        "icon-sm": "size-7 p-0 [&_svg:not([class*='size-'])]:size-[15px]",
        "icon-xs": "size-6 p-0 [&_svg:not([class*='size-'])]:size-3.5",
      },
    },
    defaultVariants: { variant: "default", size: "md" },
  },
)

export type ButtonProps = React.ComponentProps<"button"> & VariantProps<typeof buttonVariants> & { asChild?: boolean }

export function Button({ className, variant, size, asChild, type, ...props }: ButtonProps) {
  const Comp = asChild ? Slot : "button"
  return <Comp type={asChild ? undefined : (type ?? "button")} className={cn(buttonVariants({ variant, size }), className)} {...props} />
}
