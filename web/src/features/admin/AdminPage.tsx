import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { AuditPanel } from './AuditPanel'
import { DivisionsPanel } from './DivisionsPanel'
import { UsersPanel } from './UsersPanel'

export function AdminPage({ selfId }: { selfId: string }) {
  return (
    <div className="h-full overflow-y-auto p-6">
      <h1 className="mb-4 text-lg font-semibold">Administrasi</h1>
      <Tabs defaultValue="users">
        <TabsList>
          <TabsTrigger value="users">Akun</TabsTrigger>
          <TabsTrigger value="divisions">Divisi</TabsTrigger>
          <TabsTrigger value="audit">Audit log</TabsTrigger>
        </TabsList>
        <TabsContent value="users" className="pt-4">
          <UsersPanel selfId={selfId} />
        </TabsContent>
        <TabsContent value="divisions" className="pt-4">
          <DivisionsPanel />
        </TabsContent>
        <TabsContent value="audit" className="pt-4">
          <AuditPanel />
        </TabsContent>
      </Tabs>
    </div>
  )
}
