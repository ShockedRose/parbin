import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { Funnel } from "lucide-react"
import { useMemo, useState } from "react"
import { useTranslation } from "react-i18next"

import { PageHeader } from "@/components/page-header"
import { StatePanel } from "@/components/state-panel"
import { Badge } from "@/components/ui/badge"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { listPastEvents } from "@/lib/api"
import { getIntlLocale } from "@/lib/i18n-date"
import { queryKeys } from "@/lib/query-keys"
import { tagKey } from "@/lib/tags"
import type { MeetupEvent } from "@/types/event"

const ALL_TAGS = "all"

const MAX_VISIBLE_TAGS = 3

function formatShortDate(dateStr: string) {
  return new Date(dateStr).toLocaleDateString(getIntlLocale(), {
    month: "short",
    day: "numeric",
    year: "numeric",
  })
}

function PastEventRow({ event }: { event: MeetupEvent }) {
  const visibleTags = event.tags.slice(0, MAX_VISIBLE_TAGS)
  const hiddenTagCount = event.tags.length - visibleTags.length

  return (
    <Link
      to="/events/$eventId"
      params={{ eventId: event.id }}
      className="group flex items-center justify-between gap-4 px-5 py-4 transition-colors hover:bg-muted/40 focus-visible:bg-muted/40 focus-visible:outline-none"
    >
      <div className="flex min-w-0 flex-col gap-1.5">
        <span className="truncate font-serif text-base font-semibold text-foreground group-hover:text-primary">
          {event.title}
        </span>
        {visibleTags.length > 0 ? (
          <span className="flex flex-wrap items-center gap-1.5">
            {visibleTags.map((tag) => (
              <Badge key={tag} variant="tag">
                {tag}
              </Badge>
            ))}
            {hiddenTagCount > 0 ? (
              <Badge
                variant="outline"
                className="text-muted-foreground"
                title={event.tags.slice(MAX_VISIBLE_TAGS).join(", ")}
              >
                +{hiddenTagCount}
              </Badge>
            ) : null}
          </span>
        ) : null}
      </div>

      <span className="shrink-0 text-xs font-medium text-muted-foreground tabular-nums">
        {formatShortDate(event.date)}
      </span>
    </Link>
  )
}

export function PastEventsPage() {
  const { t } = useTranslation()
  const {
    data: events = [],
    isPending,
    isError,
  } = useQuery({
    queryKey: queryKeys.pastEvents,
    queryFn: listPastEvents,
  })

  const [selectedTag, setSelectedTag] = useState(ALL_TAGS)

  const tagOptions = useMemo(
    () => [...new Set(events.flatMap((event) => event.tags))].sort(),
    [events]
  )

  const filteredEvents = useMemo(() => {
    if (selectedTag === ALL_TAGS) {
      return events
    }
    const key = tagKey(selectedTag)
    return events.filter((event) =>
      event.tags.some((tag) => tagKey(tag) === key)
    )
  }, [events, selectedTag])

  return (
    <div>
      <PageHeader
        title={t("pages.pastEvents.title")}
        description={t("pages.pastEvents.description")}
        actions={
          <div className="flex items-center gap-2">
            <Funnel className="h-4 w-4 text-muted-foreground" aria-hidden />
            <Select value={selectedTag} onValueChange={setSelectedTag}>
              <SelectTrigger aria-label={t("pages.pastEvents.filterLabel")}>
                <SelectValue placeholder={t("pages.pastEvents.allTags")} />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value={ALL_TAGS}>
                  {t("pages.pastEvents.allTags")}
                </SelectItem>
                {tagOptions.map((tag) => (
                  <SelectItem key={tag} value={tag}>
                    {tag}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
        }
      />

      {isPending ? (
        <StatePanel>{t("pages.pastEvents.loading")}</StatePanel>
      ) : isError ? (
        <StatePanel tone="error">{t("pages.pastEvents.error")}</StatePanel>
      ) : events.length === 0 ? (
        <StatePanel>{t("pages.pastEvents.empty")}</StatePanel>
      ) : filteredEvents.length === 0 ? (
        <StatePanel>
          {t("pages.pastEvents.emptyForTag", { tag: selectedTag })}
        </StatePanel>
      ) : (
        <div className="divide-y divide-border/70 overflow-hidden rounded-2xl border border-border bg-card">
          {filteredEvents.map((event) => (
            <PastEventRow key={event.id} event={event} />
          ))}
        </div>
      )}
    </div>
  )
}
