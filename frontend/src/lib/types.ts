// Types mirror internal/domain and internal/app in the Go backend.

export type Mode = 'reply' | 'polish' | 'opener' | 'analyze'
export type Gender = '' | 'male' | 'female' | 'other'
export type Relationship =
  | 'unspecified'
  | 'new'
  | 'friend'
  | 'ambiguous'
  | 'partner'
  | 'family'
  | 'colleague'
  | 'custom'
export type Initiative = 'restrained' | 'natural' | 'active'
export type Length = 'short' | 'medium' | 'long' | 'custom'
export type OutputLanguage = 'auto' | 'zh' | 'en'
export type Role = 'them' | 'me' | 'draft' | 'intent' | 'analysis'
export type Source = 'manual' | 'generated' | 'imported'
export type StyleCategory = 'standard' | 'featured' | 'custom'
export type StylePolicy = 'inherit' | 'assist' | 'replace'
export type ProviderKind = 'openai' | 'anthropic' | 'gemini'
export type LanguageSetting = 'system' | 'zh-CN' | 'en'
export type ThemeSetting = 'system' | 'light' | 'dark'

export interface Profile {
  nickname: string
  gender: Gender
  birthYear: number
  occupation: string
  mbti: string
  personality: string
  interests: string
  bio: string
  experiences: string
}

export interface Contact {
  id: string
  name: string
  gender: Gender
  birthYear: number
  relationship: Relationship
  customRelationship: string
  initiative: Initiative
  occupation: string
  mbti: string
  personality: string
  interactionStyle: string
  sharedExperience: string
  notes: string
  color: string
  pinned: boolean
  defaultStyleID: string
  createdAt?: string
  updatedAt?: string
  lastMessage?: string
  lastMessageAt?: string
  messageCount?: number
}

export interface Style {
  id: string
  name: string
  nameEn?: string
  summary: string
  summaryEn?: string
  icon: string
  category: StyleCategory
  policy: StylePolicy
  prompt?: string
  builtin: boolean
}

export interface Candidate {
  text: string
  repaired?: boolean
}

export interface Generation {
  mode: Mode
  styleID: string
  length: Length
  provider?: string
  model?: string
  elapsedMs?: number
  inputTokens?: number
  outputTokens?: number
  sourceText?: string
  context?: string
  advisories?: string[]
}

export interface Analysis {
  emotion: string
  intent: string
  subtext: string
  signals: string[]
  suggestions: string[]
  avoid: string[]
}

export interface Message {
  id: string
  contactID: string
  role: Role
  content: string
  source: Source
  candidates?: Candidate[]
  selected: number
  draft?: string
  edited?: boolean
  learned?: boolean
  generation?: Generation
  analysis?: Analysis
  createdAt: string
  updatedAt: string
}

export interface Defaults {
  mode: Mode
  styleID: string
  length: Length
  customMin: number
  customMax: number
  candidates: number
}

export interface Settings {
  language: LanguageSetting
  theme: ThemeSetting
  activeProviderID: string
  visionProviderID: string
  visionModel: string
  defaults: Defaults
  outputLanguage: OutputLanguage
  contextBudget: number
  sendShortcut: 'enter' | 'mod-enter'
  autoCopy: boolean
  allowEmoji: boolean
  strictGuard: boolean
  learningEnabled: boolean
  onboarded: boolean
}

export interface Provider {
  id: string
  name: string
  preset: string
  kind: ProviderKind
  baseURL: string
  model: string
  temperature?: number
  maxTokens?: number
  headers?: Record<string, string>
  hasKey: boolean
  keyHint?: string
  createdAt?: string
  updatedAt?: string
}

export interface Preset {
  id: string
  name: string
  kind: ProviderKind
  baseURL: string
  region: 'global' | 'cn' | 'local'
  requiresKey: boolean
  keyURL?: string
  docsURL?: string
  suggestedModels: string[]
}

export interface VoiceProfile {
  scope: string
  revision: number
  sampleCount: number
  updatedAt: string
  summary: string
  preferredWords: string[]
  avoidWords: string[]
  sentenceHabits: string[]
  allowEmoji: boolean
  allowDash: boolean
  maxLines: number
  preferredMin: number
  preferredMax: number
}

export interface LearningStatus {
  enabled: boolean
  sampleCount: number
  pendingCount: number
  distilling: boolean
  lastError?: string
  globalProfile?: VoiceProfile
  profiles: VoiceProfile[]
}

export interface LearningSample {
  id: string
  contactID: string
  mode: Mode
  sourceText: string
  draftText: string
  finalText: string
  styleID: string
  relationship: Relationship
  createdAt: string
}

export interface Info {
  name: string
  version: string
  mode: 'desktop' | 'server'
  os: string
  arch: string
  dataDir?: string
  secretSource?: string
  canSaveFiles: boolean
  canOpenPaths: boolean
}

export interface Meta {
  info: Info
  authRequired: boolean
  authenticated: boolean
}

export interface QuickSummary {
  lastMessage?: string
  lastMessageAt?: string
  messageCount: number
}

export interface Bootstrap {
  info: Info
  settings: Settings
  profile: Profile
  providers: Provider[]
  presets: Preset[]
  styles: Style[]
  contacts: Contact[]
  learning: LearningStatus
  quick: QuickSummary
}

export interface GenerateRequest {
  streamID: string
  contactID: string
  mode: Mode
  text?: string
  context?: string
  styleID?: string
  length?: Length
  customMin?: number
  customMax?: number
  candidates?: number
  providerID?: string
  model?: string
  sourceMessageID?: string
  regenerateMessageID?: string
}

export interface GenerateResult {
  streamID: string
  input?: Message
  output: Message
}

export interface ApiErrorBody {
  code: string
  message: string
  detail?: string
  field?: string
}

export interface StreamEvent {
  type: 'input' | 'delta' | 'candidate' | 'done' | 'error'
  streamID: string
  index: number
  delta?: string
  text?: string
  message?: Message
  result?: GenerateResult
  error?: ApiErrorBody
}

export interface ModelInfo {
  id: string
  displayName?: string
}

export interface TestResult {
  ok: boolean
  latencyMs: number
  reply?: string
  model: string
}

export interface Extraction {
  contactName: string
  messages: { role: 'them' | 'me'; text: string }[]
  model: string
}

export interface SearchResult {
  message: Message
  contactName: string
}

export interface StoreStats {
  contacts: number
  messages: number
  styles: number
  samples: number
  bytes: number
}

export interface BackupSummary {
  providers: number
  contacts: number
  styles: number
  messages: number
  samples: number
  includesKeys: boolean
  hasProfile: boolean
  voiceProfiles: number
}

export interface BackupPreview {
  header: { appVersion: string; createdAt: string; encrypted: boolean }
  summary: BackupSummary
}

export interface StylePack {
  format: 'tactly-styles'
  version: number
  styles: { name: string; summary?: string; icon?: string; prompt: string }[]
}

export const QUICK_CHAT_ID = '_quick'
