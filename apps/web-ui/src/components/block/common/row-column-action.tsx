'use client'

import { Button } from '@montara-mail/shared/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@montara-mail/shared/ui/dropdown-menu'
import { Eye, MoreHorizontal, SquarePen, Trash2 } from 'lucide-react'

interface RowColumnActionProps {
  onShow?: () => void
  onEdit?: () => void
  onDelete?: () => void
  dropdown?: React.ReactNode
  actions?: React.ReactNode
}

export default function RowColumnAction({
  onShow,
  onEdit,
  onDelete,
  dropdown,
  actions,
}: RowColumnActionProps) {
  return (
    <div className="flex flex-row flex-wrap items-start gap-4">
      {onEdit && (
        <Button mode="link" underline="solid" className="dark:text-neutral-300" onClick={onEdit}>
          <SquarePen className="text-primary size-4 dark:text-neutral-300" />
          <span>Edit</span>
        </Button>
      )}

      {actions}

      {(onShow || onDelete || dropdown) && (
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button mode="link" underline="solid" className="dark:text-neutral-300">
              <MoreHorizontal className="text-primary size-4 dark:text-neutral-300" />
              <span>More</span>
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent className="min-w-40" align="end">
            <DropdownMenuGroup>
              {onShow && (
                <DropdownMenuItem onClick={onShow}>
                  <Eye />
                  Show
                </DropdownMenuItem>
              )}

              {dropdown}

              {onDelete && (
                <DropdownMenuItem variant="destructive" onClick={onDelete}>
                  <Trash2 />
                  Delete
                </DropdownMenuItem>
              )}
            </DropdownMenuGroup>
          </DropdownMenuContent>
        </DropdownMenu>
      )}
    </div>
  )
}
