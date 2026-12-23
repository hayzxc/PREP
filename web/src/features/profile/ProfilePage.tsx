import type { Profile } from '@/api/schemas'
import { ThemeSwitch } from '@/components/ThemeSwitch'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { MyPayslipsPanel } from '@/features/hris/MyPayslipsPanel'
import { MyProfilePanel } from '@/features/hris/MyProfilePanel'
import { PasswordCard } from './PasswordCard'
import { PhotoCard } from './PhotoCard'

export function ProfilePage({ me }: { me: Profile }) {
  return (
    <div className="h-full overflow-y-auto p-6">
      <h1 className="mb-4 text-lg font-semibold print:hidden">Profil</h1>
      <Tabs defaultValue="profile">
        <TabsList className="print:hidden">
          <TabsTrigger value="profile">Profil saya</TabsTrigger>
          <TabsTrigger value="payslips">Slip gaji</TabsTrigger>
        </TabsList>
        <TabsContent value="profile" className="space-y-6 pt-4">
          <PhotoCard me={me} />
          <PasswordCard me={me} />
          <Card>
            <CardHeader>
              <CardTitle>Mode tampilan</CardTitle>
            </CardHeader>
            <CardContent className="max-w-sm">
              <ThemeSwitch />
            </CardContent>
          </Card>
          <MyProfilePanel me={me} />
        </TabsContent>
        <TabsContent value="payslips" className="pt-4">
          <MyPayslipsPanel />
        </TabsContent>
      </Tabs>
    </div>
  )
}
