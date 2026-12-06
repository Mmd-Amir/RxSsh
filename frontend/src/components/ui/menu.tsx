import * as React from "react"
import * as DropdownPrimitive from "@radix-ui/react-dropdown-menu"
import * as ContextPrimitive from "@radix-ui/react-context-menu"
import { CheckIcon, ChevronRightIcon } from "lucide-react"
import { cn } from "@/lib/utils"

const contentCls =
  "z-50 min-w-[200px] overflow-hidden rounded-[12px] border border-line-2 bg-panel p-1 text-ink data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:fade-in-0 data-[state=closed]:zoom-out-[0.98] data-[state=open]:zoom-in-[0.98]"
const itemCls =
  "relative flex h-8 cursor-default select-none items-center gap-2.5 rounded-[8px] px-2.5 text-[0.8125rem] outline-none data-[highlighted]:bg-panel-2 data-[disabled]:pointer-events-none data-[disabled]:opacity-40 data-[variant=danger]:text-danger [&_svg]:size-4 [&_svg]:shrink-0 [&_svg]:text-ink-3 data-[variant=danger]:[&_svg]:text-danger"

// Dropdown

export const DropdownMenu = DropdownPrimitive.Root
export const DropdownMenuTrigger = DropdownPrimitive.Trigger

export function DropdownMenuContent({ className, sideOffset = 6, ...props }: React.ComponentProps<typeof DropdownPrimitive.Content>) {
  return (
    <DropdownPrimitive.Portal>
      <DropdownPrimitive.Content sideOffset={sideOffset} className={cn(contentCls, "max-h-[min(70vh,var(--radix-dropdown-menu-content-available-height))] overflow-y-auto", className)} {...props} />
    </DropdownPrimitive.Portal>
  )
}

export function DropdownMenuItem({ className, variant, shortcut, children, ...props }: React.ComponentProps<typeof DropdownPrimitive.Item> & { variant?: "danger"; shortcut?: string }) {
  return (
    <DropdownPrimitive.Item data-variant={variant} className={cn(itemCls, className)} {...props}>
      {children}
      {shortcut && <Shortcut>{shortcut}</Shortcut>}
    </DropdownPrimitive.Item>
  )
}

export function DropdownMenuCheckboxItem({ className, children, ...props }: React.ComponentProps<typeof DropdownPrimitive.CheckboxItem>) {
  return (
    <DropdownPrimitive.CheckboxItem className={cn(itemCls, "ps-8", className)} {...props}>
      <span className="absolute start-2.5 flex size-4 items-center justify-center">
        <DropdownPrimitive.ItemIndicator>
          <CheckIcon />
        </DropdownPrimitive.ItemIndicator>
      </span>
      {children}
    </DropdownPrimitive.CheckboxItem>
  )
}

export function DropdownMenuLabel({ className, ...props }: React.ComponentProps<typeof DropdownPrimitive.Label>) {
  return <DropdownPrimitive.Label className={cn("px-2.5 py-1.5 text-xs text-ink-3", className)} {...props} />
}

export function DropdownMenuSeparator({ className, ...props }: React.ComponentProps<typeof DropdownPrimitive.Separator>) {
  return <DropdownPrimitive.Separator className={cn("-mx-1 my-1 h-px bg-line", className)} {...props} />
}

export const DropdownMenuSub = DropdownPrimitive.Sub

export function DropdownMenuSubTrigger({ className, children, ...props }: React.ComponentProps<typeof DropdownPrimitive.SubTrigger>) {
  return (
    <DropdownPrimitive.SubTrigger className={cn(itemCls, "data-[state=open]:bg-panel-2", className)} {...props}>
      {children}
      <ChevronRightIcon className="ms-auto mirror-rtl" />
    </DropdownPrimitive.SubTrigger>
  )
}

export function DropdownMenuSubContent({ className, ...props }: React.ComponentProps<typeof DropdownPrimitive.SubContent>) {
  return (
    <DropdownPrimitive.Portal>
      <DropdownPrimitive.SubContent className={cn(contentCls, className)} {...props} />
    </DropdownPrimitive.Portal>
  )
}

// Context menu

export const ContextMenu = ContextPrimitive.Root
export const ContextMenuTrigger = ContextPrimitive.Trigger

export function ContextMenuContent({ className, ...props }: React.ComponentProps<typeof ContextPrimitive.Content>) {
  return (
    <ContextPrimitive.Portal>
      <ContextPrimitive.Content className={cn(contentCls, "max-h-[min(80vh,var(--radix-context-menu-content-available-height))] overflow-y-auto", className)} {...props} />
    </ContextPrimitive.Portal>
  )
}

export function ContextMenuItem({ className, variant, shortcut, children, ...props }: React.ComponentProps<typeof ContextPrimitive.Item> & { variant?: "danger"; shortcut?: string }) {
  return (
    <ContextPrimitive.Item data-variant={variant} className={cn(itemCls, className)} {...props}>
      {children}
      {shortcut && <Shortcut>{shortcut}</Shortcut>}
    </ContextPrimitive.Item>
  )
}

export function ContextMenuSeparator({ className, ...props }: React.ComponentProps<typeof ContextPrimitive.Separator>) {
  return <ContextPrimitive.Separator className={cn("-mx-1 my-1 h-px bg-line", className)} {...props} />
}

export const ContextMenuSub = ContextPrimitive.Sub

export function ContextMenuSubTrigger({ className, children, ...props }: React.ComponentProps<typeof ContextPrimitive.SubTrigger>) {
  return (
    <ContextPrimitive.SubTrigger className={cn(itemCls, "data-[state=open]:bg-panel-2", className)} {...props}>
      {children}
      <ChevronRightIcon className="ms-auto mirror-rtl" />
    </ContextPrimitive.SubTrigger>
  )
}

export function ContextMenuSubContent({ className, ...props }: React.ComponentProps<typeof ContextPrimitive.SubContent>) {
  return (
    <ContextPrimitive.Portal>
      <ContextPrimitive.SubContent className={cn(contentCls, className)} {...props} />
    </ContextPrimitive.Portal>
  )
}

export function Shortcut({ children }: { children: React.ReactNode }) {
  return (
    <span dir="ltr" className="ms-auto ps-4 font-sans text-[11px] text-ink-4 num">
      {children}
    </span>
  )
}
