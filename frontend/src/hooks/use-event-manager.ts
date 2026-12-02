import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import {
  useCallback,
  useEffect,
  useMemo,
  useState,
  type Dispatch,
  type SetStateAction,
} from "react"
import { useTranslation } from "react-i18next"

import {
  approveSuggestion as approveSuggestionRequest,
  beginMfaSetup as beginMfaSetupRequest,
  confirmMfaSetup as confirmMfaSetupRequest,
  createEvent as createEventRequest,
  createSuggestion as createSuggestionRequest,
  disableMfa as disableMfaRequest,
  updateEvent as updateEventRequest,
  getCurrentAdmin,
  isApiError,
  listEvents,
  listSuggestions as listSuggestionsRequest,
  login as loginRequest,
  logout as logoutRequest,
  rejectSuggestion as rejectSuggestionRequest,
  resetMfa as resetMfaRequest,
  verifyMfa as verifyMfaRequest,
} from "@/lib/api"
import {
  AnalyticsEvent,
  identifyAdmin,
  resetAnalytics,
  trackEvent,
} from "@/lib/analytics"
import {
  addHoursToDateTimeLocalValue,
  DEFAULT_EVENT_DURATION_HOURS,
  defaultEventDateRange,
} from "@/lib/event-dates"
import { queryKeys } from "@/lib/query-keys"
import type {
  AdminSession,
  EventFormFields,
  EventPayload,
  EventSuggestion,
  MeetupEvent,
  MfaChallenge,
  MfaSetup,
} from "@/types/event"

interface LoginFormState {
  email: string
  password: string
}

function createEmptyEventForm(): EventFormFields {
  return {
    title: "",
    description: "",
    ...defaultEventDateRange(),
    location: "",
    sourceEventPage: "",
    image: "",
    tags: [],
  }
}

function applyEventFormField<K extends keyof EventFormFields>(
  form: EventFormFields,
  field: K,
  value: EventFormFields[K]
): EventFormFields {
  if (field === "date") {
    const date = value as string

    return {
      ...form,
      date,
      endDate: date
        ? addHoursToDateTimeLocalValue(date, DEFAULT_EVENT_DURATION_HOURS)
        : form.endDate,
    }
  }

  return { ...form, [field]: value }
}

const emptyLoginForm: LoginFormState = {
  email: "",
  password: "",
}

const fallbackImage =
  "https://images.unsplash.com/photo-1540575467063-178a50c2df87?w=800&h=400&fit=crop"

function toPayload(form: EventFormFields): EventPayload {
  const sourceEventPage = form.sourceEventPage.trim()
  return {
    title: form.title.trim(),
    description: form.description.trim(),
    date: form.date,
    endDate: form.endDate,
    location: form.location.trim(),
    image: form.image.trim() || fallbackImage,
    tags: form.tags,
    ...(sourceEventPage ? { sourceEventPage } : {}),
  }
}

function getErrorMessage(error: unknown, fallback: string): string {
  if (error instanceof Error) {
    return error.message
  }

  return fallback
}

async function fetchSession(): Promise<AdminSession | null> {
  try {
    return await getCurrentAdmin()
  } catch (err) {
    if (isApiError(err, 401)) {
      return null
    }
    throw err
  }
}

