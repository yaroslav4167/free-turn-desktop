// Kept separate from generated bindings so Wails can regenerate them freely.
export interface DesktopSettings {
  language: string
  theme: string
  systemLanguage: string
  closeToTray: boolean
  autostart: boolean
  autoConnect: boolean
  autoConnectServerId: string
  autoConnectError: string
  autoCheckUpdates: boolean
  renderingNote: string
  canInstallUpdates: boolean
  supported: boolean
  trayAvailable: boolean
  trayError: string
  installedPath: string
  vpnHelperAvailable: boolean
}

interface DesktopAPI {
  CreateVKCall(): Promise<string>
  VKAccount(): Promise<VKAccount>
  OpenVKLogin(): Promise<void>
  ImportVKCookies(raw: string): Promise<void>
  ClearVKSession(): Promise<void>
  UpdateGuestShareVKLink(raw: string, vkLink: string): Promise<import('../wailsjs/go/models').backend.GuestShare>
  ReleaseHistory(): Promise<ReleaseHistoryEntry[]>
  UpdateReleaseHistory(): Promise<ReleaseHistoryEntry[]>
  ExportProfile(id: string): Promise<void>
  ImportProfiles(): Promise<import('../wailsjs/go/models').backend.Server[]>
  RestoreProfilesBackup(): Promise<void>
  ProfileRecoveryNotice(): Promise<string>
  ExportDiagnostics(): Promise<void>
  ConnectionProgress(): Promise<{stage: string; serverId: string}>
  MeasurePing(serverId: string): Promise<{serverId: string, host: string, milliseconds: number}>
  SetLanguage(language: string): Promise<void>
  SetTheme(theme: string): Promise<void>
  OpenCaptcha(): Promise<void>
  OpenCaptchaExternal(): Promise<void>
  UpdateState(): Promise<UpdateState>
  CheckForUpdates(): Promise<void>
  DownloadUpdate(): Promise<void>
  InstallUpdate(): Promise<void>
  SetAutoCheckUpdates(enabled: boolean): Promise<void>
  DesktopSettings(): Promise<DesktopSettings>
  SetCloseToTray(enabled: boolean): Promise<void>
  SetAutostart(enabled: boolean): Promise<void>
  SetAutoConnect(enabled: boolean, serverId: string): Promise<void>
  InstallDesktop(): Promise<string>
  CreateDesktopShortcut(): Promise<string>
  InstallVPNHelper(): Promise<void>
  RemoveVPNHelper(): Promise<void>
  MinimiseToTray(): Promise<void>
  Quit(): Promise<void>
}

export interface VKAccount {
  active: boolean
  busy: boolean
  displayName: string
  screenName: string
  userId: number
  avatar: string
  error: string
}

export interface UpdateState {
  repository: string
  currentVersion: string
  currentKnown: boolean
  latestVersion: string
  releaseNotes?: string
  canInstallUpdates?: boolean
  available: boolean
  assetName: string
  releaseUrl: string
  checkedAt: string
  busy: string
  phase: string
  bytesPerSecond: number
  remainingSeconds: number
  error: string
  downloadedPath: string
  received: number
  total: number
  installationMessage: string
  backupPath: string
}

export interface ReleaseHistoryEntry {
  version: string
  publishedAt: string
  notes: string
}

export function desktop(): DesktopAPI {
  return (window as unknown as {go: {main: {App: DesktopAPI}}}).go.main.App
}
