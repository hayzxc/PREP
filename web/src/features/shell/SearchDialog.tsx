import { SearchIcon } from 'lucide-react'
import { useState } from 'react'
import type { Profile } from '@/api/schemas'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogTrigger } from '@/components/ui/dialog'
import { QuickSearch } from './QuickSearch'

export function SearchDialog({ me }: { me: Profile }) {
  const [open, setOpen] = useState(false)
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button variant="ghost" size="icon" aria-label="Cari">
          <SearchIcon />
        </Button>
      </DialogTrigger>
      <DialogContent className="top-2 min-h-[70dvh] translate-y-0 content-start" aria-describedby={undefined}>
        <DialogHeader>
          <DialogTitle>Cari</DialogTitle>
        </DialogHeader>
        <QuickSearch
          me={me}
          inline
          onDone={() => {
            setOpen(false)
          }}
        />
      </DialogContent>
    </Dialog>
  )
}
