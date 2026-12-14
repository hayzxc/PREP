import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import type { Profile } from '@/api/schemas'
import { AuditPanel } from './AuditPanel'
import { ChannelsPanel } from './ChannelsPanel'
import { DivisionsPanel } from './DivisionsPanel'
import { UsersPanel } from './UsersPanel'

export function AdminPage({ me }: { me: Profile }) {
  return (
    <div className="h-full overflow-y-auto p-6">
      <h1 className="mb-4 text-lg font-semibold">Administrasi</h1>
      <Tabs defaultValue="users">
        <TabsList>
          <TabsTrigger value="users">Akun</TabsTrigger>
          <TabsTrigger value="divisions">Divisi</TabsTrigger>
          <TabsTrigger value="channels">Channel</TabsTrigger>
          <TabsTrigger value="audit">Audit log</TabsTrigger>
        </TabsList>
        <TabsContent value="users" className="pt-4">
          <UsersPanel selfId={me.id} />
        </TabsContent>
        <TabsContent value="divisions" className="pt-4">
          <DivisionsPanel />
        </TabsContent>
        <TabsContent value="channels" className="pt-4">
          <ChannelsPanel me={me} />
        </TabsContent>
        <TabsContent value="audit" className="pt-4">
          <AuditPanel />
        </TabsContent>
      </Tabs>
    </div>
  )
}
