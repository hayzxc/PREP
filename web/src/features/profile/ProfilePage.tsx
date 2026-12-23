import type { Profile } from '@/api/schemas'
import { Page } from '@/components/Page'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { MyPayslipsPanel } from '@/features/hris/MyPayslipsPanel'
import { MyProfilePanel } from '@/features/hris/MyProfilePanel'
import { PasswordCard } from './PasswordCard'
import { PhotoCard } from './PhotoCard'

export function ProfilePage({ me }: { me: Profile }) {
  return (
    <Page title="Profil" headerClassName="print:hidden">
      <Tabs defaultValue="profile">
        <TabsList className="print:hidden">
          <TabsTrigger value="profile">Profil saya</TabsTrigger>
          <TabsTrigger value="payslips">Slip gaji</TabsTrigger>
        </TabsList>
        <TabsContent value="profile" className="space-y-3 pt-4">
          <PhotoCard me={me} />
          <PasswordCard me={me} />
          <MyProfilePanel me={me} />
        </TabsContent>
        <TabsContent value="payslips" className="pt-4">
          <MyPayslipsPanel />
        </TabsContent>
      </Tabs>
    </Page>
  )
}