export function useEventManager() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [eventForm, setEventForm] =
    useState<EventFormFields>(createEmptyEventForm)
  const [suggestionForm, setSuggestionForm] =
    useState<EventFormFields>(createEmptyEventForm)
  const [loginForm, setLoginForm] = useState<LoginFormState>(emptyLoginForm)
  const [mfaChallenge, setMfaChallenge] = useState<MfaChallenge | null>(null)
  const [mfaSetup, setMfaSetup] = useState<MfaSetup | null>(null)
  const [mfaCode, setMfaCode] = useState("")
  const [noticeKey, setNoticeKey] = useState<string | null>(null)
  const notice = useMemo(
    () => (noticeKey ? t(noticeKey) : null),
    [noticeKey, t]
  )

  const eventsQuery = useQuery({
    queryKey: queryKeys.events,
    queryFn: listEvents,
  })

  const sessionQuery = useQuery({
    queryKey: queryKeys.session,
    queryFn: fetchSession,
  })

  const admin = sessionQuery.data ?? null

  useEffect(() => {
    if (admin) {
      identifyAdmin(admin)
    }
  }, [admin])

  const suggestionsQuery = useQuery({
    queryKey: queryKeys.suggestions,
    queryFn: listSuggestionsRequest,
    enabled: sessionQuery.isSuccess && admin !== null,
  })

  const isBootstrapping =
    eventsQuery.isPending ||
    sessionQuery.isPending ||
    (sessionQuery.isSuccess && admin !== null && suggestionsQuery.isPending)

  const events: MeetupEvent[] = eventsQuery.data ?? []
  const suggestions: EventSuggestion[] = suggestionsQuery.data ?? []

  const createEventMutation = useMutation({
    mutationFn: () => createEventRequest(toPayload(eventForm)),
    onSuccess: (created) => {
      setEventForm(createEmptyEventForm())
      setNoticeKey("notices.eventPublished")
      trackEvent(AnalyticsEvent.EventCreated, {
        event_id: created.id,
        title: created.title,
      })
      void queryClient.invalidateQueries({ queryKey: queryKeys.events })
      void queryClient.invalidateQueries({ queryKey: queryKeys.tags })
      void queryClient.invalidateQueries({ queryKey: queryKeys.suggestions })
      void queryClient.invalidateQueries({ queryKey: queryKeys.dashboard })
    },
  })

  const createSuggestionMutation = useMutation({
    mutationFn: () => createSuggestionRequest(toPayload(suggestionForm)),
    onSuccess: (created) => {
      setSuggestionForm(createEmptyEventForm())
      setNoticeKey("notices.suggestionSubmitted")
      trackEvent(AnalyticsEvent.SuggestionSubmitted, {
        suggestion_id: created.id,
        title: created.title,
      })
      void queryClient.invalidateQueries({ queryKey: queryKeys.dashboard })
    },
  })

  const completeLogin = (nextAdmin: AdminSession) => {
    setMfaChallenge(null)
    setMfaSetup(null)
    setMfaCode("")
    setLoginForm(emptyLoginForm)
    setNoticeKey("notices.signedIn")
    identifyAdmin(nextAdmin)
    trackEvent(AnalyticsEvent.AdminLoggedIn, { admin_id: nextAdmin.id })
    queryClient.setQueryData(queryKeys.session, nextAdmin)
    void queryClient.invalidateQueries({ queryKey: queryKeys.suggestions })
    void queryClient.invalidateQueries({ queryKey: queryKeys.dashboard })
  }

  const loginMutation = useMutation({
    mutationFn: () => loginRequest(loginForm.email, loginForm.password),
    onSuccess: (result) => {
      if ("token" in result) {
        setMfaChallenge(result)
        setMfaSetup(null)
        setMfaCode("")
        return
      }

      completeLogin(result)
    },
  })

  const verifyMfaMutation = useMutation({
    mutationFn: () => {
      if (!mfaChallenge) {
        throw new Error("MFA challenge is missing.")
      }
      return verifyMfaRequest(mfaChallenge.token, mfaCode)
    },
    onSuccess: completeLogin,
  })

  const beginMfaSetupMutation = useMutation({
    mutationFn: () => {
      if (!mfaChallenge) {
        throw new Error("MFA challenge is missing.")
      }
      return beginMfaSetupRequest(mfaChallenge.token)
    },
    onSuccess: (setup) => {
      setMfaSetup(setup)
      setMfaCode("")
    },
  })

  const confirmMfaSetupMutation = useMutation({
    mutationFn: () => {
      if (!mfaChallenge) {
        throw new Error("MFA challenge is missing.")
      }
      return confirmMfaSetupRequest(mfaChallenge.token, mfaCode)
    },
    onSuccess: completeLogin,
  })

  const disableMfaMutation = useMutation({
    mutationFn: (code: string) => disableMfaRequest(code),
    onSuccess: () => {
      setMfaChallenge(null)
      setMfaSetup(null)
      setMfaCode("")
      setNoticeKey("notices.mfaDisabled")
      resetAnalytics()
      queryClient.setQueryData(queryKeys.session, null)
      queryClient.removeQueries({ queryKey: queryKeys.suggestions })
      queryClient.removeQueries({ queryKey: queryKeys.dashboard })
    },
  })

  const resetMfaMutation = useMutation({
    mutationFn: (code: string) => resetMfaRequest(code),
    onSuccess: (challenge) => {
      setMfaChallenge(challenge)
      setMfaSetup(null)
      setMfaCode("")
      setNoticeKey("notices.mfaReset")
      resetAnalytics()
      queryClient.setQueryData(queryKeys.session, null)
      queryClient.removeQueries({ queryKey: queryKeys.suggestions })
      queryClient.removeQueries({ queryKey: queryKeys.dashboard })
    },
  })

  const logoutMutation = useMutation({
    mutationFn: logoutRequest,
    onSuccess: () => {
      setNoticeKey("notices.signedOut")
      trackEvent(AnalyticsEvent.AdminLoggedOut)
      resetAnalytics()
      queryClient.setQueryData(queryKeys.session, null)
      queryClient.removeQueries({ queryKey: queryKeys.suggestions })
      queryClient.removeQueries({ queryKey: queryKeys.dashboard })
    },
  })

  const approveSuggestionMutation = useMutation({
    mutationFn: approveSuggestionRequest,
    onSuccess: (updated) => {
      setNoticeKey("notices.suggestionApproved")
      trackEvent(AnalyticsEvent.SuggestionApproved, {
        suggestion_id: updated.id,
        title: updated.title,
      })
      void queryClient.invalidateQueries({ queryKey: queryKeys.events })
      void queryClient.invalidateQueries({ queryKey: queryKeys.dashboard })
      queryClient.setQueryData<EventSuggestion[]>(
        queryKeys.suggestions,
        (old) => {
          if (!old) return old
          return old.map((s) => (s.id === updated.id ? updated : s))
        }
      )
    },
  })

  const rejectSuggestionMutation = useMutation({
    mutationFn: rejectSuggestionRequest,
    onSuccess: (updated) => {
      setNoticeKey("notices.suggestionRejected")
      trackEvent(AnalyticsEvent.SuggestionRejected, {
        suggestion_id: updated.id,
        title: updated.title,
      })
      void queryClient.invalidateQueries({ queryKey: queryKeys.dashboard })
      queryClient.setQueryData<EventSuggestion[]>(
        queryKeys.suggestions,
        (old) => {
          if (!old) return old
          return old.map((s) => (s.id === updated.id ? updated : s))
        }
      )
    },
  })

  const updateEventMutation = useMutation({
    mutationFn: ({ id, payload }: { id: string; payload: EventPayload }) =>
      updateEventRequest(id, payload),
    onSuccess: (updated, { id }) => {
      setNoticeKey("notices.eventUpdated")
      trackEvent(AnalyticsEvent.EventUpdated, {
        event_id: id,
        title: updated.title,
      })
      void queryClient.invalidateQueries({ queryKey: queryKeys.events })
      void queryClient.invalidateQueries({ queryKey: queryKeys.event(id) })
      void queryClient.invalidateQueries({ queryKey: queryKeys.tags })
      void queryClient.invalidateQueries({ queryKey: queryKeys.dashboard })
    },
  })

  const queryErrorMessage = useMemo(() => {
    for (const q of [eventsQuery, sessionQuery, suggestionsQuery]) {
      if (q.error) {
        return getErrorMessage(q.error, t("common.somethingWentWrong"))
      }
    }
    return null
  }, [eventsQuery, sessionQuery, suggestionsQuery, t])

  const mutationErrorMessage = useMemo(() => {
    for (const m of [
      createEventMutation,
      createSuggestionMutation,
      loginMutation,
      verifyMfaMutation,
      beginMfaSetupMutation,
      confirmMfaSetupMutation,
      disableMfaMutation,
      resetMfaMutation,
      logoutMutation,
      approveSuggestionMutation,
      rejectSuggestionMutation,
      updateEventMutation,
    ]) {
      if (m.error) {
        return getErrorMessage(m.error, t("common.somethingWentWrong"))
      }
    }
    return null
  }, [
    createEventMutation,
    createSuggestionMutation,
    loginMutation,
    verifyMfaMutation,
    beginMfaSetupMutation,
    confirmMfaSetupMutation,
    disableMfaMutation,
    resetMfaMutation,
    logoutMutation,
    approveSuggestionMutation,
    rejectSuggestionMutation,
    updateEventMutation,
    t,
  ])

  const error = mutationErrorMessage ?? queryErrorMessage

  const resetMutationErrors = useCallback(() => {
    createEventMutation.reset()
    createSuggestionMutation.reset()
    loginMutation.reset()
    verifyMfaMutation.reset()
    beginMfaSetupMutation.reset()
    confirmMfaSetupMutation.reset()
    disableMfaMutation.reset()
    resetMfaMutation.reset()
    logoutMutation.reset()
    approveSuggestionMutation.reset()
    rejectSuggestionMutation.reset()
    updateEventMutation.reset()
  }, [
    createEventMutation,
    createSuggestionMutation,
    loginMutation,
    verifyMfaMutation,
    beginMfaSetupMutation,
    confirmMfaSetupMutation,
    disableMfaMutation,
    resetMfaMutation,
    logoutMutation,
    approveSuggestionMutation,
    rejectSuggestionMutation,
    updateEventMutation,
  ])

  const setError = useCallback<Dispatch<SetStateAction<string | null>>>(
    (value) => {
      const next = typeof value === "function" ? value(error) : value
      if (next !== null) {
        return
      }
      resetMutationErrors()
    },
    [error, resetMutationErrors]
  )

  const eventImagePreview = eventForm.image.trim() || null
  const suggestionImagePreview = suggestionForm.image.trim() || null

  const isSubmitting =
    createEventMutation.isPending ||
    createSuggestionMutation.isPending ||
    updateEventMutation.isPending

  const isAuthenticating =
    loginMutation.isPending ||
    verifyMfaMutation.isPending ||
    beginMfaSetupMutation.isPending ||
    confirmMfaSetupMutation.isPending ||
    disableMfaMutation.isPending ||
    resetMfaMutation.isPending ||
    logoutMutation.isPending

  const activeSuggestionId =
    approveSuggestionMutation.isPending &&
    approveSuggestionMutation.variables != null
      ? approveSuggestionMutation.variables
      : rejectSuggestionMutation.isPending &&
          rejectSuggestionMutation.variables != null
        ? rejectSuggestionMutation.variables
        : null

  const updateEventField = <K extends keyof EventFormFields>(
    field: K,
    value: EventFormFields[K]
  ) => {
    setEventForm((prev) => applyEventFormField(prev, field, value))
  }

  const updateSuggestionField = <K extends keyof EventFormFields>(
    field: K,
    value: EventFormFields[K]
  ) => {
    setSuggestionForm((prev) => applyEventFormField(prev, field, value))
  }

  const updateLoginField = (field: keyof LoginFormState, value: string) => {
    setLoginForm((prev) => ({ ...prev, [field]: value }))
  }

  const updateMfaCode = (value: string) => {
    setMfaCode(value.replace(/\D/g, "").slice(0, 6))
  }

  const addEvent = async () => {
    try {
      await createEventMutation.mutateAsync()
      return true
    } catch {
      return false
    }
  }

  const submitSuggestion = async () => {
    try {
      await createSuggestionMutation.mutateAsync()
      return true
    } catch {
      return false
    }
  }

  const login = async () => {
    try {
      await loginMutation.mutateAsync()
    } catch {
      /* surfaced via mutation error */
    }
  }

  const verifyMfa = async () => {
    try {
      await verifyMfaMutation.mutateAsync()
    } catch {
      /* surfaced via mutation error */
    }
  }

  const beginMfaSetup = async () => {
    try {
      await beginMfaSetupMutation.mutateAsync()
    } catch {
      /* surfaced via mutation error */
    }
  }

  const confirmMfaSetup = async () => {
    try {
      await confirmMfaSetupMutation.mutateAsync()
    } catch {
      /* surfaced via mutation error */
    }
  }

  const disableMfa = async (code: string) => {
    try {
      await disableMfaMutation.mutateAsync(code)
      return true
    } catch {
      /* surfaced via mutation error */
      return false
    }
  }

  const resetMfa = async (code: string) => {
    try {
      await resetMfaMutation.mutateAsync(code)
      return true
    } catch {
      /* surfaced via mutation error */
      return false
    }
  }

  const resetMfaFlow = () => {
    setMfaChallenge(null)
    setMfaSetup(null)
    setMfaCode("")
    resetMutationErrors()
  }

  const logout = async () => {
    try {
      await logoutMutation.mutateAsync()
    } catch {
      /* surfaced via mutation error */
    }
  }

  const approveSuggestion = async (id: string) => {
    try {
      await approveSuggestionMutation.mutateAsync(id)
      return true
    } catch {
      /* surfaced via mutation error */
      return false
    }
  }

  const rejectSuggestion = async (id: string) => {
    try {
      await rejectSuggestionMutation.mutateAsync(id)
      return true
    } catch {
      /* surfaced via mutation error */
      return false
    }
  }

  const refreshSuggestions = useCallback(() => {
    void queryClient.invalidateQueries({ queryKey: queryKeys.suggestions })
  }, [queryClient])

  const editEvent = async (id: string, payload: EventPayload) => {
    try {
      await updateEventMutation.mutateAsync({ id, payload })
      return true
    } catch {
      return false
    }
  }

  return {
    admin,
    events,
    suggestions,
    eventForm,
    suggestionForm,
    loginForm,
    mfaChallenge,
    mfaSetup,
    mfaCode,
    eventImagePreview,
    suggestionImagePreview,
    error,
    notice,
    setError,
    setNotice: setNoticeKey,
    isBootstrapping,
    isEventsLoading: eventsQuery.isFetching && eventsQuery.data === undefined,
    isSuggestionsLoading: suggestionsQuery.isLoading,
    isSuggestionsRefreshing:
      suggestionsQuery.isFetching && !suggestionsQuery.isLoading,
    isSubmitting,
    isAuthenticating,
    activeSuggestionId,
    updateEventField,
    updateSuggestionField,
    updateLoginField,
    updateMfaCode,
    addEvent,
    editEvent,
    submitSuggestion,
    login,
    verifyMfa,
    beginMfaSetup,
    confirmMfaSetup,
    disableMfa,
    resetMfa,
    resetMfaFlow,
    logout,
    approveSuggestion,
    rejectSuggestion,
    refreshSuggestions,
  }
}
