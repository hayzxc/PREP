import { MonitorIcon, MoonIcon, SunIcon } from 'lucide-react'
import { ToggleGroup } from 'radix-ui'
import { useThemeStore, type Theme } from '@/stores/theme'

const choices: { value: Theme; label: string; icon: typeof SunIcon }[] = [
  { value: 'system', label: 'Sistem', icon: MonitorIcon },
  { value: 'light', label: 'Terang', icon: SunIcon },
  { value: 'dark', label: 'Gelap', icon: MoonIcon },
]

export function ThemeSwitch() {
  const theme = useThemeStore((state) => state.theme)
  const setTheme = useThemeStore((state) => state.setTheme)
  return (
    <ToggleGroup.Root
      type="single"
      aria-label="Mode tampilan"
      value={theme}
      onValueChange={(value) => {
        const choice = choices.find((item) => item.value === value)
        if (choice) {
          setTheme(choice.value)
        }
      }}
      className="flex gap-0.5 rounded-xl bg-secondary p-1"
    >
      {choices.map(({ value, label, icon: Icon }) => (
        <ToggleGroup.Item
          key={value}
          value={value}
          className="flex h-8 flex-1 items-center justify-center gap-1.5 rounded-lg border border-transparent px-2 text-sm font-medium text-muted-foreground hover:text-foreground data-[state=on]:bg-card data-[state=on]:text-foreground data-[state=on]:shadow-card pointer-coarse:h-11"
        >
          <Icon className="size-4" aria-hidden />
          {label}
        </ToggleGroup.Item>
      ))}
    </ToggleGroup.Root>
  )
}
