import * as React from "react"
import { cn } from "@/lib/utils"

interface AvatarProps extends React.HTMLAttributes<HTMLDivElement> {
    fallback: string
}

// Monochrome initials avatar
const Avatar = React.forwardRef<HTMLDivElement, AvatarProps>(
    ({ className, fallback, ...props }, ref) => (
        <div
            ref={ref}
            className={cn(
                "flex h-8 w-8 shrink-0 select-none items-center justify-center rounded-full bg-secondary text-[11px] font-medium text-foreground",
                className
            )}
            {...props}
        >
            {fallback.toUpperCase().slice(0, 2)}
        </div>
    )
)
Avatar.displayName = "Avatar"

export { Avatar }
