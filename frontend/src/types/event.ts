export interface CatalogTag {
  id: string
  name: string
}

export interface MeetupEvent {
  id: string
  title: string
  description: string
  date: string
  endDate: string
  location: string
  image: string
  tags: string[]
  /** Canonical URL of the external event page (when set by scraper or admin). */
  sourceEventPage?: string | null
}

export interface EventFormFields {
  title: string
  description: string
  date: string
  endDate: string
  location: string
  sourceEventPage: string
  image: string
  tags: string[]
}

export interface EventPayload {
  title: string
  description: string
  date: string
  endDate: string
  location: string
  image: string
  tags: string[]
  sourceEventPage?: string
}

export interface EventSuggestion extends MeetupEvent {
  status: "pending" | "approved" | "rejected"
  sourceEventId: string | null
  createdAt: string
  reviewedAt: string | null
  reviewedBy: string | null
}

export interface AdminSession {
  id: string
  email: string
  mfaEnabled: boolean
  createdAt: string
}

export interface MfaChallenge {
  token: string
  setupRequired: boolean
  expiresAt: string
}

export interface MfaSetup {
  secret: string
  otpauthUrl: string
}
